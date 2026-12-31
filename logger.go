package slog

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gookit/goutil"
	"github.com/gookit/goutil/strutil"
)

// Logger log dispatcher definition.
//
// The logger implements the `github.com/gookit/gsr.Logger`
type Logger struct {
	name string
	// mu guards the write path and the mutable logger state: err, closed,
	// handlers and processors are only read and written while it is held.
	mu sync.Mutex
	// logger latest error
	err error
	// mark logger is closed
	closed bool

	// log handlers for logger
	handlers   []Handler
	processors []Processor

	// snap is a copy of the handler list and the closed flag for the readers that
	// must not take mu: the shouldHandle() gate on every log call, and VisitAll().
	// It is replaced on every handler change, so it never shares a backing array
	// with handlers, which the write path appends to.
	snap atomic.Value // loggerSnapshot

	// reusable empty record
	recordPool sync.Pool
	// handlers on exit.
	exitHandlers []func()
	quitDaemon   chan struct{}

	//
	// logger options
	//

	// ChannelName log channel name, default is DefaultChannelName
	ChannelName string
	// FlushInterval flush interval time. default is defaultFlushInterval=30s
	FlushInterval time.Duration
	// LowerLevelName use lower level name
	LowerLevelName bool
	// ReportCaller on writing log record. default is true.
	//
	// NOTE: it does a runtime stack walk per handled record. Set false to skip
	// it on hot paths. (Disabled levels already skip it via the level gate.)
	ReportCaller bool
	CallerSkip   int
	// CallerFlag used to set caller traceback information in different modes
	CallerFlag CallerFlagMode
	// BackupArgs backup log input args to Record.Args
	BackupArgs bool
	// GlobalFields global fields. will be added to all log records
	//
	// NOTE: add field need config Formatter template fields.
	GlobalFields map[string]any
	// TimeClock custom time clock, timezone
	TimeClock ClockFn
	// custom exit, panic handler.
	ExitFunc  func(code int)
	PanicFunc func(v any)
}

// New create a new logger
func New(fns ...LoggerFn) *Logger { return NewWithName("logger", fns...) }

// NewWithHandlers create a new logger with handlers
func NewWithHandlers(hs ...Handler) *Logger {
	logger := NewWithName("logger")
	logger.AddHandlers(hs...)
	return logger
}

// NewWithConfig create a new logger with config func
func NewWithConfig(fns ...LoggerFn) *Logger { return NewWithName("logger", fns...) }

// NewWithName create a new logger with name
func NewWithName(name string, fns ...LoggerFn) *Logger {
	logger := &Logger{
		name: name,
		// exit handle
		// ExitFunc:  os.Exit,
		PanicFunc:    DefaultPanicFn,
		exitHandlers: []func(){},
		// options
		ChannelName:  DefaultChannelName,
		ReportCaller: true,
		CallerSkip:   6,
		TimeClock:    DefaultClockFn,
		// flush interval time
		FlushInterval: defaultFlushInterval,
	}

	logger.recordPool.New = func() any {
		return newRecord(logger)
	}
	return logger.Config(fns...)
}

// loggerSnapshot is the lock-free view of the handler list kept in Logger.snap.
type loggerSnapshot struct {
	handlers []Handler
	closed   bool
}

// publishSnapshot replaces the lock-free view. Callers must hold l.mu.
func (l *Logger) publishSnapshot() {
	hs := make([]Handler, len(l.handlers))
	copy(hs, l.handlers)
	l.snap.Store(loggerSnapshot{handlers: hs, closed: l.closed})
}

// snapshot returns the current lock-free view of the handlers and the closed flag.
func (l *Logger) snapshot() loggerSnapshot {
	s, _ := l.snap.Load().(loggerSnapshot)
	return s
}

// NewRecord get new logger record
func (l *Logger) newRecord() *Record {
	r := l.recordPool.Get().(*Record)
	r.reuse = false
	r.freed = false
	r.Channel = strutil.OrElse(l.ChannelName, DefaultChannelName)
	r.CallerFlag = l.CallerFlag
	r.CallerSkip = l.CallerSkip

	// NOTE: copy global fields into the record instead of sharing the map by
	// reference. Otherwise processors / Record.AddField would mutate the shared
	// Logger.GlobalFields (leaking per-record/per-request data into all logs and
	// causing data races). Keep nil when empty to preserve the zero-alloc path.
	if len(l.GlobalFields) > 0 {
		fields := make(M, len(l.GlobalFields))
		for k, v := range l.GlobalFields {
			fields[k] = v
		}
		r.Fields = fields
	} else {
		r.Fields = nil
	}
	return r
}

func (l *Logger) releaseRecord(r *Record) {
	// must reset for each record
	r.Time = emptyTime
	r.Message = ""
	r.Caller = nil
	r.Fmt = ""
	r.Args = nil

	// reuse=true: will not be released
	if r.reuse || r.freed {
		return
	}

	// reset ctx data. Fields is (re)initialized in newRecord() from GlobalFields,
	// so reset it to nil here to avoid keeping a stale map in the pool.
	r.Ctx = nil
	r.Extra = nil
	r.Data = map[string]any{}
	r.Fields = nil
	// reset flags
	r.inited = false
	r.reuse = false
	r.freed = true

	l.recordPool.Put(r)
}

//
// ---------------------------------------------------------------------------
// region Configure logger
// ---------------------------------------------------------------------------
//

// Config current logger
func (l *Logger) Config(fns ...LoggerFn) *Logger {
	for _, fn := range fns {
		fn(l)
	}
	return l
}

// Configure current logger. alias of Config()
func (l *Logger) Configure(fn LoggerFn) *Logger { return l.Config(fn) }

// RegisterExitHandler register an exit-handler on global exitHandlers
func (l *Logger) RegisterExitHandler(handler func()) {
	l.exitHandlers = append(l.exitHandlers, handler)
}

// PrependExitHandler prepend register an exit-handler on global exitHandlers
func (l *Logger) PrependExitHandler(handler func()) {
	l.exitHandlers = append([]func(){handler}, l.exitHandlers...)
}

// ResetExitHandlers reset logger exitHandlers
func (l *Logger) ResetExitHandlers() { l.exitHandlers = make([]func(), 0) }

// ExitHandlers get all exitHandlers of the logger
func (l *Logger) ExitHandlers() []func() { return l.exitHandlers }

// SetName for logger
func (l *Logger) SetName(name string) { l.name = name }

// Name of the logger
func (l *Logger) Name() string { return l.name }

//
// ---------------------------------------------------------------------------
// region Management logger
// ---------------------------------------------------------------------------
//

const defaultFlushInterval = 30 * time.Second

// FlushDaemon run flush handle on daemon
//
// Usage, please refer to the FlushDaemon() on package.
func (l *Logger) FlushDaemon(onStops ...func()) {
	l.mu.Lock()
	if l.FlushInterval <= 0 {
		l.FlushInterval = defaultFlushInterval
	}
	l.quitDaemon = make(chan struct{})
	// capture locally so StopDaemon's write to the field can't race the loop
	quit, interval := l.quitDaemon, l.FlushInterval
	l.mu.Unlock()

	// create a ticker
	tk := time.NewTicker(interval)
	defer tk.Stop()

	for {
		select {
		case <-tk.C:
			if err := l.lockAndFlushAll(); err != nil {
				printStderr("slog.FlushDaemon: daemon flush logs error: ", err)
			}
		case <-quit:
			for _, fn := range onStops {
				fn()
			}
			return
		}
	}
}

// StopDaemon stop flush daemon
func (l *Logger) StopDaemon() {
	l.mu.Lock()
	quit := l.quitDaemon
	l.mu.Unlock()

	if quit == nil {
		panic("cannot quit daemon, please call FlushDaemon() first")
	}
	close(quit)
}

// FlushTimeout flush logs on limit time.
//
// refer from glog package
func (l *Logger) FlushTimeout(timeout time.Duration) {
	done := make(chan bool, 1)
	go func() {
		if err := l.lockAndFlushAll(); err != nil {
			printStderr("slog.FlushTimeout: flush logs error: ", err)
		}
		done <- true
	}()

	select {
	case <-done:
	case <-time.After(timeout):
		printStderr("slog.FlushTimeout: flush took longer than timeout:", timeout)
	}
}

// Sync flushes buffered logs (if any). alias of the Flush()
func (l *Logger) Sync() error { return l.Flush() }

// Flush flushes all the logs and attempts to "sync" their data to disk.
// l.mu is held.
func (l *Logger) Flush() error { return l.lockAndFlushAll() }

// MustFlush flush logs. will panic on error
func (l *Logger) MustFlush() {
	goutil.PanicErr(l.lockAndFlushAll())
}

// FlushAll flushes all the logs and attempts to "sync" their data to disk.
//
// alias of the Flush()
func (l *Logger) FlushAll() error { return l.lockAndFlushAll() }

// lockAndFlushAll is like flushAll but locks l.mu first.
func (l *Logger) lockAndFlushAll() error {
	l.mu.Lock()
	l.flushAll()
	err := l.err
	l.mu.Unlock()

	return err
}

// flush all without lock
func (l *Logger) flushAll() {
	// flush from fatal down, in case there's trouble flushing.
	_ = l.VisitAll(func(handler Handler) error {
		if err := handler.Flush(); err != nil {
			l.err = err
			printStderr("slog: call handler.Flush() error:", err)
		}
		return nil
	})
}

// MustClose close logger. will panic on error
func (l *Logger) MustClose() { goutil.PanicErr(l.Close()) }

// Close the logger, will flush all logs and close all handlers
//
// IMPORTANT:
//
//	if enable async/buffer mode, please call the Close() before exit.
func (l *Logger) Close() error {
	// guard the closed flag so concurrent Close() calls don't race / double-close
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil
	}
	l.closed = true
	l.publishSnapshot()
	l.mu.Unlock()

	_ = l.VisitAll(func(handler Handler) error {
		if err := handler.Close(); err != nil {
			// the write path sets l.err under l.mu, so this assignment takes it too
			l.mu.Lock()
			l.err = err
			l.mu.Unlock()
			printStderr("slog: call handler.Close() error:", err)
		}
		return nil
	})

	l.mu.Lock()
	err := l.err
	l.mu.Unlock()
	return err
}

// VisitAll logger handlers
func (l *Logger) VisitAll(fn func(handler Handler) error) error {
	// walk the snapshot: the handler list can be changed while a caller visits it
	for _, handler := range l.snapshot().handlers {
		// TIP: you can return nil for ignore error
		if err := fn(handler); err != nil {
			return err
		}
	}
	return nil
}

// Reset the logger. will reset: handlers, processors, closed=false
func (l *Logger) Reset() {
	l.mu.Lock()
	l.closed = false
	l.handlers = make([]Handler, 0)
	l.processors = make([]Processor, 0)
	l.publishSnapshot()
	l.mu.Unlock()
}

// ResetProcessors for the logger
func (l *Logger) ResetProcessors() {
	l.mu.Lock()
	l.processors = make([]Processor, 0)
	l.mu.Unlock()
}

// ResetHandlers for the logger
func (l *Logger) ResetHandlers() {
	l.mu.Lock()
	l.handlers = make([]Handler, 0)
	l.publishSnapshot()
	l.mu.Unlock()
}

// Exit logger handle
func (l *Logger) Exit(code int) {
	l.runExitHandlers()

	// global exit handlers
	runExitHandlers()

	if l.ExitFunc != nil {
		l.ExitFunc(code)
	}
}

func (l *Logger) runExitHandlers() {
	for _, handler := range l.exitHandlers {
		runExitHandler(handler, "slog: run exit handler recovered, error:")
	}
}

// DoNothingOnPanicFatal do nothing on panic or fatal level. TIP: useful on testing.
func (l *Logger) DoNothingOnPanicFatal() {
	l.PanicFunc = DoNothingOnPanic
	l.ExitFunc = DoNothingOnExit
}

// HandlersNum returns the number of handlers
func (l *Logger) HandlersNum() int { return len(l.snapshot().handlers) }

// LastErr get, will clear it after read.
func (l *Logger) LastErr() error {
	// l.err is written under l.mu in writeRecord/flushAll, lock to avoid a race
	l.mu.Lock()
	err := l.err
	l.err = nil
	l.mu.Unlock()
	return err
}

//
// ---------------------------------------------------------------------------
// region Register handlers, processors
// ---------------------------------------------------------------------------
//

// AddHandler to the logger
func (l *Logger) AddHandler(h Handler) { l.PushHandlers(h) }

// AddHandlers to the logger
func (l *Logger) AddHandlers(hs ...Handler) { l.PushHandlers(hs...) }

// PushHandler to the l. alias of AddHandler()
func (l *Logger) PushHandler(h Handler) { l.PushHandlers(h) }

// PushHandlers to the logger
func (l *Logger) PushHandlers(hs ...Handler) {
	if len(hs) == 0 {
		return
	}

	l.mu.Lock()
	l.handlers = append(l.handlers, hs...)
	l.publishSnapshot()
	l.mu.Unlock()
}

// SetHandlers for the logger
func (l *Logger) SetHandlers(hs []Handler) {
	l.mu.Lock()
	l.handlers = hs
	l.publishSnapshot()
	l.mu.Unlock()
}

// AddProcessor to the logger
func (l *Logger) AddProcessor(p Processor) { l.AddProcessors(p) }

// PushProcessor to the logger, alias of AddProcessor()
func (l *Logger) PushProcessor(p Processor) { l.AddProcessors(p) }

// AddProcessors to the logger. alias of AddProcessor()
func (l *Logger) AddProcessors(ps ...Processor) {
	if len(ps) == 0 {
		return
	}

	l.mu.Lock()
	l.processors = append(l.processors, ps...)
	l.mu.Unlock()
}

// SetProcessors for the logger
func (l *Logger) SetProcessors(ps []Processor) {
	l.mu.Lock()
	l.processors = ps
	l.mu.Unlock()
}

// -------------------------- New sub-logger -----------------------------

// NewSub return a new sub logger on the logger, can keep fields/data/ctx for sub logger.
//
// Usage:
//
//	sl := logger.NewSub().KeepCtx(custom ctx).
//		KeepFields(slog.M{"ip": ...}).
//		KeepData(slog.M{"username": ...})
//	defer sl.Release()
//
//	sl.Info("some message")
//	sl.Warn("some message")
func (l *Logger) NewSub() *SubLogger { return NewSubWith(l) }

//
// ---------------------------------------------------------------------------
// region New record with logger
// ---------------------------------------------------------------------------
//

// Record return a new record with logger, will release after writing log.
func (l *Logger) Record() *Record { return l.newRecord() }

// Reused return a new record with logger, but it can be reused.
// if you want to release the record, please call the Record.Release() after write log.
//
// Usage:
//
//	r := logger.Reused()
//	defer r.Release()
//
//	// can write log multiple times
//	r.Info("some message1")
//	r.Warn("some message1")
func (l *Logger) Reused() *Record { return l.newRecord().Reused() }

// WithField new record with field
//
// TIP: add field need config Formatter template fields.
func (l *Logger) WithField(name string, value any) *Record {
	r := l.newRecord()
	// defer l.releaseRecord(r)
	return r.WithField(name, value)
}

// WithFields new record with fields
//
// TIP: add field need config Formatter template fields.
func (l *Logger) WithFields(fields M) *Record {
	r := l.newRecord()
	// defer l.releaseRecord(r)
	return r.WithFields(fields)
}

// WithData new record with data
func (l *Logger) WithData(data M) *Record {
	return l.newRecord().WithData(data)
}

// WithValue new record with data value
func (l *Logger) WithValue(key string, value any) *Record {
	return l.newRecord().AddValue(key, value)
}

// WithExtra new record with extra data
//
// The record keeps its own copy of the map, as WithData does, so a processor that adds
// an extra value does not change the map of the caller.
func (l *Logger) WithExtra(ext M) *Record {
	return l.newRecord().SetExtra(copyMap(ext))
}

// WithTime new record with time.Time
func (l *Logger) WithTime(t time.Time) *Record {
	r := l.newRecord()
	// defer l.releaseRecord(r)
	return r.WithTime(t)
}

// WithCtx new record with context.Context
func (l *Logger) WithCtx(ctx context.Context) *Record { return l.WithContext(ctx) }

// WithContext new record with context.Context
func (l *Logger) WithContext(ctx context.Context) *Record {
	r := l.newRecord()
	// defer l.releaseRecord(r)
	return r.WithContext(ctx)
}

//
// ---------------------------------------------------------------------------
// region Add log message
// ---------------------------------------------------------------------------
//

// shouldHandle is a fast gate: returns true if any handler will handle the level.
//
// Used to skip building the record/message for disabled levels, avoiding the
// pool, message formatting, caller lookup and lock for filtered-out logs.
//
// NOTE: Panic/Fatal levels must always proceed even when no handler matches,
// because writeRecord triggers panic()/Exit() for them as a side effect.
func (l *Logger) shouldHandle(level Level) bool {
	if level <= FatalLevel { // panic & fatal: keep their panic/exit side effects
		return true
	}

	// read the snapshot: taking l.mu here would put the lock on every log call,
	// including the ones this gate exists to skip.
	for _, h := range l.snapshot().handlers {
		if h.IsHandling(level) {
			return true
		}
	}
	return false
}

func (l *Logger) log(level Level, args []any) {
	if !l.shouldHandle(level) {
		return
	}
	r := l.newRecord()
	r.CallerSkip++
	r.log(level, args)
}

// Logf a format message with level
func (l *Logger) logf(level Level, format string, args []any) {
	if !l.shouldHandle(level) {
		return
	}
	r := l.newRecord()
	r.CallerSkip++
	r.logf(level, format, args)
}

// logCtx a context message with level
func (l *Logger) logCtx(ctx context.Context, level Level, args []any) {
	if !l.shouldHandle(level) {
		return
	}
	r := l.newRecord()
	r.Ctx = ctx
	r.CallerSkip++
	r.log(level, args)
}

// logfCtx a format message with level,  context
func (l *Logger) logfCtx(ctx context.Context, level Level, format string, args []any) {
	if !l.shouldHandle(level) {
		return
	}
	r := l.newRecord()
	r.Ctx = ctx
	r.CallerSkip++
	r.logf(level, format, args)
}

// Log a message with level
func (l *Logger) Log(level Level, args ...any) { l.log(level, args) }

// Logf a format message with level
func (l *Logger) Logf(level Level, format string, args ...any) { l.logf(level, format, args) }

// Print logs a message at level PrintLevel
func (l *Logger) Print(args ...any) { l.log(PrintLevel, args) }

// Println logs a message at level PrintLevel
func (l *Logger) Println(args ...any) { l.log(PrintLevel, args) }

// Printf logs a message at level PrintLevel
func (l *Logger) Printf(format string, args ...any) { l.logf(PrintLevel, format, args) }

// Trace logs a message at level trace
func (l *Logger) Trace(args ...any) { l.log(TraceLevel, args) }

// Tracef logs a message at level trace
func (l *Logger) Tracef(format string, args ...any) { l.logf(TraceLevel, format, args) }

// TraceCtx logs a message at level trace with context
func (l *Logger) TraceCtx(ctx context.Context, args ...any) { l.logCtx(ctx, TraceLevel, args) }

// TracefCtx logs a message at level trace with context
func (l *Logger) TracefCtx(ctx context.Context, format string, args ...any) {
	l.logfCtx(ctx, TraceLevel, format, args)
}

// Debug logs a message at level debug
func (l *Logger) Debug(args ...any) { l.log(DebugLevel, args) }

// Debugf logs a message at level debug
func (l *Logger) Debugf(format string, args ...any) { l.logf(DebugLevel, format, args) }

// DebugCtx logs a message at level debug with context
func (l *Logger) DebugCtx(ctx context.Context, args ...any) { l.logCtx(ctx, DebugLevel, args) }

// DebugfCtx logs a message at level debug with context
func (l *Logger) DebugfCtx(ctx context.Context, format string, args ...any) {
	l.logfCtx(ctx, DebugLevel, format, args)
}

// Info logs a message at level Info
func (l *Logger) Info(args ...any) { l.log(InfoLevel, args) }

// Infof logs a message at level Info
func (l *Logger) Infof(format string, args ...any) { l.logf(InfoLevel, format, args) }

// InfoCtx logs a message at level Info with context
func (l *Logger) InfoCtx(ctx context.Context, args ...any) { l.logCtx(ctx, InfoLevel, args) }

// InfofCtx logs a message at level Info with context
func (l *Logger) InfofCtx(ctx context.Context, format string, args ...any) {
	l.logfCtx(ctx, InfoLevel, format, args)
}

// Notice logs a message at level notice
func (l *Logger) Notice(args ...any) { l.log(NoticeLevel, args) }

// Noticef logs a message at level notice
func (l *Logger) Noticef(format string, args ...any) { l.logf(NoticeLevel, format, args) }

// NoticeCtx logs a message at level notice with context
func (l *Logger) NoticeCtx(ctx context.Context, args ...any) { l.logCtx(ctx, NoticeLevel, args) }

// NoticefCtx logs a message at level notice with context
func (l *Logger) NoticefCtx(ctx context.Context, format string, args ...any) {
	l.logfCtx(ctx, NoticeLevel, format, args)
}

// Warn logs a message at level Warn
func (l *Logger) Warn(args ...any) { l.log(WarnLevel, args) }

// Warnf logs a message at level Warn
func (l *Logger) Warnf(format string, args ...any) { l.logf(WarnLevel, format, args) }

// WarnCtx logs a message at level Warn with context
func (l *Logger) WarnCtx(ctx context.Context, args ...any) { l.logCtx(ctx, WarnLevel, args) }

// WarnfCtx logs a message at level Warn with context
func (l *Logger) WarnfCtx(ctx context.Context, format string, args ...any) {
	l.logfCtx(ctx, WarnLevel, format, args)
}

// Warning logs a message at level Warn, alias of Logger.Warn()
func (l *Logger) Warning(args ...any) { l.log(WarnLevel, args) }

// Error logs a message at level error
func (l *Logger) Error(args ...any) { l.log(ErrorLevel, args) }

// Errorf logs a message at level error
func (l *Logger) Errorf(format string, args ...any) { l.logf(ErrorLevel, format, args) }

// ErrorT logs an error type at level error
func (l *Logger) ErrorT(err error) {
	if err != nil {
		l.log(ErrorLevel, []any{err})
	}
}

// ErrorCtx logs a message at level error with context
func (l *Logger) ErrorCtx(ctx context.Context, args ...any) { l.logCtx(ctx, ErrorLevel, args) }

// ErrorfCtx logs a message at level error with context
func (l *Logger) ErrorfCtx(ctx context.Context, format string, args ...any) {
	l.logfCtx(ctx, ErrorLevel, format, args)
}

// Stack logs a error message and with call stack. TODO
// func EStack(args ...any) { std.log(ErrorLevel, args) }

// Fatal logs a message at level fatal
func (l *Logger) Fatal(args ...any) { l.log(FatalLevel, args) }

// Fatalf logs a message at level fatal
func (l *Logger) Fatalf(format string, args ...any) { l.logf(FatalLevel, format, args) }

// Fatalln logs a message at level fatal
func (l *Logger) Fatalln(args ...any) { l.log(FatalLevel, args) }

// FatalCtx logs a message at level panic with context
func (l *Logger) FatalCtx(ctx context.Context, args ...any) { l.logCtx(ctx, FatalLevel, args) }

// FatalfCtx logs a message at level panic with context
func (l *Logger) FatalfCtx(ctx context.Context, format string, args ...any) {
	l.logfCtx(ctx, FatalLevel, format, args)
}

// Panic logs a message at level panic
func (l *Logger) Panic(args ...any) { l.log(PanicLevel, args) }

// Panicf logs a message at level panic
func (l *Logger) Panicf(format string, args ...any) { l.logf(PanicLevel, format, args) }

// Panicln logs a message at level panic
func (l *Logger) Panicln(args ...any) { l.log(PanicLevel, args) }

// PanicCtx logs a message at level panic with context
func (l *Logger) PanicCtx(ctx context.Context, args ...any) { l.logCtx(ctx, PanicLevel, args) }

// PanicfCtx logs a message at level panic with context
func (l *Logger) PanicfCtx(ctx context.Context, format string, args ...any) {
	l.logfCtx(ctx, PanicLevel, format, args)
}

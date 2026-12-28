package slog

import "time"

//
// ---------------------------------------------------------------------------
// Do write log message
// ---------------------------------------------------------------------------
//

// func (r *Record) logWrite(level Level) {
// Will reduce memory allocation once
// r.Message = strutil.Byte2str(message)

// var buf *bytes.Buffer
// buf = bufferPool.Get().(*bytes.Buffer)
// defer bufferPool.Put(buf)
// r.Buffer = buf

// TODO release on here ??
// defer r.logger.releaseRecord(r)
// r.logger.writeRecord(level, r)
// r.Buffer = nil
// }

// Init something for record(eg: time, level name).
func (r *Record) Init(lowerLevelName bool) {
	r.inited = true

	// use lower level name
	if lowerLevelName {
		r.levelName = r.Level.LowerName()
	} else {
		r.levelName = r.Level.Name()
	}

	// init log time. a record built outside of a logger has no clock
	if r.Time.IsZero() {
		if r.logger != nil {
			r.Time = r.logger.TimeClock.Now()
		} else {
			r.Time = time.Now()
		}
	}

	// r.microSecond = r.Time.Nanosecond() / 1000
}

// Init something for record.
func (r *Record) beforeHandle(l *Logger) {
	// log caller. will alloc 3 times
	if l.ReportCaller {
		caller, ok := getCaller(r.CallerSkip)
		if ok {
			r.Caller = &caller
		}
	}

	// processing log record
	for i := range l.processors {
		l.processors[i].Process(r)
	}
}

// do write record to handlers, will add lock.
func (l *Logger) writeRecord(level Level, r *Record) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// reset init flag, useful for repeat use Record
	r.inited = false

	// a closed logger has closed handlers: writing to them only fails per record,
	// so the record is dropped once Close() has run. The panic/exit side effects
	// of the level are kept, see afterWrite.
	if !l.closed {
		for _, handler := range l.handlers {
			if handler.IsHandling(level) {
				// init record, call processors
				if !r.inited {
					r.Init(l.LowerLevelName)
					r.beforeHandle(l)
				}

				// do write a log message by handler
				if err := handler.Handle(r); err != nil {
					l.err = err
					printStderr("slog: failed to handle log, error:", err)
				}
			}
		}

		// flush logs on level <= error level.
		if level <= ErrorLevel {
			l.flushAll() // has been in lock
		}
	}

	r.Time = emptyTime
}

// afterWrite calls the panic func or exits, by level. It runs without the lock,
// so that the panic func and the exit handlers can use the logger.
func (l *Logger) afterWrite(level Level, r *Record) {
	if level <= PanicLevel {
		l.PanicFunc(r)
	} else if level <= FatalLevel {
		l.Exit(1)
	}
}

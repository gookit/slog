package slog_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog"
	"github.com/gookit/slog/handler"
)

// runs fn and fails the test when it does not return, eg: on a deadlock.
func mustReturn(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the logger is blocked")
	}
}

func TestLogger_useLoggerOnFatal(t *testing.T) {
	for name, use := range map[string]func(l *slog.Logger){
		"log":   func(l *slog.Logger) { l.Info("from exit handler") },
		"flush": func(l *slog.Logger) { _ = l.Flush() },
		"close": func(l *slog.Logger) { _ = l.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			buf := new(bytes.Buffer)
			l := slog.NewWithHandlers(handler.NewSimple(buf, slog.TraceLevel))

			exitCode := -1
			l.ExitFunc = func(code int) { exitCode = code }
			l.RegisterExitHandler(func() { use(l) })

			mustReturn(t, func() { l.Fatal("fatal message") })
			assert.Eq(t, 1, exitCode)
			assert.StrContains(t, buf.String(), "fatal message")
			assert.Eq(t, name == "log", bytes.Contains(buf.Bytes(), []byte("from exit handler")))

			mustReturn(t, func() { l.Fatalf("fatal %s", "format") })
		})
	}
}

func TestLogger_useLoggerOnPanic(t *testing.T) {
	buf := new(bytes.Buffer)
	l := slog.NewWithHandlers(handler.NewSimple(buf, slog.TraceLevel))

	var got string
	l.PanicFunc = func(v any) {
		got = v.(*slog.Record).Message
		l.Info("from panic func")
	}

	mustReturn(t, func() { l.Panic("panic message") })
	assert.Eq(t, "panic message", got)
	assert.StrContains(t, buf.String(), "from panic func")
}

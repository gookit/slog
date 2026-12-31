package slog_test

import (
	"testing"

	"github.com/gookit/goutil/byteutil"
	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog"
	"github.com/gookit/slog/handler"
)

func TestSubLogger_caller(t *testing.T) {
	buf := byteutil.NewBuffer()
	h := handler.NewIOWriterHandler(buf, slog.AllLevels)
	h.SetFormatter(slog.NewTextFormatter("{{caller}} {{message}}\n"))

	l := slog.NewWithHandlers(h)
	l.CallerFlag = slog.CallerFlagFnLine
	l.DoNothingOnPanicFatal()

	sub := l.NewSub()
	defer sub.Release()

	logs := map[string]func(){
		"Print":  func() { sub.Print("msg") },
		"Trace":  func() { sub.Trace("msg") },
		"Debug":  func() { sub.Debug("msg") },
		"Info":   func() { sub.Info("msg") },
		"Notice": func() { sub.Notice("msg") },
		"Warn":   func() { sub.Warn("msg") },
		"Error":  func() { sub.Error("msg") },
		"Fatal":  func() { sub.Fatal("msg") },
		"Panic":  func() { sub.Panic("msg") },

		"Printf":  func() { sub.Printf("%s", "msg") },
		"Tracef":  func() { sub.Tracef("%s", "msg") },
		"Debugf":  func() { sub.Debugf("%s", "msg") },
		"Infof":   func() { sub.Infof("%s", "msg") },
		"Noticef": func() { sub.Noticef("%s", "msg") },
		"Warnf":   func() { sub.Warnf("%s", "msg") },
		"Errorf":  func() { sub.Errorf("%s", "msg") },
		"Fatalf":  func() { sub.Fatalf("%s", "msg") },
		"Panicf":  func() { sub.Panicf("%s", "msg") },
	}
	for name, log := range logs {
		t.Run(name, func(t *testing.T) {
			log()
			assert.StrContains(t, buf.ResetGet(), "logger_sub_caller_test.go:")
		})
	}
}

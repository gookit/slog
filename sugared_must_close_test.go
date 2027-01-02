package slog_test

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/fsutil"
	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog"
	"github.com/gookit/slog/handler"
)

// closeCountHandler counts how many times the logger closes it.
type closeCountHandler struct {
	handler.NopFlushClose
	closed int
}

func (h *closeCountHandler) IsHandling(slog.Level) bool { return true }

func (h *closeCountHandler) Handle(*slog.Record) error { return nil }

func (h *closeCountHandler) Close() error {
	h.closed++
	return nil
}

// A SugaredLogger is a handler of its own Logger. MustClose() is promoted from the
// Logger, so it closed the SugaredLogger as a handler, which closed the other handlers,
// and then closed each of them again.
func TestSugaredLogger_MustClose_closesHandlersOnce(t *testing.T) {
	h := &closeCountHandler{}
	sl := slog.NewSugaredLogger(new(bytes.Buffer), slog.DebugLevel)
	sl.AddHandler(h)

	sl.MustClose()
	assert.Eq(t, 1, h.closed)

	// the same through the Logger.Close() of the embedded logger
	h = &closeCountHandler{}
	sl = slog.NewSugaredLogger(new(bytes.Buffer), slog.DebugLevel)
	sl.AddHandler(h)

	assert.NoErr(t, sl.Logger.Close())
	assert.Eq(t, 1, h.closed)
}

// With a file handler the second close failed with "file already closed", so
// MustClose() panicked.
func TestSugaredLogger_MustClose_withFileHandler(t *testing.T) {
	logfile := filepath.Join(t.TempDir(), "sugared.log")
	sl := slog.NewSugaredLogger(new(bytes.Buffer), slog.DebugLevel)
	sl.AddHandler(handler.MustFileHandler(logfile))
	sl.Info("message before close")

	sl.MustClose()
	assert.NoErr(t, sl.LastErr())
	assert.StrContains(t, fsutil.ReadString(logfile), "message before close")
}

// Close() of the SugaredLogger itself still closes the other handlers.
func TestSugaredLogger_Close_closesHandlers(t *testing.T) {
	h := &closeCountHandler{}
	sl := slog.NewSugaredLogger(new(bytes.Buffer), slog.DebugLevel)
	sl.AddHandler(h)

	assert.NoErr(t, sl.Close())
	assert.Eq(t, 1, h.closed)
}

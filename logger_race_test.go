package slog_test

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gookit/slog"
	"github.com/gookit/slog/handler"
)

// countingHandler counts the records it receives.
type countingHandler struct {
	seen atomic.Int64
}

func (h *countingHandler) Close() error                 { return nil }
func (h *countingHandler) Flush() error                 { return nil }
func (h *countingHandler) IsHandling(l slog.Level) bool { return true }
func (h *countingHandler) Handle(r *slog.Record) error {
	h.seen.Add(1)
	return nil
}

// nopProcessor is a processor that does nothing.
type nopProcessor struct{}

func (p *nopProcessor) Process(r *slog.Record) {}

// TestLogger_RegisterWhileLogging: PushHandlers and AddProcessor used to change
// the handler and processor lists without l.mu, while the write path reads both
// under it (issue #194).
func TestLogger_RegisterWhileLogging(t *testing.T) {
	l := slog.NewWithConfig(func(l *slog.Logger) { l.ReportCaller = false })
	l.SetHandlers([]slog.Handler{&countingHandler{}})

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			l.Info("msg")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			l.PushHandler(&countingHandler{})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			l.AddProcessor(&nopProcessor{})
		}
	}()
	wg.Wait()
}

// TestLogger_CloseWhileLogging: Close wrote and read l.err outside l.mu, which the
// write path holds when it sets the same field (issue #195).
func TestLogger_CloseWhileLogging(t *testing.T) {
	p := filepath.Join(t.TempDir(), "app.log")
	h, err := handler.NewFileHandler(p)
	if err != nil {
		t.Fatal(err)
	}

	l := slog.NewWithConfig(func(l *slog.Logger) { l.ReportCaller = false })
	l.SetHandlers([]slog.Handler{h})

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					l.Info("msg")
				}
			}
		}()
	}

	time.Sleep(20 * time.Millisecond)
	if err := l.Close(); err != nil {
		t.Errorf("Close() error: %v", err)
	}
	close(stop)
	wg.Wait()
}

// TestLogger_ClosedLoggerIsInert: the write path used to hand every record to the
// handlers after Close, so each one failed on the closed file (issue #195).
func TestLogger_ClosedLoggerIsInert(t *testing.T) {
	h := &countingHandler{}
	l := slog.NewWithConfig(func(l *slog.Logger) { l.ReportCaller = false })
	l.SetHandlers([]slog.Handler{h})

	l.Info("before close")
	if n := h.seen.Load(); n != 1 {
		t.Fatalf("handler calls before Close = %d, want 1", n)
	}

	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	l.Info("after close")
	if n := h.seen.Load(); n != 1 {
		t.Fatalf("handler calls after Close = %d, want 1: a closed logger must not write", n)
	}

	// Reset() opens the logger again, so records reach the handlers once more.
	l.Reset()
	l.SetHandlers([]slog.Handler{h})
	l.Info("after reset")
	if n := h.seen.Load(); n != 2 {
		t.Fatalf("handler calls after Reset = %d, want 2", n)
	}
}

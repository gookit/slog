package slog_test

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog"
)

// a record goes back to the pool after it is written. the next checkout must restore
// the logger's channel and caller options, not keep the overrides of that record.
func TestLogger_recordPoolResetsChannelAndCaller(t *testing.T) {
	l := slog.New()
	l.ChannelName = "service"
	l.CallerSkip = 7
	l.CallerFlag = slog.CallerFlagFull

	// write records with overrides, they are released to the pool
	reused := false
	var prev *slog.Record
	for i := 0; i < 64; i++ {
		r := l.Record()
		if prev != nil && r == prev {
			reused = true
		}
		prev = r

		r.Channel = "request-only"
		r.CallerFlag = slog.CallerFlagFcLine
		r.CallerSkip = 99
		r.Info("msg")
	}
	if !reused {
		t.Log("the pool did not reuse a record in this run")
	}

	// a new record carries the logger options again
	for i := 0; i < 8; i++ {
		r := l.Record()
		assert.Eq(t, "service", r.Channel)
		assert.Eq(t, slog.CallerFlagFull, r.CallerFlag)
		assert.Eq(t, 7, r.CallerSkip)
		r.Info("msg")
	}

	// the default channel is used when the logger has none
	l.ChannelName = ""
	r := l.Record()
	assert.Eq(t, slog.DefaultChannelName, r.Channel)
	r.Info("msg")

	// a reused record keeps its own overrides until it is released
	rec := l.Reused()
	rec.Channel = "custom"
	rec.Info("first")
	rec.Info("second")
	assert.Eq(t, "custom", rec.Channel)
	rec.Release()
}

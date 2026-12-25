package slog

import (
	"runtime"
	"testing"
)

func TestCopyMetadata(t *testing.T) {
	r := &Record{Caller: &runtime.Frame{Line: 42}, Fmt: "%s", Args: []any{"before"}}
	got := r.WithField("id", 1)
	r.Caller.Line = 99
	r.Args[0] = "after"
	if got.Caller == nil || got.Caller.Line != 42 || got.Fmt != "%s" || len(got.Args) != 1 || got.Args[0] != "before" {
		t.Fatal("copy lost original log metadata")
	}
}

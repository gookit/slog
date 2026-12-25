package slog

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestJSONWithError(t *testing.T) {
	r := new(Record).WithError(errors.New("missing record"))
	out, err := NewJSONFormatter().Format(r)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(out, &fields); err != nil {
		t.Fatal(err)
	}
	if fields[FieldKeyError] != "missing record" {
		t.Fatalf("unexpected error field: %s", out)
	}
}

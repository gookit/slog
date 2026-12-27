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

func TestJSONWithErrorAliasCollision(t *testing.T) {
	r := new(Record).WithError(errors.New("missing record"))
	r.Message = "lookup failed"
	f := NewJSONFormatter()
	f.Aliases = StringMap{FieldKeyMessage: FieldKeyError}

	out, err := f.Format(r)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(out, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["error"] != r.Message || fields["fields.error"] != "missing record" {
		t.Fatalf("unexpected error fields: %s", out)
	}
}

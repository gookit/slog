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

type codedError struct{ code int }

func (e codedError) Error() string { return "coded" }

func (e codedError) MarshalJSON() ([]byte, error) { return json.Marshal(e.code) }

func TestJSONWithErrorValues(t *testing.T) {
	cause := errors.New("disk full")
	r := &Record{
		Fields: M{"cause": cause, "coded": codedError{code: 7}},
		Data:   M{"err": cause, "id": 12},
		Extra:  M{"err": cause},
	}

	out, err := NewJSONFormatter(func(f *JSONFormatter) {
		f.Fields = []string{FieldKeyData, FieldKeyExtra}
	}).Format(r)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"cause":"disk full","coded":7,"data":{"err":"disk full","id":12},"extra":{"err":"disk full"}}` + "\n"
	if string(out) != want {
		t.Fatalf("want %s, got %s", want, out)
	}

	// the maps of the record are not modified
	if r.Fields["cause"] != cause || r.Data["err"] != cause || r.Extra["err"] != cause {
		t.Fatalf("record was modified: %v", r)
	}
}

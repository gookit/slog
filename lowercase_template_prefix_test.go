package slog

import "testing"

func TestLiteralTemplatePrefix(t *testing.T) {
	f := NewTextFormatter("message{{message}}")
	out, err := f.Format(&Record{Message: "hello"})
	if err != nil || string(out) != "messagehello" {
		t.Fatalf("formatted %q, err %v", out, err)
	}
	if len(f.Fields()) != 1 {
		t.Errorf("unexpected fields: %v", f.Fields())
	}
}

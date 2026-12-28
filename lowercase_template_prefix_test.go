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

func TestLiteralClosingBraces(t *testing.T) {
	const prefix = `{"meta":{"id":1}}`
	for _, tt := range []struct {
		tpl, want string
		fields    int
	}{
		{prefix, prefix, 0},
		{prefix + " {{message}}", prefix + " hello", 1},
		{"}} {{message}}", "}} hello", 1},
	} {
		f := NewTextFormatter(tt.tpl)
		got, err := f.Format(&Record{Message: "hello"})
		if err != nil || string(got) != tt.want || len(f.Fields()) != tt.fields {
			t.Errorf("template %q gave %q, fields %v, err %v", tt.tpl, got, f.Fields(), err)
		}
	}
}

func TestCustomTemplateNames(t *testing.T) {
	for _, name := range []string{"RequestID", "_trace", "用户"} {
		f := NewTextFormatter(name + "={{" + name + "}} {{message}}")
		got, err := f.Format(&Record{Message: "ok", Fields: M{name: "abc"}})
		if err != nil || string(got) != name+"=abc ok" {
			t.Errorf("%s: formatted %q, err %v", name, got, err)
		}
		if fields := f.Fields(); len(fields) != 2 || fields[0] != name || fields[1] != "message" {
			t.Errorf("%s: unexpected fields %v", name, fields)
		}
	}
}

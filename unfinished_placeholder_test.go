package slog

import "testing"

func TestUnfinishedPlaceholder(t *testing.T) {
	for _, tpl := range []string{"{{message", "prefix{{", "{{"} {
		f := NewTextFormatter(tpl)
		got, err := f.Format(&Record{Message: "hello"})
		if err != nil || string(got) != tpl || len(f.Fields()) != 0 {
			t.Errorf("template %q gave %q, %v", tpl, got, err)
		}
	}
}

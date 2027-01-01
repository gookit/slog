package slog

import "testing"

func TestTemplateFieldSpaces(t *testing.T) {
	f := NewTextFormatter("{{ level }} {{message}} {{ custom }}\n")
	r := &Record{Message: "hello", Fields: M{"custom": "value"}}
	r.levelName = "INFO"

	got, err := f.Format(r)
	if err != nil {
		t.Fatal(err)
	}
	if want := "INFO hello value\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if fields := f.Fields(); len(fields) != 3 || fields[0] != "level" || fields[2] != "custom" {
		t.Errorf("Fields() = %v, want trimmed field names", fields)
	}

	// A placeholder holding only spaces stays literal, like {{}}.
	f = NewTextFormatter("{{ }} {{message}}")
	got, err = f.Format(&Record{Message: "hello"})
	if err != nil || string(got) != "{{ }} hello" {
		t.Errorf("spaces-only placeholder gave %q, %v", got, err)
	}
}

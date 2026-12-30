package slog

import (
	"math"
	"testing"
)

func TestJSONFormatterKeepsRecordWithInvalidValue(t *testing.T) {
	loop := M{"id": 2}
	loop["self"] = loop

	r := &Record{
		Message: "msg",
		Fields:  M{"ratio": math.NaN(), "user": "tom", "loop": loop},
		Data:    M{"ch": make(chan int), "id": 12},
	}

	out, err := NewJSONFormatter(func(f *JSONFormatter) {
		f.Fields = []string{FieldKeyMessage, FieldKeyData}
	}).Format(r)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"data":{"ch":"!ERROR: json: unsupported type: chan int","id":12},` +
		`"loop":{"id":2,"self":"!ERROR: json: unsupported value: encountered a cycle via slog.M"},"message":"msg",` +
		`"ratio":"!ERROR: json: unsupported value: NaN",` +
		`"user":"tom"}` + "\n"
	if string(out) != want {
		t.Fatalf("want %s, got %s", want, out)
	}

	// the maps of the record are not modified
	if _, ok := r.Data["ch"].(chan int); !ok {
		t.Fatalf("record was modified: %v", r.Data)
	}
}

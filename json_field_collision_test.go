package slog_test

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog"
)

// a custom field named like an exported output key is prefixed with "fields.". when a
// literal "fields.x" field exists too, the prefix has to repeat for one of them, and
// the result must not depend on the map iteration order.
func TestJSONFormatter_collidingCustomFields(t *testing.T) {
	f := slog.NewJSONFormatter(func(f *slog.JSONFormatter) {
		f.Fields = []string{slog.FieldKeyMessage}
	})

	rec := &slog.Record{
		Message: "original message",
		Fields: slog.M{
			"message":        "custom message",
			"fields.message": "literal prefixed field",
		},
	}
	want := `{"fields.fields.message":"custom message","fields.message":"literal prefixed field","message":"original message"}` + "\n"

	// repeat to defeat the map iteration order
	for i := 0; i < 64; i++ {
		bs, err := f.Format(rec)
		assert.NoErr(t, err)
		assert.Eq(t, want, string(bs), "round %d", i)
	}

	// the record fields are not modified
	assert.Eq(t, "custom message", rec.Fields["message"])
	assert.Eq(t, "literal prefixed field", rec.Fields["fields.message"])

	// a single collision keeps the plain "fields." prefix
	bs, err := f.Format(&slog.Record{Message: "msg", Fields: slog.M{"message": "custom"}})
	assert.NoErr(t, err)
	assert.StrContains(t, string(bs), `"fields.message":"custom"`)

	// an ordinary custom field keeps its name
	bs, err = f.Format(&slog.Record{Message: "msg", Fields: slog.M{"user": "tom"}})
	assert.NoErr(t, err)
	assert.StrContains(t, string(bs), `"user":"tom"`)
}

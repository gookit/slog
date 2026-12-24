package slog_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog"
)

func TestJSONFormatterIndependentFields(t *testing.T) {
	original := append([]string(nil), slog.DefaultFields...)
	t.Cleanup(func() { copy(slog.DefaultFields, original) })

	first := slog.NewJSONFormatter()
	custom := slog.NewJSONFormatter(func(f *slog.JSONFormatter) {
		f.Fields[0] = slog.FieldKeyTimestamp
	})

	assert.Eq(t, slog.FieldKeyTimestamp, custom.Fields[0])
	assert.Eq(t, original, first.Fields)
	assert.Eq(t, original, slog.DefaultFields)
	assert.Eq(t, original, slog.NewJSONFormatter().Fields)
}

func TestJSONFormatterAppliesAllOptionsInOrder(t *testing.T) {
	var calls []int
	f := slog.NewJSONFormatter(
		func(f *slog.JSONFormatter) {
			calls = append(calls, 1)
			f.Fields = []string{slog.FieldKeyMessage}
			f.Aliases = slog.StringMap{slog.FieldKeyMessage: "original"}
		},
		func(f *slog.JSONFormatter) {
			calls = append(calls, 2)
			f.Aliases[slog.FieldKeyMessage] = "msg"
		},
		func(f *slog.JSONFormatter) {
			calls = append(calls, 3)
			f.PrettyPrint = true
		},
	)
	assert.Eq(t, []int{1, 2, 3}, calls)
	data, err := f.Format(&slog.Record{Message: "hello"})
	assert.NoErr(t, err)
	var got map[string]string
	assert.NoErr(t, json.Unmarshal(data, &got))
	assert.Eq(t, map[string]string{"msg": "hello"}, got)
	assert.True(t, bytes.Contains(data, []byte("\n  \"msg\"")))
}

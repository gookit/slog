package slog_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog"
)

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

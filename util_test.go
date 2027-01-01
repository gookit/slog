package slog

import (
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gookit/goutil/errorx"
	"github.com/gookit/goutil/timex"
	"github.com/gookit/goutil/x/assert"
)

func revertTemplateString(parts []templatePart) string {
	var sb strings.Builder
	for _, part := range parts {
		if part.isField {
			sb.WriteString("{{" + part.text + "}}")
		} else {
			sb.WriteString(part.text)
		}
	}
	return sb.String()
}

func TestInner_parseTemplateToFields(t *testing.T) {
	ss := parseTemplateToFields(NamedTemplate)
	str := revertTemplateString(ss)
	// dump.P(ss, str)
	assert.Eq(t, NamedTemplate, str)

	ss = parseTemplateToFields(DefaultTemplate)
	str = revertTemplateString(ss)
	// dump.P(ss, str)
	assert.Eq(t, DefaultTemplate, str)

	testTemplate := "[{{datetime}}] [{{level}}] {{message}} {{data}} {{extra}}"
	ss = parseTemplateToFields(testTemplate)
	str = revertTemplateString(ss)
	assert.Eq(t, testTemplate, str)
	// dump.P(ss, str)
}

// regression: FormatLevelName padded by rune count but truncated by byte count.
// A multi-byte level name must be cut on a rune boundary, not in the middle of a rune.
func TestUtil_FormatLevelName_multibyte(t *testing.T) {
	// "信息" is 2 runes but 6 bytes.
	assert.Eq(t, "信息", FormatLevelName("信息", 2))
	assert.Eq(t, "警", FormatLevelName("警告", 1))
	// padding branch counts runes, so truncation must too.
	assert.Eq(t, "信息  ", FormatLevelName("信息", 4))
	assert.Eq(t, "信息    ", FormatLevelName("信息", 6))

	// the produced name is written to log output, it must stay valid UTF-8
	for _, n := range []int{1, 2, 3, 4, 5} {
		out := FormatLevelName("信息", n)
		assert.True(t, utf8.ValidString(out), "length %d produced invalid UTF-8: %q", n, out)
	}

	// ASCII names keep the old behavior
	assert.Eq(t, "IN", FormatLevelName("INFO", 2))
	assert.Eq(t, "INFO  ", FormatLevelName("INFO", 6))
}

func TestUtil_EncodeToString(t *testing.T) {
	assert.Eq(t, "{a:1}", EncodeToString(map[string]any{"a": 1}))
}

func TestUtil_formatArgsWithSpaces(t *testing.T) {
	// tests for formatArgsWithSpaces
	tests := []struct {
		args []any
		want string
	}{
		{nil, ""},
		{[]any{"a", "b", "c"}, "a b c"},
		{[]any{"a", "b", "c", 1, 2, 3}, "a b c 1 2 3"},
		{[]any{"a", 1, nil}, "a 1 <nil>"},
		{[]any{12, int8(12), int16(12), int32(12), int64(12)}, "12 12 12 12 12"},
		{[]any{uint(12), uint8(12), uint16(12), uint32(12), uint64(12)}, "12 12 12 12 12"},
		{[]any{float32(12.12), 12.12}, "12.12 12.12"},
		{[]any{true, false}, "true false"},
		{[]any{[]byte("abc"), []byte("123")}, "abc 123"},
		{[]any{timex.OneHour}, "3600000000000"},
		{[]any{errorx.Raw("a error message")}, "a error message"},
		{[]any{[]int{1, 2, 3}}, "[1 2 3]"},
	}

	for _, tt := range tests {
		assert.Eq(t, tt.want, formatArgsWithSpaces(tt.args))
	}

	assert.NotEmpty(t, formatArgsWithSpaces([]any{timex.Now().T()}))
}

func genericFuncFrame[T any](_ T) runtime.Frame {
	fr, _ := getCaller(2)
	return fr
}

// regression: the name of a generic func ends in "[...]", splitting it by "." left only "]"
func TestUtil_formatCaller_genericFunc(t *testing.T) {
	fr := genericFuncFrame(1)
	assert.Eq(t, "genericFuncFrame", formatCaller(&fr, CallerFlagFcName, nil))

	cs := formatCaller(&fr, CallerFlagFnlFcn, nil)
	assert.True(t, strings.HasSuffix(cs, ",genericFuncFrame"), "caller: %s", cs)

	for name, want := range map[string]string{
		"main.Fn":               "Fn",
		"main.Fn[...]":          "Fn",
		"main.Fn[...].func1":    "func1",
		"main.(*List[...]).Add": "Add",
		"a.com/b.v2/c.(*T).Do":  "Do",
	} {
		assert.Eq(t, want, formatCaller(&runtime.Frame{Function: name}, CallerFlagFcName, nil))
	}
}

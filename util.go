package slog

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/gookit/goutil/byteutil"
	"github.com/gookit/goutil/strutil"
	"github.com/valyala/bytebufferpool"
)

// const (
// 	defaultMaxCallerDepth  int = 15
// 	defaultKnownSlogFrames int = 4
// )

// Stack that attempts to recover the data for all goroutines.
// func getCallStacks(callerSkip int) []byte {
// 	return nil
// }

// FormatLevelName Format the level name, specify the length returned,
// fill the space with less length, and truncate than the length
func FormatLevelName(name string, length int) string {
	// fast path: the byte length is never less than the rune count.
	if len(name) < length {
		return fmt.Sprintf("%-"+strconv.Itoa(length)+"s", name)
	}

	// NOTE: padding with "%-Ns" counts runes, so truncation must work on runes
	// too. Slicing name[:length] by bytes would cut a multi-byte rune in half
	// and emit invalid UTF-8 (eg: a multi-byte level name).
	runes := []rune(name)
	if len(runes) < length {
		return fmt.Sprintf("%-"+strconv.Itoa(length)+"s", name)
	}
	return string(runes[:length])
}

func buildLowerLevelName() map[Level]string {
	mp := make(map[Level]string, len(LevelNames))
	for level, s := range LevelNames {
		mp[level] = strings.ToLower(s)
	}
	return mp
}

// getCaller retrieves the name of the first non-slog calling function
func getCaller(callerSkip int) (fr runtime.Frame, ok bool) {
	pcs := make([]uintptr, 1) // alloc 1 times
	num := runtime.Callers(callerSkip, pcs)
	if num > 0 {
		fr, _ = runtime.CallersFrames(pcs).Next()
		ok = fr.PC != 0
	}
	return
}

func formatCaller(rf *runtime.Frame, flag uint8, userFn CallerFormatFn) (cs string) {
	if userFn != nil {
		return userFn(rf)
	}

	lineNum := strconv.FormatInt(int64(rf.Line), 10)
	switch flag {
	case CallerFlagFull:
		return rf.Function + "," + filepath.Base(rf.File) + ":" + lineNum
	case CallerFlagFunc:
		return rf.Function
	case CallerFlagFcLine:
		return rf.Function + ":" + lineNum
	case CallerFlagPkg:
		i := strings.LastIndex(rf.Function, "/")
		i += strings.IndexByte(rf.Function[i+1:], '.')
		return rf.Function[:i+1]
	case CallerFlagPkgFnl:
		i := strings.LastIndex(rf.Function, "/")
		i += strings.IndexByte(rf.Function[i+1:], '.')
		return rf.Function[:i+1] + "," + filepath.Base(rf.File) + ":" + lineNum
	case CallerFlagFnlFcn:
		return filepath.Base(rf.File) + ":" + lineNum + "," + shortFuncName(rf.Function)
	case CallerFlagFnLine:
		return filepath.Base(rf.File) + ":" + lineNum
	case CallerFlagFcName:
		return shortFuncName(rf.Function)
	default: // CallerFlagFpLine
		return rf.File + ":" + lineNum
	}
}

// shortFuncName returns the func name without the package and receiver.
//
// Go reports the type params of generic funcs as "[...]", eg: "main.Fn[...]"
func shortFuncName(name string) string {
	name = strings.ReplaceAll(name, "[...]", "")
	return name[strings.LastIndexByte(name, '.')+1:]
}

var msgBufPool bytebufferpool.Pool

// it like Println, will add spaces for each argument
func formatArgsWithSpaces(vs []any) string {
	ln := len(vs)
	if ln == 0 {
		return ""
	}

	if ln == 1 {
		// cast is string, return it. NOT ALLOC MEMORY
		if str, ok := vs[0].(string); ok {
			return str
		}
		return strutil.SafeString(vs[0])
	}

	// buf = make([]byte, 0, ln*8)
	bb := msgBufPool.Get()
	defer msgBufPool.Put(bb)

	// TIP:
	// `float` to string - will alloc 2 times memory
	// `int <0`, `int > 100` to string -  will alloc 1 times memory
	for i := range vs {
		if i > 0 { // add space
			bb.B = append(bb.B, ' ')
		}
		bb.B = byteutil.AppendAny(bb.B, vs[i])
	}

	return string(bb.B)
	// return byteutil.String(bb.B) // perf: Reduce one memory allocation
}

// EncodeToString data to string
func EncodeToString(v any) string {
	switch mp := v.(type) {
	case M:
		// Record.Data/Extra are the named type M. Handle it directly to skip the
		// SafeString -> Stringer-dispatch -> M.String() indirection (same output).
		return mapToString(mp)
	case map[string]any:
		return mapToString(mp)
	}
	return strutil.SafeString(v)
}

func mapToString(mp map[string]any) string {
	ln := len(mp)
	if ln == 0 {
		return "{}"
	}

	// TODO use bytebufferpool
	buf := make([]byte, 0, ln*8)
	buf = append(buf, '{')

	for k, val := range mp {
		buf = append(buf, k...)
		buf = append(buf, ':')

		str, _ := strutil.AnyToString(val, false)
		buf = append(buf, str...)
		buf = append(buf, ',', ' ')
	}

	// remove last ', '
	buf = append(buf[:len(buf)-2], '}')
	return strutil.Byte2str(buf)
}

type templatePart struct {
	text    string
	isField bool
}

func parseTemplateToFields(tplStr string) []templatePart {
	segments := strings.Split(tplStr, "{{")
	parts := make([]templatePart, 0, len(segments)*2)
	if segments[0] != "" {
		parts = append(parts, templatePart{text: segments[0]})
	}
	for _, s := range segments[1:] {
		name, rest, ok := strings.Cut(s, "}}")
		if !ok || name == "" {
			// Preserve unfinished and empty placeholders as literal text.
			parts = append(parts, templatePart{text: "{{" + s})
			continue
		}
		parts = append(parts, templatePart{text: name, isField: true})
		if rest != "" {
			parts = append(parts, templatePart{text: rest})
		}
	}
	return parts
}

func printStderr(args ...any) {
	_, _ = fmt.Fprintln(os.Stderr, args...)
}

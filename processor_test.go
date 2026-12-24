package slog_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/gookit/goutil/byteutil"
	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog"
)

func TestLogger_AddProcessor(t *testing.T) {
	buf := new(byteutil.Buffer)

	l := slog.NewJSONSugared(buf, slog.InfoLevel)
	l.AddProcessor(slog.AddHostname())
	l.Info("message")

	hostname, _ := os.Hostname()

	// {"channel":"application","data":{},"datetime":"2020/07/17 12:01:35","extra":{},"hostname":"InhereMac","level":"INFO","message":"message"}
	str := buf.String()
	buf.Reset()
	assert.Contains(t, str, `"level":"INFO"`)
	assert.Contains(t, str, `"message":"message"`)
	assert.Contains(t, str, fmt.Sprintf(`"hostname":"%s"`, hostname))

	l.ResetProcessors()
	l.PushProcessor(slog.MemoryUsage)
	l.Info("message2")

	// {"channel":"application","data":{},"datetime":"2020/07/16 16:40:18","extra":{"memoryUsage":326072},"level":"INFO","message":"message2"}
	str = buf.String()
	buf.Reset()
	assert.Contains(t, str, `"message":"message2"`)
	assert.Contains(t, str, `"memoryUsage":`)

	l.ResetProcessors()
	l.SetProcessors([]slog.Processor{slog.AddUniqueID("requestId")})
	l.Info("message3")
	str = buf.String()
	buf.Reset()
	assert.Contains(t, str, `"message":"message3"`)
	assert.Contains(t, str, `"requestId":`)
	fmt.Print(str)

	l.ResetProcessors()
	l.AddProcessors(slog.AppendCtxKeys("traceId", "userId"))
	l.Info("message4")
	str = buf.ResetAndGet()
	fmt.Print(str)
	assert.Contains(t, str, `"message":"message4"`)
	assert.NotContains(t, str, `"traceId"`)

	//lint:ignore SA1029 ctx keys are plain strings in the AppendCtxKeys API
	ctx := context.WithValue(context.Background(), "traceId", "traceId123abc456")
	l.WithCtx(ctx).Info("message5")
	str = buf.ResetAndGet()
	fmt.Print(str)
	assert.Contains(t, str, `"message":"message5"`)
	assert.Contains(t, str, `"traceId":"traceId123abc456"`)
}

// regression: processors must not add per-record values to the kept data of a SubLogger
func TestSubLogger_KeptDataNotPollutedByProcessor(t *testing.T) {
	buf := new(byteutil.Buffer)
	l := slog.NewJSONSugared(buf, slog.InfoLevel)
	l.GlobalFields = slog.M{"app": "demo", "env": "dev"}
	l.AddProcessor(slog.ProcessorFunc(func(r *slog.Record) {
		r.AddField("field-"+r.Message, 1)
		r.AddValue("data-"+r.Message, 1)
		r.SetExtraValue("extra-"+r.Message, 1)
	}))

	sub := l.NewSub().
		KeepFields(slog.M{"env": "test"}).
		KeepData(slog.M{"kept": "data"}).
		KeepExtra(slog.M{"kept": "extra"})

	sub.Info("m1")
	str := buf.ResetAndGet()
	assert.StrContains(t, str, `"field-m1":1`)
	assert.StrContains(t, str, `"data":{"data-m1":1,"kept":"data"}`)
	assert.StrContains(t, str, `"extra":{"extra-m1":1,"kept":"extra"}`)
	// global fields are kept, the fields of the sub logger win
	assert.StrContains(t, str, `"app":"demo"`)
	assert.StrContains(t, str, `"env":"test"`)

	sub.Info("m2")
	str = buf.ResetAndGet()
	assert.StrContains(t, str, `"data":{"data-m2":1,"kept":"data"}`)
	assert.NotContains(t, str, "-m1")

	assert.Len(t, sub.Fields, 1)
	assert.Len(t, sub.Data, 1)
	assert.Len(t, sub.Extra, 1)
}

// regression: processors / Record.AddField must not mutate Logger.GlobalFields
func TestLogger_GlobalFields_NotPollutedByProcessor(t *testing.T) {
	buf := new(byteutil.Buffer)
	l := slog.NewJSONSugared(buf, slog.InfoLevel)
	l.GlobalFields = slog.M{"app": "demo"}
	l.AddProcessor(slog.ProcessorFunc(func(r *slog.Record) {
		r.AddField("perRecord", "should-not-leak")
	}))

	l.Info("m1")
	str := buf.ResetAndGet()
	// per-record field still shows in the output
	assert.Contains(t, str, `"perRecord":"should-not-leak"`)
	assert.Contains(t, str, `"app":"demo"`)

	// but GlobalFields itself must stay clean
	assert.Len(t, l.GlobalFields, 1)
	assert.NotContains(t, l.GlobalFields, "perRecord")

	// a second log must still carry the global field and not the previous one's
	l.ResetProcessors()
	l.Info("m2")
	str = buf.ResetAndGet()
	assert.Contains(t, str, `"app":"demo"`)
	assert.NotContains(t, str, `"perRecord"`)
}

func TestCtxKeysProcessor(t *testing.T) {
	// CtxKeysProcessor
	tr := newLogRecord("test message")
	tr.Extra = map[string]any{} // reset
	procFn := slog.CtxKeysProcessor("ext", "traceId")
	procFn.Process(tr)
	assert.Empty(t, tr.Extra)

	//lint:ignore SA1029 ctx keys are plain strings in the CtxKeysProcessor API
	ctx := context.WithValue(context.Background(), "traceId", "traceId123abc456")
	tr = tr.WithCtx(ctx)
	procFn.Process(tr)
	assert.Equal(t, "traceId123abc456", tr.Extra["traceId"])
}

func TestProcessable_AddProcessor(t *testing.T) {
	ps := &slog.Processable{}
	ps.AddProcessor(slog.MemoryUsage)

	r := newLogRecord("error message")
	ps.ProcessRecord(r)

	assert.NotEmpty(t, r.Extra)
	assert.Contains(t, r.Extra, "memoryUsage")
}

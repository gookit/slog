package handler_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog"
	"github.com/gookit/slog/handler"
)

type bufCloser struct {
	bytes.Buffer
	closed int
}

func (b *bufCloser) Close() error {
	b.closed++
	return nil
}

func TestBuilder_bufferedLogfileFlush(t *testing.T) {
	for _, mode := range []string{handler.BuffModeLine, handler.BuffModeBite} {
		for name, maxSize := range map[string]uint64{"plain file": 0, "rotate file": 4096} {
			t.Run(mode+" "+name, func(t *testing.T) {
				logfile := filepath.Join(t.TempDir(), "app.log")
				h := handler.NewBuilder().
					WithLogfile(logfile).
					WithMaxSize(maxSize).
					WithBuffMode(mode).
					WithBuffSize(1024).
					Build()
				l := slog.NewWithHandlers(h)

				l.Info("message one")
				assert.NoErr(t, l.Flush())
				bs, err := os.ReadFile(logfile)
				assert.NoErr(t, err)
				assert.StrContains(t, string(bs), "message one")

				l.Info("message two")
				assert.NoErr(t, l.Close())
				bs, err = os.ReadFile(logfile)
				assert.NoErr(t, err)
				assert.StrContains(t, string(bs), "message two")
			})
		}
	}
}

func TestBuilder_bufferedOutputFlush(t *testing.T) {
	for _, mode := range []string{handler.BuffModeLine, handler.BuffModeBite} {
		plain, closer := new(bytes.Buffer), new(bufCloser)
		for name, out := range map[string]struct {
			w   io.Writer
			str func() string
		}{
			"writer":       {plain, plain.String},
			"write closer": {closer, closer.String},
		} {
			t.Run(mode+" "+name, func(t *testing.T) {
				h := handler.NewBuilder().WithOutput(out.w).WithBuffMode(mode).WithBuffSize(1024).Build()
				l := slog.NewWithHandlers(h)

				l.Info("message one")
				assert.Empty(t, out.str())
				assert.NoErr(t, l.Flush())
				assert.StrContains(t, out.str(), "message one")

				l.Info("message two")
				assert.NoErr(t, l.Close())
				assert.StrContains(t, out.str(), "message two")
			})
		}
		assert.Eq(t, 1, closer.closed)
	}
}

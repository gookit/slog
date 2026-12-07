//go:build !windows && !plan9

package handler_test

import (
	"log/syslog"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/gookit/slog/handler"
)

func TestNewSysLogHandler(t *testing.T) {
	h, err := handler.NewSysLogHandler(syslog.LOG_INFO, "slog")
	if err != nil {
		// no local syslog daemon, eg. in containers and CI sandboxes.
		t.Skipf("skip: local syslog is not available: %v", err)
	}

	err = h.Handle(newLogRecord("test syslog handler"))
	assert.NoErr(t, err)

	assert.NoErr(t, h.Flush())
	assert.NoErr(t, h.Close())
}

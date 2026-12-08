package slog_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gookit/slog"
)

func TestFormatTimestamp(t *testing.T) {
	formatters := map[string]slog.Formatter{
		"text": slog.NewTextFormatter("{{timestamp}}"),
		"json": slog.NewJSONFormatter(func(f *slog.JSONFormatter) {
			f.Fields = []string{slog.FieldKeyTimestamp}
		}),
	}
	cases := []struct {
		name string
		time time.Time
		want string
	}{
		{"current", time.Unix(1700000000, 123456000), "1700000000.123456"},
		{"epoch", time.Unix(0, 0), "0.000000"},
		{"early", time.Unix(1, 1000), "1.000001"},
		{"negative_fraction", time.Unix(-1, 500000000), "-0.500000"},
		{"negative_whole", time.Unix(-1, 0), "-1.000000"},
		{"future", time.Unix(10000000000, 654321000), "10000000000.654321"},
	}
	for format, formatter := range formatters {
		for _, tc := range cases {
			t.Run(format+"/"+tc.name, func(t *testing.T) {
				defer func() {
					if value := recover(); value != nil {
						t.Errorf("formatting timestamp panicked: %v", value)
					}
				}()
				output, err := formatter.Format(&slog.Record{Time: tc.time})
				if err != nil {
					t.Fatal(err)
				}
				got := strings.TrimSpace(string(output))
				if format == "json" {
					var fields map[string]string
					if err := json.Unmarshal(output, &fields); err != nil {
						t.Fatal(err)
					}
					got = fields[slog.FieldKeyTimestamp]
				}
				if got != tc.want {
					t.Fatalf("want %q, got %q", tc.want, got)
				}
			})
		}
	}
}

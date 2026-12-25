package slog

import "testing"

func TestMergeMapOwnership(t *testing.T) {
	input := M{"id": 1}
	r := new(Record)
	r.AddFields(input).AddField("field", 2)
	r.AddData(input).AddValue("value", 3)
	r.AddExtra(input).SetExtraValue("extra", 4)
	if len(input) != 1 || len(r.Fields) != 2 || len(r.Data) != 2 || len(r.Extra) != 2 {
		t.Fatalf("unexpected map sharing: %v", input)
	}
}

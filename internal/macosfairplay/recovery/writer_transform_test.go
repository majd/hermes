package recovery

import "testing"

func TestWriterTransformRejectsShortTable(t *testing.T) {
	if _, ok := writerTransform(nil, nil, 0, 0); ok {
		t.Error("short table accepted")
	}
}

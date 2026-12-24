package recovery

import "testing"

func TestTailTransformRejectsShortTable(t *testing.T) {
	if _, ok := tailTransform(nil, 0, 0); ok {
		t.Error("short table accepted")
	}
}

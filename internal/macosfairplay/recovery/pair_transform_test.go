package recovery

import "testing"

func TestPairTransformRejectsShortTable(t *testing.T) {
	if _, ok := pairTransform(nil, 0, 0, 0, 0); ok {
		t.Error("short table accepted")
	}
}

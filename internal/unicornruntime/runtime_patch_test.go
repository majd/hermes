package unicornruntime

import "testing"

func TestPatternOffsets(t *testing.T) {
	got := patternOffsets([]byte("abab"), []byte("ab"))
	if len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Fatalf("offsets = %v", got)
	}
}

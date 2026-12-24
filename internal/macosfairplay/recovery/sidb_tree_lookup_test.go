package recovery

import "testing"

func TestSIDBTreeRawWordGolden(t *testing.T) {
	if got := sidbTreeRawWord(make([]byte, 4), 0); got != 0xd98c9317 {
		t.Fatalf("word = %#x", got)
	}
}

package recovery

import "testing"

func TestSIDBTreeWordDecoding(t *testing.T) {
	if got := sidbTreeWord(make([]byte, 4), 0, 4, 0); got != 0xd98c9317 {
		t.Fatalf("decoded word = %#x", got)
	}
}

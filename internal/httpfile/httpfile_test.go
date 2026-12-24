package httpfile

import "testing"

func TestParseContentRange(t *testing.T) {
	start, end, size, err := parseContentRange("bytes 2-4/10")
	if err != nil || start != 2 || end != 4 || size != 10 {
		t.Fatalf("parseContentRange() = %d, %d, %d, %v", start, end, size, err)
	}
	if _, _, _, err := parseContentRange("bytes 4-2/10"); err == nil {
		t.Error("accepted an inverted range")
	}
}

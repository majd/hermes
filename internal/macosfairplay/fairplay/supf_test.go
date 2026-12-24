package fairplay

import "testing"

func TestParseSUPFRejectsEmptyInput(t *testing.T) {
	if _, err := parseSUPF(nil); err == nil {
		t.Error("empty SUPF accepted")
	}
}

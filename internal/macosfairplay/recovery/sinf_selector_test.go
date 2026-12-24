package recovery

import "testing"

func TestRecoverySINFRejectsEmptyInput(t *testing.T) {
	if _, err := parseRecoverySINF(nil); err == nil {
		t.Error("empty SINF accepted")
	}
}

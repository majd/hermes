package fairplay

import "testing"

func TestParseCurrentSINFModelRejectsEmptyInput(t *testing.T) {
	if _, err := parseCurrentSINFModel(nil); err == nil {
		t.Error("empty model accepted")
	}
}

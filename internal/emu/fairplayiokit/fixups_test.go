package fairplayiokit

import "testing"

func TestParseFairPlayFixupsRejectsEmptyInput(t *testing.T) {
	if _, _, err := parseFairPlayFixups(nil); err == nil {
		t.Error("empty fixups accepted")
	}
}

package emulator

import "testing"

func TestAccountMessageRejectsUnknownSelector(t *testing.T) {
	if (&Runtime{}).accountMessage(0, "", "unknown", false) {
		t.Error("unknown selector accepted")
	}
}

package emulator

import "testing"

func TestMessagePreambleRejectsUnknownClass(t *testing.T) {
	if (&Runtime{}).messagePreamble1(0, "unknown", "unknown", false, false, nil) {
		t.Error("unknown class accepted")
	}
}

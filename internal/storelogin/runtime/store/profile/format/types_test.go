package format

import "testing"

func TestWitnessKey(t *testing.T) {
	if WitnessKey(1, 2) == WitnessKey(2, 1) || WitnessKey(1, 2) == "" {
		t.Error("witness key is not specific")
	}
}

package machine

import "testing"

func TestInitializeRejectsHardware(t *testing.T) {
	if _, err := (&Machine{}).Initialize(nil); err == nil {
		t.Error("missing hardware accepted")
	}
}

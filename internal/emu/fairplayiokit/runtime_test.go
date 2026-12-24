package fairplayiokit

import "testing"

func TestUnknownKernelData(t *testing.T) {
	if _, ok := emulatedKernelData("unknown", nil); ok {
		t.Error("unknown kernel data accepted")
	}
}

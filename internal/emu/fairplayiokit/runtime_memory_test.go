package fairplayiokit

import "testing"

func TestMemoryCopyRejectsOversize(t *testing.T) {
	if _, err := (&emulatedRuntime{}).memoryCopy(1, 1, maximumShimTransfer+1); err == nil {
		t.Error("oversize copy accepted")
	}
}

package machine

import "testing"

func TestAllocationRejectsOversize(t *testing.T) {
	if _, err := (&shims{}).allocateAligned(maxGuestTransfer+1, 16); err == nil {
		t.Error("oversize allocation accepted")
	}
}

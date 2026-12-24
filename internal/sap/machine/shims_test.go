package machine

import "testing"

func TestCheckedSizeRejectsOversize(t *testing.T) {
	if _, err := checkedSize(maxGuestTransfer + 1); err == nil {
		t.Error("oversize transfer accepted")
	}
}

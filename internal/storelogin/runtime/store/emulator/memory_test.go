package emulator

import "testing"

func TestGroupPagesRejectsUnalignedAddress(t *testing.T) {
	if _, err := groupPages([]uint64{1}); err == nil {
		t.Error("unaligned page accepted")
	}
}

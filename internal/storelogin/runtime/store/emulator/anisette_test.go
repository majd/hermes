package emulator

import "testing"

func TestStoreAMDHeadersRejectsInvalidHardware(t *testing.T) {
	if _, err := (&Runtime{}).StoreAMDHeaders("", nil, nil); err == nil {
		t.Error("invalid hardware accepted")
	}
}

package emulator

import "testing"

func TestStoreAMDCallbacks(t *testing.T) {
	callbacks := (&Runtime{}).storeAMDCallbacks()
	if len(callbacks) == 0 || callbacks[0x180574a18] == nil {
		t.Error("StoreAMD callback table is incomplete")
	}
}

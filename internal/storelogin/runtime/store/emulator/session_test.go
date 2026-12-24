package emulator

import "testing"

func TestResolveAddressRejectsUnknownPromise(t *testing.T) {
	if _, err := (&Runtime{}).resolveAddress(1); err == nil {
		t.Error("unknown promise accepted")
	}
}

package machineruntime

import "testing"

func TestGuestRejectsUnavailableEntryPoint(t *testing.T) {
	guest := NewGuest(nil, Config{})
	if _, err := guest.Invoke(0); err == nil {
		t.Error("unavailable entry point accepted")
	}
}

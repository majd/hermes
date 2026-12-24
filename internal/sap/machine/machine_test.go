package machine

import (
	"testing"

	"github.com/majd/hermes/internal/sap/machineruntime"
)

func TestGuestConfigUsesFairPlayTimeout(t *testing.T) {
	machine := &Machine{arm64: machineruntime.NewARM64Compatibility(nil)}
	if config := guestConfig(machine); config.Timeout != sapGuestTimeout {
		t.Fatalf("guest timeout = %s", config.Timeout)
	}
}

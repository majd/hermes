package fairplayd

import (
	"context"
	"testing"
)

func TestDaemonInputValidationAndSeed(t *testing.T) {
	valid := Options{MachineID: make([]byte, 6), DeviceProductID: make([]byte, 20)}
	if err := validateDaemonInputs(context.Background(), []byte{1}, valid); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []Options{{}, {MachineID: make([]byte, 5)}, {MachineID: make([]byte, 6), DeviceProductID: []byte{1}}} {
		if err := validateDaemonInputs(context.Background(), []byte{1}, invalid); err == nil {
			t.Errorf("accepted invalid options: %+v", invalid)
		}
	}
	if first, second := fairPlayRandomSeed(valid), fairPlayRandomSeed(valid); first == 0 || first != second {
		t.Errorf("seed is not deterministic: %d, %d", first, second)
	}
}

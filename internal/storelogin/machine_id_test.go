package storelogin

import "testing"

func TestMachineIdentityRejectsInvalidMAC(t *testing.T) {
	if _, _, err := machineIdentity("invalid"); err == nil {
		t.Error("invalid MAC accepted")
	}
}

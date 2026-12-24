package machineruntime

import "testing"

func TestARM64GeneralRegisterBounds(t *testing.T) {
	if _, ok := arm64GeneralRegister(31); ok {
		t.Error("zero register mapped as general register")
	}
}

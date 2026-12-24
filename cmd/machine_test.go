package cmd

import "testing"

func TestRuntimeMachineIDRejectsEmptyInterface(t *testing.T) {
	if _, err := runtimeMachineID(" "); err == nil {
		t.Fatal("empty interface unexpectedly succeeded")
	}
}

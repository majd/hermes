package emulator

import "testing"

func TestNewUUIDString(t *testing.T) {
	runtime := &Runtime{}
	if first, second := runtime.newUUIDString(), runtime.newUUIDString(); first == "" || first == second {
		t.Error("UUID generation failed")
	}
}

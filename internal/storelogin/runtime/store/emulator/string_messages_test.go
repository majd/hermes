package emulator

import "testing"

func TestUnknownStringMessageIsNoop(t *testing.T) {
	runtime := &Runtime{}
	runtime.messageGroup20(0, "unknown", "", nil)
	if runtime.fault != nil {
		t.Fatal(runtime.fault)
	}
}

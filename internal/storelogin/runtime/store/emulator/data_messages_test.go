package emulator

import "testing"

func TestUnknownDataMessageIsNoop(t *testing.T) {
	runtime := &Runtime{}
	runtime.messageGroup10(0, "unknown", "", nil)
	if runtime.fault != nil {
		t.Fatal(runtime.fault)
	}
}

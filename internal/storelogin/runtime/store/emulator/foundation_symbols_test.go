package emulator

import "testing"

func TestUnknownFoundationSymbolIsNoop(t *testing.T) {
	runtime := &Runtime{}
	runtime.symbolGroup11("unknown")
	if runtime.fault != nil {
		t.Fatal(runtime.fault)
	}
}

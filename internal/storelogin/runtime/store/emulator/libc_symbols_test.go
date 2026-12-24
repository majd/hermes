package emulator

import "testing"

func TestUnknownLibcSymbolIsNoop(t *testing.T) {
	runtime := &Runtime{}
	runtime.symbolGroup19("unknown")
	if runtime.fault != nil {
		t.Fatal(runtime.fault)
	}
}

package emulator

import "testing"

func TestUnknownSystemSymbolIsNoop(t *testing.T) {
	runtime := &Runtime{}
	runtime.symbolGroup3("unknown")
	if runtime.fault != nil {
		t.Fatal(runtime.fault)
	}
}

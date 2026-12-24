package emulator

import "testing"

func TestAsyncSymbolRejectsUnknownName(t *testing.T) {
	if (&Runtime{}).asyncSymbol("unknown") {
		t.Error("unknown symbol accepted")
	}
}

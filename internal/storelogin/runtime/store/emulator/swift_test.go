package emulator

import "testing"

func TestSwiftSymbolRejectsUnknownName(t *testing.T) {
	if (&Runtime{}).swiftSymbol("unknown") {
		t.Error("unknown symbol accepted")
	}
}

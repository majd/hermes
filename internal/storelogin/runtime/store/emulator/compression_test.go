package emulator

import "testing"

func TestCompressionSymbolRejectsUnknownName(t *testing.T) {
	if (&Runtime{}).compressionSymbol("unknown") {
		t.Error("unknown compression symbol accepted")
	}
}

package emulator

import "testing"

func TestSwiftMetadataGroupCompletesDispatchedName(t *testing.T) {
	if !(&Runtime{}).swiftSymbolGroup11("unknown") {
		t.Error("dispatched symbol was not completed")
	}
}

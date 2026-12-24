package emulator

import "testing"

func TestSwiftCollectionGroupCompletesDispatchedName(t *testing.T) {
	if !(&Runtime{}).swiftSymbolGroup2("unknown") {
		t.Error("dispatched symbol was not completed")
	}
}

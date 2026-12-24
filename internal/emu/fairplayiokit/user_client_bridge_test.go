package fairplayiokit

import "testing"

func TestResolveUserClientSymbolsRejectsEmptyImage(t *testing.T) {
	if _, err := resolveUserClientSymbols(&loadedImage{}); err == nil {
		t.Error("empty image accepted")
	}
}

package emulator

import "testing"

func TestUnknownSymbolPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("unknown symbol did not panic")
		}
	}()
	(&Runtime{}).symbol("unknown")
}

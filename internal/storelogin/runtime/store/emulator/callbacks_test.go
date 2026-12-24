package emulator

import "testing"

func TestCopyZeroBlockRunsCompletion(t *testing.T) {
	called := false
	(&Runtime{}).copyBlock(0, func(uint64) { called = true })
	if !called {
		t.Error("completion was not called")
	}
}

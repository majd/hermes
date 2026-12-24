package emulator

import "testing"

func TestConfigureExecutionRejectsEmptyRequest(t *testing.T) {
	if err := (&Runtime{}).configureExecution(Request{}); err == nil {
		t.Error("empty request accepted")
	}
}

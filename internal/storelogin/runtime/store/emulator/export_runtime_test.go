package emulator

import "testing"

func TestRecoveredError(t *testing.T) {
	if recoveredError("stage", "failure") == nil || recoveredError("stage", nil) == nil {
		t.Error("recovered error conversion failed")
	}
}

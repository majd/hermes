package emulator

import "testing"

func TestCredentialTaskRejectsMissingObjects(t *testing.T) {
	if _, err := (&Runtime{objects: map[uint64]*Object{}}).newCredentialTask(0, 0, "", 0); err == nil {
		t.Error("missing objects accepted")
	}
}

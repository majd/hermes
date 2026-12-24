package unicorn

import "testing"

func TestCheckpointRejectsNilEngine(t *testing.T) {
	if _, err := (*Engine)(nil).BeginMemoryCheckpoint(4096); err == nil {
		t.Error("nil engine accepted")
	}
}

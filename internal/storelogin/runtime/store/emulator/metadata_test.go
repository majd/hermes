package emulator

import "testing"

func TestPrepareMetadataRejectsInvalidJSON(t *testing.T) {
	if _, err := prepareMetadata(nil); err == nil {
		t.Error("invalid metadata accepted")
	}
}

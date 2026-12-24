package recovery

import "testing"

func TestSIDBRegistryRejectsEmptyInput(t *testing.T) {
	if _, err := parseDecodedSIDBRegistry(nil, 0); err == nil {
		t.Error("empty SIDB accepted")
	}
}

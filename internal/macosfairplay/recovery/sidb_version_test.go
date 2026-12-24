package recovery

import "testing"

func TestSIDBVersionRejectsEmptyInput(t *testing.T) {
	if _, err := readSIDBSchemaVersion(nil, 0, 0); err == nil {
		t.Error("empty version accepted")
	}
}

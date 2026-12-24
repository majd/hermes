package recovery

import "testing"

func TestClassValuWindowRejectsOffset(t *testing.T) {
	if _, err := deriveClassValuWindow(decodedSIDBRecord{}, -1); err == nil {
		t.Error("negative offset accepted")
	}
}

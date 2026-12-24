package recovery

import "testing"

func TestNativeSIDBRootCursorRejectsHardware(t *testing.T) {
	if _, err := nativeSIDBRootCursor(nil); err == nil {
		t.Error("missing hardware accepted")
	}
}

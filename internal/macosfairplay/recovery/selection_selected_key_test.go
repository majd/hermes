package recovery

import "testing"

func TestSelectedEnrollmentKeyRejectsShortTail(t *testing.T) {
	if _, err := deriveSelectedEnrollmentKey(nil, 0); err == nil {
		t.Error("short tail accepted")
	}
}

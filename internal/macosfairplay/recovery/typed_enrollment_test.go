package recovery

import "testing"

func TestEnrollmentSelectorRejectsEmptyInput(t *testing.T) {
	if _, _, err := enrollmentSINFSelector(nil); err == nil {
		t.Error("empty SINF accepted")
	}
}

package recovery

import "testing"

func TestSIDBAuthenticationRejectsEmptyInput(t *testing.T) {
	if err := validateSIDBContainerAuthentication(nil, nil); err == nil {
		t.Error("empty SIDB accepted")
	}
}

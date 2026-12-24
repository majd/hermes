package recovery

import "testing"

func TestCurrentSINFPrivateSourceRejectsEmptyInput(t *testing.T) {
	if _, err := currentSINFPrivateSource(nil); err == nil {
		t.Error("empty SINF accepted")
	}
}

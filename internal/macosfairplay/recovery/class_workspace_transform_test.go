package recovery

import "testing"

func TestClassWorkspaceGaloisZero(t *testing.T) {
	if classWorkspaceGaloisMultiply(0, 7) != 0 {
		t.Error("zero product was nonzero")
	}
}

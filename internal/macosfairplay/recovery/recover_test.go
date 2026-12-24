package recovery

import "testing"

func TestRecoverDataRejectsEmptyOptions(t *testing.T) {
	if _, err := RecoverData(DataOptions{}); err == nil {
		t.Error("empty recovery accepted")
	}
}

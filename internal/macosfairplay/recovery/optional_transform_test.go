package recovery

import "testing"

func TestOuterOptionalActive(t *testing.T) {
	if !outerOptionalActive(0x976dec80) || outerOptionalActive(0) {
		t.Error("optional marker misclassified")
	}
}

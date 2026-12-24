package emulator

import "testing"

func TestASCIIClassification(t *testing.T) {
	if !isASCII("abc") || isASCII("é") {
		t.Error("ASCII misclassified")
	}
}

package profilegen

import "testing"

func TestMangledNameLengthRejectsInvalidInput(t *testing.T) {
	if _, err := mangledNameLength(nil); err == nil {
		t.Error("empty mangled name accepted")
	}
}

package machimage

import (
	"testing"

	"github.com/blacktop/go-macho"
)

func TestStandaloneImageValidation(t *testing.T) {
	if _, err := Open("empty", nil); err == nil {
		t.Error("empty Mach-O accepted")
	}
	if _, err := (&Image{file: &macho.File{}}).Entry(0); err == nil {
		t.Error("missing entry point accepted")
	}
}

func TestStandaloneCodeSectionSelection(t *testing.T) {
	if !standaloneCodeSection("__text") || standaloneCodeSection("__const") {
		t.Error("standalone code section misclassified")
	}
}

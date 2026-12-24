package fairplayiokit

import (
	"github.com/blacktop/go-macho"
	"testing"
)

func TestImageContainsAddressEmptyImage(t *testing.T) {
	if imageContainsAddress(&macho.File{}, 1) {
		t.Error("empty image contained address")
	}
}

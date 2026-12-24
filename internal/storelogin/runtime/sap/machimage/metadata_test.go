package machimage

import (
	"testing"

	"github.com/blacktop/go-macho"
)

func TestEmptyImageInstructionRanges(t *testing.T) {
	if ranges := (&Image{file: &macho.File{}}).InstructionRanges(); len(ranges) != 0 {
		t.Fatalf("ranges = %v", ranges)
	}
}

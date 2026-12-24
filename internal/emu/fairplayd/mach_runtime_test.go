package fairplayd

import (
	"math"
	"testing"
)

func TestMachRuntimeHelpers(t *testing.T) {
	if !isAnonymousMapDescriptor(math.MaxUint64) || !isAnonymousMapDescriptor(uint64(math.MaxUint32)) || isAnonymousMapDescriptor(1) {
		t.Error("anonymous map descriptor classification is incorrect")
	}
	if byteIndex([]byte{3, 4, 5}, 4) != 1 || byteIndex(nil, 4) != -1 {
		t.Error("byteIndex returned an incorrect position")
	}
	if align(0x1001, 0x1000) != 0x2000 {
		t.Error("align did not advance to the next page")
	}
}

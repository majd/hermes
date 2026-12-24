package fairplayiokit

import (
	"math"
	"testing"
)

func TestCheckedArithmetic(t *testing.T) {
	if _, overflow := add(math.MaxUint64, 1); !overflow {
		t.Error("overflow missed")
	}
	if got, err := addSigned(7, -2); err != nil || got != 5 {
		t.Fatalf("%d %v", got, err)
	}
}

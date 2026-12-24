package machoutil

import (
	"math"
	"testing"
)

func TestAddressArithmetic(t *testing.T) {
	for _, tc := range []struct {
		value uint64
		delta int64
		want  uint64
		fail  bool
	}{{7, -2, 5, false}, {math.MaxUint64, 1, 0, true}, {0, -1, 0, true}, {1 << 63, math.MinInt64, 0, false}} {
		if got, err := AddSigned(tc.value, tc.delta); got != tc.want || (err != nil) != tc.fail {
			t.Fatalf("AddSigned(%d, %d) = %d, %v", tc.value, tc.delta, got, err)
		}
	}
	if got := Align(4097, 4096); got != 8192 {
		t.Fatalf("Align = %d", got)
	}
}

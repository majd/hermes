package profilegen

import "testing"

func TestAtomicValueAdd(t *testing.T) {
	if got := atomicValue(0, 2, 3, func(v uint64) int64 { return int64(v) }); got != 5 {
		t.Fatal(got)
	}
}

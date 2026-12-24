package profilegen

import "testing"

func TestDataReferencesEmpty(t *testing.T) {
	calls := 0
	dataReferences(nil, 0, func(uint64) { calls++ })
	if calls != 0 {
		t.Fatal(calls)
	}
}

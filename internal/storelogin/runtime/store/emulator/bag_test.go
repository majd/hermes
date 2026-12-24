package emulator

import "testing"

func TestFrozenBagRejectsEmptyValues(t *testing.T) {
	if _, err := (&Runtime{objects: map[uint64]*Object{}}).frozenBagFromValues(nil); err == nil {
		t.Error("empty bag accepted")
	}
}

package machine

import "testing"

func TestCoalesceFreeBlocks(t *testing.T) {
	s := &shims{freeBlocks: []freeBlock{{address: 1, size: 2}, {address: 3, size: 4}}}
	s.coalesceFreeBlocks()
	if len(s.freeBlocks) != 1 || s.freeBlocks[0].size != 6 {
		t.Fatalf("blocks = %+v", s.freeBlocks)
	}
}

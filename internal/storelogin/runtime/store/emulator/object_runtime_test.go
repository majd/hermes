package emulator

import "testing"

func TestAllocTracksAllocation(t *testing.T) {
	runtime := &Runtime{allocations: map[uint64]uint64{}, cursor: 0x1000}
	address := runtime.alloc(8)
	if runtime.allocations[address] != 16 {
		t.Error("allocation not tracked")
	}
}

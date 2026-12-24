package machimage

import (
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/majd/hermes/internal/machoutil"
)

// PatchSlots writes bindings whose storage is inside the image and returns the
// bindings that still require external guest memory.
func (i *Image) PatchSlots(slots map[uint64]string, resolve func(string) (uint64, error)) (map[uint64]string, error) {
	external := make(map[uint64]string)
	for address, name := range slots {
		patched := false
		for _, segment := range i.segments {
			if address < segment.Addr || address-segment.Addr > segment.Filesz || pointerSize > segment.Filesz-(address-segment.Addr) {
				continue
			}
			value, err := resolve(name)
			if err != nil {
				return nil, fmt.Errorf("resolve %s for %s: %w", name, i.name, err)
			}
			if err := i.putPointer(segment.Offset+address-segment.Addr, value); err != nil {
				return nil, err
			}
			patched = true
			break
		}
		if !patched {
			external[address] = name
		}
	}
	return external, nil
}

func (i *Image) Load(memory Memory) error {
	if !i.relocated {
		return fmt.Errorf("%s must be relocated before loading", i.name)
	}
	if i.standalone {
		return i.loadContiguous(memory)
	}
	ranges, err := i.loadRanges()
	if err != nil {
		return err
	}
	if err := i.mapRanges(memory, ranges); err != nil {
		return err
	}
	return i.writeSegments(memory)
}

type memoryRange struct{ start, end uint64 }

func (i *Image) loadRanges() ([]memoryRange, error) {
	ranges := make([]memoryRange, 0, len(i.segments))
	for _, item := range i.segments {
		if item.Name == "__PAGEZERO" || item.Memsz == 0 {
			continue
		}
		if item.Addr < i.base {
			return nil, fmt.Errorf("segment %s in %s precedes image base", item.Name, i.name)
		}
		address, overflow := machoutil.Add(i.loadedBase, item.Addr-i.base)
		if overflow {
			return nil, fmt.Errorf("segment %s address overflows in %s", item.Name, i.name)
		}
		end, overflow := machoutil.Add(address, item.Memsz)
		if overflow {
			return nil, fmt.Errorf("segment %s range overflows in %s", item.Name, i.name)
		}
		ranges = append(ranges, memoryRange{start: address - address%pageSize, end: machoutil.Align(end, pageSize)})
	}
	if len(ranges) == 0 {
		return nil, fmt.Errorf("%s has no loadable segments", i.name)
	}
	sort.Slice(ranges, func(left, right int) bool { return ranges[left].start < ranges[right].start })
	merged := ranges[:0]
	for _, current := range ranges {
		last := len(merged) - 1
		if last >= 0 && current.start <= merged[last].end {
			merged[last].end = max(merged[last].end, current.end)
			continue
		}
		merged = append(merged, current)
	}
	return merged, nil
}

func (i *Image) mapRanges(memory Memory, ranges []memoryRange) error {
	var mapped uint64
	for _, item := range ranges {
		size := item.end - item.start
		mapped, _ = machoutil.Add(mapped, size)
		if mapped > maxImageSpan {
			return fmt.Errorf("mapped segments make %s too large", i.name)
		}
		if err := memory.MemMap(item.start, size); err != nil {
			return fmt.Errorf("map %s: %w", i.name, err)
		}
	}
	return nil
}

func (i *Image) writeSegments(memory Memory) error {
	var buffer []byte
	if len(i.modified) > 0 || len(i.instructions) > 0 {
		buffer = make([]byte, min(128<<10, len(i.data)))
	}
	for _, item := range i.segments {
		if item.Name == "__PAGEZERO" || item.Filesz == 0 {
			continue
		}
		end, overflow := machoutil.Add(item.Offset, item.Filesz)
		if overflow || end > uint64(len(i.data)) {
			return fmt.Errorf("segment %s data exceeds %s", item.Name, i.name)
		}
		address, overflow := machoutil.Add(i.loadedBase, item.Addr-i.base)
		if overflow {
			return fmt.Errorf("segment %s address overflows in %s", item.Name, i.name)
		}
		if err := i.writeSegment(memory, address, item.Offset, end, buffer); err != nil {
			return fmt.Errorf("write segment %s from %s: %w", item.Name, i.name, err)
		}
	}
	return nil
}

func (i *Image) putPointer(offset, value uint64) error {
	end, overflow := machoutil.Add(offset, 8)
	if overflow || end > uint64(len(i.data)) {
		return fmt.Errorf("fixup at %#x exceeds %s", offset, i.name)
	}
	var data [8]byte
	binary.LittleEndian.PutUint64(data[:], value)
	i.writeAt(offset, data[:])
	return nil
}

package machimage

import (
	"fmt"

	"github.com/majd/hermes/internal/machoutil"
)

// LoadSparse maps runtime segments independently and omits __LINKEDIT.
func (i *Image) LoadSparse(memory Memory) error {
	if !i.relocated {
		return fmt.Errorf("%s must be relocated before loading", i.name)
	}
	ranges, err := i.sparseRanges()
	if err != nil {
		return err
	}
	for _, item := range ranges {
		if err := memory.MemMap(item.begin, item.end-item.begin); err != nil {
			return fmt.Errorf("map sparse %s segment at %#x: %w", i.name, item.begin, err)
		}
	}
	return i.writeSparseSegments(memory)
}

type sparseRange struct{ begin, end uint64 }

func (i *Image) sparseRanges() ([]sparseRange, error) {
	var ranges []sparseRange
	for _, item := range i.segments {
		if item.Name == "__PAGEZERO" || item.Name == "__LINKEDIT" || item.Memsz == 0 {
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
		begin := address &^ (pageSize - 1)
		end = machoutil.Align(end, pageSize)
		if end-begin > maxImageSpan {
			return nil, fmt.Errorf("segment %s makes %s too large", item.Name, i.name)
		}
		ranges = append(ranges, sparseRange{begin: begin, end: end})
	}
	return ranges, nil
}

func (i *Image) writeSparseSegments(memory Memory) error {
	var buffer []byte
	if len(i.modified) > 0 || len(i.instructions) > 0 {
		buffer = make([]byte, min(128<<10, len(i.data)))
	}
	for _, item := range i.segments {
		if item.Name == "__PAGEZERO" || item.Name == "__LINKEDIT" || item.Filesz == 0 {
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
			return fmt.Errorf("write sparse segment %s from %s: %w", item.Name, i.name, err)
		}
	}
	return nil
}

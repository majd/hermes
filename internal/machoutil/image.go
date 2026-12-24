package machoutil

import (
	"fmt"

	"github.com/blacktop/go-macho"
)

func ValidateSegments(image string, length uint64, segments []*macho.Segment) error {
	for _, item := range segments {
		if item.Filesz > item.Memsz {
			return fmt.Errorf("segment %s file data exceeds its memory size in %s", item.Name, image)
		}
		if _, overflow := Add(item.Addr, item.Memsz); overflow {
			return fmt.Errorf("segment %s address range overflows in %s", item.Name, image)
		}
		end, overflow := Add(item.Offset, item.Filesz)
		if overflow || end > length {
			return fmt.Errorf("segment %s data exceeds %s", item.Name, image)
		}
	}
	return nil
}

func SegmentFileOffset(image string, length uint64, segments []*macho.Segment, name string, offset, size uint64) (uint64, error) {
	for _, item := range segments {
		if item.Name != name {
			continue
		}
		segmentEnd, overflow := Add(offset, size)
		if overflow || segmentEnd > item.Memsz {
			return 0, fmt.Errorf("fixup at %#x exceeds segment %s in %s", offset, name, image)
		}
		if segmentEnd > item.Filesz {
			return 0, fmt.Errorf("fixup at %#x exceeds file data for segment %s in %s", offset, name, image)
		}
		result, overflow := Add(item.Offset, offset)
		if overflow {
			return 0, fmt.Errorf("fixup offset overflows in %s", image)
		}
		end, overflow := Add(result, size)
		if overflow || end > length {
			return 0, fmt.Errorf("fixup at %#x exceeds %s", result, image)
		}
		return result, nil
	}
	return 0, fmt.Errorf("fixup references unknown segment %s in %s", name, image)
}

func SymbolAddress(file *macho.File, image, name string, base, loadBase uint64) (uint64, error) {
	address, err := file.FindSymbolAddress(name)
	if err != nil {
		return 0, fmt.Errorf("find %s in %s: %w", name, image, err)
	}
	if address < base {
		return 0, fmt.Errorf("symbol %s in %s precedes image base", name, image)
	}
	result, overflow := Add(loadBase, address-base)
	if overflow {
		return 0, fmt.Errorf("symbol %s address overflows in %s", name, image)
	}
	return result, nil
}

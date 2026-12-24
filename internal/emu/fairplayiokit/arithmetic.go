package fairplayiokit

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/blacktop/go-macho"
)

func fileOffsetToVM(file *macho.File, offset uint64) (uint64, error) {
	for _, segment := range file.Segments() {
		if offset < segment.Offset || offset >= segment.Offset+segment.Filesz {
			continue
		}
		return segment.Addr + offset - segment.Offset, nil
	}
	return 0, fmt.Errorf("FairPlayIOKit fixup at file offset %#x has no segment", offset)
}

func readFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}
	if info.Size() <= 0 || info.Size() > limit {
		return nil, fmt.Errorf("file size must be between 1 and %d bytes", limit)
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	return data, nil
}

func add(left, right uint64) (uint64, bool) {
	if right > math.MaxUint64-left {
		return 0, true
	}
	return left + right, false
}

func addSigned(value uint64, addend int64) (uint64, error) {
	if addend >= 0 {
		result, overflow := add(value, uint64(addend))
		if overflow {
			return 0, errors.New("FairPlayIOKit bind addend overflows")
		}
		return result, nil
	}
	amount := uint64(-(addend + 1)) + 1
	if amount > value {
		return 0, errors.New("FairPlayIOKit bind addend underflows")
	}
	return value - amount, nil
}

func align(value, alignment uint64) (uint64, bool) {
	if value > math.MaxUint64-(alignment-1) {
		return 0, true
	}
	return (value + alignment - 1) &^ (alignment - 1), false
}

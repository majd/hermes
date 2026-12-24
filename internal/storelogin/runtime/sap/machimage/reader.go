package machimage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/blacktop/go-macho/types"
)

// ReadARM64 consumes exactly size bytes, retaining only the arm64e image of a
// universal binary. A caller can hash the entire input with an io.TeeReader.
func ReadARM64(input io.Reader, size int) ([]byte, error) {
	if size < 0 {
		return nil, errors.New("invalid image size")
	}
	var header [8]byte
	prefix := min(size, 4)
	if _, err := io.ReadFull(input, header[:prefix]); err != nil {
		return nil, fmt.Errorf("read image magic: %w", err)
	}
	if prefix < 4 || binary.BigEndian.Uint32(header[:]) != types.MagicFat.Int() {
		return readThinImage(input, size, header[:prefix])
	}
	if size < 8 {
		return nil, errors.New("truncated universal binary header")
	}
	if _, err := io.ReadFull(input, header[4:]); err != nil {
		return nil, fmt.Errorf("read universal binary header: %w", err)
	}
	count := uint64(binary.BigEndian.Uint32(header[4:]))
	if !validFatArchitectureCount(int64(count), int64(size)) {
		return nil, errors.New("invalid universal binary architecture count")
	}
	offset, length, err := readARM64eArchitecture(input, count, uint64(size))
	if err != nil {
		return nil, err
	}
	buffer := make([]byte, 256<<10)
	if err := discardImageBytes(input, offset-(8+count*20), buffer); err != nil {
		return nil, fmt.Errorf("read universal binary prefix: %w", err)
	}
	data := make([]byte, int(length))
	if _, err := io.ReadFull(input, data); err != nil {
		return nil, fmt.Errorf("read arm64e image: %w", err)
	}
	if err := discardImageBytes(input, uint64(size)-offset-length, buffer); err != nil {
		return nil, fmt.Errorf("read universal binary suffix: %w", err)
	}
	return data, nil
}

func readARM64eArchitecture(input io.Reader, count, size uint64) (uint64, uint64, error) {
	var offset, length uint64
	var arch [20]byte
	for range count {
		if _, err := io.ReadFull(input, arch[:]); err != nil {
			return 0, 0, fmt.Errorf("read universal binary architecture: %w", err)
		}
		if length != 0 || !isARM64eArchitecture(arch[:]) {
			continue
		}
		offset = uint64(binary.BigEndian.Uint32(arch[8:]))
		length = uint64(binary.BigEndian.Uint32(arch[12:]))
		if length == 0 || offset < 8+count*20 || offset+length > size {
			return 0, 0, errors.New("arm64e slice exceeds input size or overlaps universal binary header")
		}
	}
	if length == 0 {
		return 0, 0, errors.New("universal binary has no arm64e slice")
	}
	return offset, length, nil
}

func readThinImage(input io.Reader, size int, prefix []byte) ([]byte, error) {
	data := make([]byte, size)
	copy(data, prefix)
	if _, err := io.ReadFull(input, data[len(prefix):]); err != nil {
		return nil, fmt.Errorf("read thin image: %w", err)
	}
	return data, nil
}

func discardImageBytes(input io.Reader, count uint64, buffer []byte) error {
	for count > 0 {
		size := min(count, uint64(len(buffer)))
		if _, err := io.ReadFull(input, buffer[:size]); err != nil {
			return fmt.Errorf("consume image bytes: %w", err)
		}
		count -= size
	}
	return nil
}

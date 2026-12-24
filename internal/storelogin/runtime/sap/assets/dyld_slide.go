package assets

import (
	"encoding/binary"
	"fmt"
)

func readDyldSlideArray(mapping dyldCacheMapping, offset, count uint32) ([]uint16, error) {
	if count == 0 {
		return nil, nil
	}
	data := make([]byte, uint64(count)*2)
	if _, err := mapping.member.file.ReadAt(data, int64(mapping.slideInfoOffset+uint64(offset))); err != nil {
		return nil, fmt.Errorf("read shared-cache slide table: %w", err)
	}
	values := make([]uint16, count)
	for index := range values {
		values[index] = binary.LittleEndian.Uint16(data[index*2:])
	}
	return values, nil
}

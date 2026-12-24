package unicornruntime

import (
	"bytes"
)

func patternOffsets(data, pattern []byte) []int {
	var offsets []int
	for start := 0; start < len(data); {
		offset := bytes.Index(data[start:], pattern)
		if offset < 0 {
			break
		}
		offset += start
		offsets = append(offsets, offset)
		start = offset + len(pattern)
	}
	return offsets
}

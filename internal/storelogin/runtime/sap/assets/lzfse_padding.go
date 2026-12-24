package assets

import (
	"encoding/binary"
	"errors"
)

// padLZFSEStreams supplies unused low accumulator bytes for short FSE streams.
// Apple's decoder can read those bytes before the payload; the pure Go decoder
// bounds each stream separately and otherwise rejects valid short payloads.
// This is only used on authenticated AEA data, whose decoded SHA-256 is checked.
func padLZFSEStreams(src []byte) ([]byte, error) {
	var out []byte
	for len(src) >= 4 {
		magic := binary.LittleEndian.Uint32(src)
		if magic == 0x24787662 {
			return append(out, src...), nil
		}
		if len(src) < 12 {
			return nil, errors.New("short LZFSE block")
		}
		if magic == 0x2d787662 || magic == 0x6e787662 {
			size := 8 + int(binary.LittleEndian.Uint32(src[4:]))
			if magic == 0x6e787662 {
				size = 12 + int(binary.LittleEndian.Uint32(src[8:]))
			}
			if size > len(src) {
				return nil, errors.New("truncated LZFSE block")
			}
			out = append(out, src[:size]...)
			src = src[size:]
			continue
		}
		header, literals, matches, v0, v1, err := lzfseCompressedHeader(src, magic)
		if err != nil {
			return nil, err
		}
		if header > len(src) || literals > len(src)-header || matches > len(src)-header-literals {
			return nil, errors.New("truncated LZFSE payload")
		}
		lp, mp := max(0, 8-literals), max(0, 8-matches)
		h := append([]byte(nil), src[:header]...)
		if magic == 0x32787662 {
			binary.LittleEndian.PutUint64(h[8:], v0&^(uint64(0xfffff)<<20)|uint64(literals+lp)<<20)
			binary.LittleEndian.PutUint64(h[16:], v1&^(uint64(0xfffff)<<40)|uint64(matches+mp)<<40)
		} else {
			binary.LittleEndian.PutUint32(h[8:], uint32(literals+lp+matches+mp))
			binary.LittleEndian.PutUint32(h[20:], uint32(literals+lp))
			binary.LittleEndian.PutUint32(h[24:], uint32(matches+mp))
		}
		out = append(out, h...)
		out = append(out, make([]byte, lp)...)
		out = append(out, src[header:header+literals]...)
		out = append(out, make([]byte, mp)...)
		out = append(out, src[header+literals:header+literals+matches]...)
		src = src[header+literals+matches:]
	}
	return nil, errors.New("missing LZFSE end marker")
}

func lzfseCompressedHeader(source []byte, magic uint32) (int, int, int, uint64, uint64, error) {
	switch magic {
	case 0x32787662:
		if len(source) < 32 {
			return 0, 0, 0, 0, 0, errors.New("short LZFSE V2 header")
		}
		v0, v1 := binary.LittleEndian.Uint64(source[8:]), binary.LittleEndian.Uint64(source[16:])
		header := int(binary.LittleEndian.Uint32(source[24:]))
		if header < 32 {
			return 0, 0, 0, 0, 0, errors.New("invalid LZFSE V2 header")
		}
		return header, int(v0 >> 20 & 0xfffff), int(v1 >> 40 & 0xfffff), v0, v1, nil
	case 0x31787662:
		if len(source) < 772 {
			return 0, 0, 0, 0, 0, errors.New("short LZFSE V1 header")
		}
		return 772, int(binary.LittleEndian.Uint32(source[20:])), int(binary.LittleEndian.Uint32(source[24:])), 0, 0, nil
	default:
		return 0, 0, 0, 0, 0, errors.New("unknown LZFSE block")
	}
}

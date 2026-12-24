package lzfse

import "testing"

func TestInvalidCompressedBuffers(t *testing.T) {
	if DecodeBuffer([]byte("invalid")) != nil || DecodeBufferInto([]byte("invalid"), make([]byte, 8)) != 0 || DecodeLZVNBuffer([]byte("invalid"), make([]byte, 8)) != 0 {
		t.Error("invalid compressed data was accepted")
	}
}

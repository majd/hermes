package runtimefairplay

import (
	"encoding/binary"
	"testing"
)

func TestCoreFPVersionReplyEncoding(t *testing.T) {
	reply := coreFPVersionReply()
	if len(reply) == 0 || len(reply)%4 != 0 || binary.LittleEndian.Uint32(reply) == 0 {
		t.Fatalf("invalid CoreFP version reply: %x", reply)
	}
}

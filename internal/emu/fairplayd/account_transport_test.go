package fairplayd

import (
	"encoding/binary"
	"testing"
)

func TestAccountTransportHelpers(t *testing.T) {
	for input, expected := range map[uint32]uint32{16: 16, 17: 17, 18: 18, 19: 17, 20: 17, 21: 18, 22: 22} {
		if actual := receivedMachDisposition(input); actual != expected {
			t.Errorf("disposition %d: got %d, want %d", input, actual, expected)
		}
	}
	message := make([]byte, 24)
	binary.LittleEndian.PutUint32(message[0:4], 18|17<<8)
	binary.LittleEndian.PutUint32(message[8:12], 11)
	binary.LittleEndian.PutUint32(message[12:16], 22)
	translateMachHeaderForReceive(message)
	if binary.LittleEndian.Uint32(message[8:12]) != 22 || binary.LittleEndian.Uint32(message[12:16]) != 11 {
		t.Errorf("translated ports = %d, %d", binary.LittleEndian.Uint32(message[8:12]), binary.LittleEndian.Uint32(message[12:16]))
	}
	callbacks := []registeredCallback{{name: "fallback", port: 1}, {name: "target", port: 2}}
	if selected := callbackForRequest(callbacks, "target", 0); selected.port != 2 {
		t.Errorf("selected callback port = %d, want 2", selected.port)
	}
	trailer := make([]byte, 52)
	populateAuditTrailer(trailer)
	if size, uid := binary.LittleEndian.Uint32(trailer[4:8]), binary.LittleEndian.Uint32(trailer[12:16]); size != 52 || uid != 501 {
		t.Errorf("audit trailer size/uid = %d/%d", size, uid)
	}
}

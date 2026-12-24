package machine

import "testing"

func TestReceivedMachDisposition(t *testing.T) {
	if receivedMachDisposition(20) != 17 || receivedMachDisposition(21) != 18 {
		t.Error("disposition translation failed")
	}
}

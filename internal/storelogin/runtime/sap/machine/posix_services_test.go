package machine

import "testing"

func TestCallbackCompleteRequiresReturnAddress(t *testing.T) {
	if err := (&shims{}).callbackComplete(); err == nil {
		t.Error("missing callback return accepted")
	}
}

package emulator

import "testing"

func TestClassMessageHandlerRejectsUnknownSelector(t *testing.T) {
	if classMessageHandler("unknown") != nil {
		t.Error("unknown selector resolved")
	}
}

package emulator

import "testing"

func TestMessageHandlerRejectsUnknownSelector(t *testing.T) {
	if messageHandler("unknown") != nil {
		t.Error("unknown selector resolved")
	}
}

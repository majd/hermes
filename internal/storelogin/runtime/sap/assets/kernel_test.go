package assets

import "testing"

func TestIM4PPayloadRejectsEmptyInput(t *testing.T) {
	if _, err := im4pPayload(nil); err == nil {
		t.Error("empty IM4P accepted")
	}
}

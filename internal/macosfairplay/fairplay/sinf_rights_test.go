package fairplay

import "testing"

func TestCurrentSINFRightsPayloadGeometryRejectsEmptyInput(t *testing.T) {
	if err := ValidateCurrentSINFRights(nil); err == nil {
		t.Error("empty rights accepted")
	}
}

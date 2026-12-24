package fairplay

import "testing"

func TestResolveIPALicensesRejectsNoImages(t *testing.T) {
	if _, _, err := resolveIPALicenses(ipaInventory{}, nil, nil); err == nil {
		t.Error("empty inventory accepted")
	}
}

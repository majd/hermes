package profilegen

import "testing"

func TestAddFeatureFlagsRejectsInvalidDocument(t *testing.T) {
	if err := addFeatureFlags(map[string]bool{}, "domain", []byte{0xff}); err == nil {
		t.Error("invalid feature document accepted")
	}
}

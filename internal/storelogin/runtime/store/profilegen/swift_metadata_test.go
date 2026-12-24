package profilegen

import "testing"

func TestNewMetadataProfile(t *testing.T) {
	if profile := newMetadataProfile(); profile == nil {
		t.Error("nil profile")
	}
}

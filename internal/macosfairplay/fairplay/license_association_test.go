package fairplay

import "testing"

func TestSelectManifestSINFSourceRejectsEmptySet(t *testing.T) {
	if _, err := selectManifestSINFSource(nil, "x", nil, false); err == nil {
		t.Error("empty sources accepted")
	}
}

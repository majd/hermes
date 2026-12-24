package assets

import "testing"

func TestBundleFromDirectoryRejectsMissingFiles(t *testing.T) {
	if _, err := bundleFromDirectory(t.TempDir()); err == nil {
		t.Error("empty bundle accepted")
	}
}

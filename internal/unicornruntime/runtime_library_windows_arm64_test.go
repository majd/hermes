//go:build windows && arm64

package unicornruntime

import "testing"

func TestPrepareRuntimeLibraryRejectsMissingFile(t *testing.T) {
	if _, err := prepareRuntimeLibrary(t.TempDir() + "/missing"); err == nil {
		t.Error("missing library accepted")
	}
}

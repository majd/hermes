//go:build windows && amd64

package unicornruntime

import "testing"

func TestPrepareArchitectureLibraryRequiresImport(t *testing.T) {
	image := make([]byte, peImportDescriptorSize)
	if err := prepareArchitectureLibrary(image, 0); err == nil {
		t.Error("missing import accepted")
	}
}

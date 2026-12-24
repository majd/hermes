//go:build windows && arm64

package unicornruntime

import (
	"testing"
	"unsafe"
)

func TestPrepareArchitectureLibraryRequiresImport(t *testing.T) {
	image := make([]byte, peImportDescriptorSize)
	base := uintptr(unsafe.Pointer(&image[0]))
	if err := prepareArchitectureLibrary(base, uintptr(len(image)), base); err == nil {
		t.Error("missing import accepted")
	}
}

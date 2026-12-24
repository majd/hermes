//go:build windows

package unicornruntime

import (
	"testing"
	"unsafe"
)

func TestPEImportsRejectsInvalidHeader(t *testing.T) {
	image := make([]byte, 128)
	if _, _, err := peImports(uintptr(unsafe.Pointer(&image[0]))); err == nil {
		t.Error("invalid PE accepted")
	}
}

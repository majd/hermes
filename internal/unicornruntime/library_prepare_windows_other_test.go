//go:build windows && !amd64 && !arm64

package unicornruntime

import "testing"

func TestPrepareArchitectureLibraryUnsupported(t *testing.T) {
	if err := prepareArchitectureLibrary(0, 0, 0); err == nil {
		t.Error("unsupported architecture accepted")
	}
}

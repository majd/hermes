//go:build !ios && (!windows || !arm64)

package unicornruntime

import "testing"

func TestPrepareRuntimeLibraryDefault(t *testing.T) {
	if got, err := prepareRuntimeLibrary("x"); err != nil || got != "x" {
		t.Fatalf("%q %v", got, err)
	}
}

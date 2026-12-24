//go:build windows

package unicornruntime

import "testing"

func TestUnloadLibrariesEmpty(t *testing.T) {
	if err := unloadLibraries(nil); err != nil {
		t.Fatal(err)
	}
}

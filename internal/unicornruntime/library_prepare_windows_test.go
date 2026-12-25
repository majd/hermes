//go:build windows

package unicornruntime

import "testing"

func TestPEImportsRejectsInvalidHeader(t *testing.T) {
	for _, image := range [][]byte{nil, []byte("MZ"), make([]byte, 128)} {
		if _, err := peImports(image); err == nil {
			t.Errorf("accepted invalid PE of length %d", len(image))
		}
	}
}

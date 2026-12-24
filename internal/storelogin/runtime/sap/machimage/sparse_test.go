package machimage

import "testing"

func TestSparseLoadRequiresRelocation(t *testing.T) {
	if err := (&Image{name: "test"}).LoadSparse(nil); err == nil {
		t.Error("unrelocated image loaded")
	}
}

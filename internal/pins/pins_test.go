package pins

import "testing"

func TestPinnedSlicesAreDefensiveCopies(t *testing.T) {
	first, second := CoreFPExports(), CoreFPExports()
	first[0] = "changed"
	if second[0] == "changed" {
		t.Error("CoreFPExports returned shared mutable state")
	}
}

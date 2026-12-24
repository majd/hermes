package fairplayiokit

import "testing"

func TestAddPCRelative(t *testing.T) {
	if got, ok := addPCRelative(7, -2); !ok || got != 5 {
		t.Fatalf("%d %v", got, ok)
	}
}

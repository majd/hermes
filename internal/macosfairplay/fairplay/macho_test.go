package fairplay

import "testing"

func TestMachoName(t *testing.T) {
	if got := machoName([]byte{'a', 'r', 'm', 0, 'x'}); got != "arm" {
		t.Fatal(got)
	}
}

package recovery

import "testing"

func TestOuterDigestRouteByte(t *testing.T) {
	if got := outerDigestRouteByte(0xff, []outerDigestRoute{{0, 0xff}}); got != 0xff {
		t.Fatalf("route = %#x", got)
	}
}

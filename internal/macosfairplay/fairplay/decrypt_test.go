package fairplay

import "testing"

func TestAdjacentSINF(t *testing.T) {
	if got := adjacentSINF("Payload/A.app/A"); got != "Payload/A.app/SC_Info/A.sinf" {
		t.Fatal(got)
	}
}

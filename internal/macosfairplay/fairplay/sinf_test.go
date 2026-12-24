package fairplay

import "testing"

func TestSINFSelectorIdentifier(t *testing.T) {
	if got := (SINFSelector{User: 1, Key: 2}).Identifier(); got != "00000001:00000002" {
		t.Fatal(got)
	}
}

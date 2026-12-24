package emulator

import "testing"

func TestHTTPHelpers(t *testing.T) {
	if encodeComponentQuery("a b") != "a%20b" || !isHTTPRedirect(302) || isHTTPRedirect(200) {
		t.Error("HTTP helper mismatch")
	}
}

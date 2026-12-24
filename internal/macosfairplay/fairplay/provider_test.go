package fairplay

import "testing"

func TestDigest(t *testing.T) {
	if got := digest(nil); got != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatal(got)
	}
}

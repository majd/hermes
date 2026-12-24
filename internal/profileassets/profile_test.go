package profileassets

import "testing"

func TestDigestComparison(t *testing.T) {
	digest := mustDigest("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
	if !equalDigest(digest[:], digest) || equalDigest(digest[:1], digest) {
		t.Error("digest comparison accepted the wrong length or value")
	}
}

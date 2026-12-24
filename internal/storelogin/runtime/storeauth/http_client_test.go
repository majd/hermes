package storeauth

import (
	"errors"
	"testing"
)

func TestUnknownAuthorityClassification(t *testing.T) {
	if isUnknownAuthority(errors.New("other")) {
		t.Error("unrelated error classified as authority failure")
	}
}

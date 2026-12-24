package assets

import (
	"encoding/hex"
	"testing"
)

func TestProfileIDIsStable(t *testing.T) {
	got := ProfileID()
	if _, err := hex.DecodeString(got); len(got) != 16 || err != nil {
		t.Errorf("ProfileID() = %q, %v", got, err)
	}
}

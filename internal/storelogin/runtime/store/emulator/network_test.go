package emulator

import "testing"

func TestImportCollectionRejectsUnsupportedType(t *testing.T) {
	if _, ok := (&Runtime{}).importCollection(struct{}{}); ok {
		t.Error("unsupported collection accepted")
	}
}

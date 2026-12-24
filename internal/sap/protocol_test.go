package sap

import "testing"

func TestPlistBytesRejectsInvalidDocument(t *testing.T) {
	if _, err := plistBytes(nil, "key"); err == nil {
		t.Error("invalid plist accepted")
	}
}

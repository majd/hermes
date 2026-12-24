package storeaccount

import (
	"bytes"
	"testing"
)

func TestNormalizePlistExtractsDictionary(t *testing.T) {
	input := []byte("<plist><dict><key>status</key><string>ok</string></dict></plist>")
	if result := normalizePlist(input); !bytes.HasPrefix(result, []byte("<dict>")) {
		t.Fatalf("normalizePlist() = %q", result)
	}
}

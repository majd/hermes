//go:build darwin

package macosruntime

import (
	"archive/zip"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"howett.net/plist"
)

func TestReadIPAEnrollment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Example.ipa")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	info, err := plist.Marshal(appInfo{Executable: "Example"}, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	sinf := testAtom("sinf", testAtom("schi",
		append(append(testWordAtom("user", 0x12345678), testWordAtom("key ", 5)...), testAtom("priv", make([]byte, 48))...),
	))
	entries := map[string][]byte{
		"Payload/Example.app/Info.plist":              info,
		"Payload/Example.app/SC_Info/Example.sinf":    sinf,
		"Payload/Example.app/SC_Info/Example.v5.supf": {5, 0, 0, 0},
	}
	for name, data := range entries {
		entry, createErr := writer.Create(name)
		if createErr != nil {
			t.Fatal(createErr)
		}
		if _, writeErr := entry.Write(data); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	enrollment, err := readIPAEnrollment(path)
	if err != nil {
		t.Fatal(err)
	}
	defer enrollment.clear()
	if len(enrollment.licenses) != 1 {
		t.Fatalf("licenses = %d", len(enrollment.licenses))
	}
	license := enrollment.licenses[0]
	selector := license.selector
	if selector.User != 0x12345678 || selector.Key != 5 {
		t.Fatalf("selector = %s", selector.Identifier())
	}
	if license.sinfName != "Example.sinf" || license.keyName != "Example.v5.supf" {
		t.Fatalf("license names = %q/%q", license.sinfName, license.keyName)
	}
}

func testWordAtom(name string, value uint32) []byte {
	var data [4]byte
	binary.BigEndian.PutUint32(data[:], value)
	return testAtom(name, data[:])
}

func testAtom(name string, payload []byte) []byte {
	result := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(result[:4], uint32(len(result)))
	copy(result[4:8], name)
	copy(result[8:], payload)
	return result
}

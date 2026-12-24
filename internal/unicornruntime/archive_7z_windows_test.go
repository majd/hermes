//go:build windows

package unicornruntime

import "testing"

func TestOpenSevenZipEntryRejectsMissingArchive(t *testing.T) {
	if _, err := openSevenZipEntry(t.TempDir()+"/missing", "member"); err == nil {
		t.Error("missing archive accepted")
	}
}

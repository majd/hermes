//go:build darwin || linux

package unicornruntime

import "testing"

func TestOpenArchiveEntryRejectsMissingFile(t *testing.T) {
	if _, err := openArchiveEntry(t.TempDir()+"/missing", "member", archiveZIP); err == nil {
		t.Error("missing archive accepted")
	}
}

package unicornruntime

import "testing"

func TestOpenTarZstdEntryRejectsMissingArchive(t *testing.T) {
	if _, err := openTarZstdEntry(t.TempDir()+"/missing", "member"); err == nil {
		t.Error("missing archive accepted")
	}
}

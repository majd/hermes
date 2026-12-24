package unicornruntime

import "testing"

func TestOpenZIPEntryRejectsMissingArchive(t *testing.T) {
	if _, err := openZIPEntry(t.TempDir()+"/missing", "member"); err == nil {
		t.Error("missing archive accepted")
	}
}

package assets

import "testing"

func TestParseAEAMetadataRejectsTruncatedRecord(t *testing.T) {
	if _, err := parseAEAMetadata([]byte{1}); err == nil {
		t.Error("truncated metadata accepted")
	}
}

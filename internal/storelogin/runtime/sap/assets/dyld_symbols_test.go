package assets

import "testing"

func TestDyldLoadCommandRejectsTruncatedData(t *testing.T) {
	if _, _, err := dyldLoadCommand(nil, 0); err == nil {
		t.Error("truncated command accepted")
	}
}

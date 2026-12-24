package recovery

import "testing"

func TestAccountClassDigestRejectsHardware(t *testing.T) {
	if _, err := accountClassDigest(nil, 1, 2); err == nil {
		t.Error("missing hardware accepted")
	}
}

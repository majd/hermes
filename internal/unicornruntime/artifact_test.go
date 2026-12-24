package unicornruntime

import "testing"

func TestArtifactForRejectsPlatform(t *testing.T) {
	if _, err := artifactFor("invalid", "invalid"); err == nil {
		t.Error("unsupported platform accepted")
	}
}

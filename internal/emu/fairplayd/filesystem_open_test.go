package fairplayd

import (
	"path/filepath"
	"testing"
)

func TestOverlayPathAndContextIdentity(t *testing.T) {
	daemon := &Daemon{overlayPath: "/overlay"}
	if got, want := daemon.overlayFilePath("/a/../b"), filepath.Join("/overlay", "b"); got != want {
		t.Errorf("overlay path = %q, want %q", got, want)
	}
	if contextInfo(42) != 42 || contextInfo(0) != 0 {
		t.Error("contextInfo changed the object identity")
	}
}

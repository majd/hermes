//go:build !windows

package runtimefairplay

import "testing"

func TestStateFileMode(t *testing.T) {
	file, err := createStateFile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("want mode 0600, got %v (%v)", info, err)
	}
}

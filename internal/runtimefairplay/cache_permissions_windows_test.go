package runtimefairplay

import "testing"

func TestStateFileAccess(t *testing.T) {
	file, err := createStateFile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := checkStateAccess(file); err != nil {
		t.Fatal(err)
	}
}

package runtimefairplay

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCachedStateRoundTrip(t *testing.T) {
	root := t.TempDir()
	machine := []byte{1, 2, 3, 4, 5, 6}
	sidb := []byte("account-state")
	dsid := uint64(0x1_2345_6789)
	path, err := saveCachedState(root, dsid, machine, sidb)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "4886718345", stateCacheDirectory, "010203040506.sidb"); path != want {
		t.Fatalf("state path = %q, want %q", path, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if permission := info.Mode().Perm(); permission != 0o600 {
		t.Fatalf("state permission = %#o, want 0600", permission)
	}
	state, err := loadCachedState(root, uint32(dsid), machine)
	if err != nil {
		t.Fatal(err)
	}
	defer state.Clear()
	if state.DSID != dsid || string(state.SIDB) != string(sidb) {
		t.Fatalf("unexpected cached state: %+v", state)
	}
	machine[0]++
	if _, err := loadCachedState(root, uint32(state.DSID), machine); !errors.Is(err, ErrCachedStateNotFound) {
		t.Fatalf("wrong-machine load error = %v, want ErrCachedStateNotFound", err)
	}
}

func TestCachedStateMultipleAccounts(t *testing.T) {
	root := t.TempDir()
	machine := []byte{1, 2, 3, 4, 5, 6}
	for _, dsid := range []uint64{123, 456} {
		if _, err := saveCachedState(root, dsid, machine, []byte{byte(dsid)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, dsid := range []uint64{123, 456} {
		state, err := loadCachedState(root, uint32(dsid), machine)
		if err != nil {
			t.Fatal(err)
		}
		if state.DSID != dsid || len(state.SIDB) != 1 || state.SIDB[0] != byte(dsid) {
			t.Fatalf("unexpected state for DSID %d: %+v", dsid, state)
		}
		state.Clear()
	}
}

func TestCachedStateRejectsInsecureFile(t *testing.T) {
	root := t.TempDir()
	machine := []byte{1, 2, 3, 4, 5, 6}
	path := cachedStatePath(root, 123, machine)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("state"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCachedState(root, 123, machine); err == nil {
		t.Fatal("expected insecure cached state to fail")
	}
}

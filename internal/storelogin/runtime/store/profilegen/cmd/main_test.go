package main

import (
	"os"
	"testing"
)

func TestReplaceFile(t *testing.T) {
	path := t.TempDir() + "/out"
	if err := replaceFile(path, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "x" {
		t.Fatalf("%q %v", data, err)
	}
}

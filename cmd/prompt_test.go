package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadVisiblePrompt(t *testing.T) {
	var output bytes.Buffer
	value, err := readVisiblePrompt(strings.NewReader("account@example.com\n"), &output, "Email: ")
	if err != nil || value != "account@example.com" || output.String() != "Email: " {
		t.Fatalf("readVisiblePrompt() = %q, %v; output = %q", value, err, output.String())
	}
	if _, err := readVisiblePrompt(strings.NewReader("\n"), &output, "Email: "); err == nil {
		t.Fatal("empty prompt unexpectedly succeeded")
	}
}

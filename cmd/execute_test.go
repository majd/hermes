package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/majd/hermes/internal/macosfairplay/fairplay"
)

func TestExecuteShowsHelp(t *testing.T) {
	var output, progress bytes.Buffer
	if code := execute(context.Background(), nil, &output, &progress); code != 0 {
		t.Fatalf("execute() = %d, error output = %q", code, progress.String())
	}
	if !strings.Contains(output.String(), "Usage: hermes") {
		t.Fatalf("help output = %q", output.String())
	}
}

func TestWriteResult(t *testing.T) {
	result := &fairplay.DecryptResult{
		OutputPath: "/tmp/decrypted.ipa", EncryptedImages: 3,
		DecryptedPages: 1584, PlaintextVerified: true,
	}
	var output bytes.Buffer
	writeResult(&output, result)
	want := "decrypted app successfully\n"
	if output.String() != want {
		t.Fatalf("decrypt output %q, want %q", output.String(), want)
	}
}

func TestExecuteReportsDecryptError(t *testing.T) {
	var output, progress bytes.Buffer
	code := execute(context.Background(), []string{"--interface", "missing", "app.ipa"}, &output, &progress)
	if code != 1 || !strings.Contains(progress.String(), "error:") {
		t.Fatalf("execute() = %d, error output = %q", code, progress.String())
	}
}

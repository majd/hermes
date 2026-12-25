package cmd

import (
	"path/filepath"
	"testing"
)

func TestDecryptOutputPath(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{input: "application.ipa", want: "application-decrypted.ipa"},
		{input: "/tmp/application.release.ipa", want: "/tmp/application.release-decrypted.ipa"},
		{input: "/tmp/application", want: "/tmp/application-decrypted"},
	} {
		actual, err := decryptOutputPath(test.input, "")
		if want := filepath.FromSlash(test.want); err != nil || actual != want {
			t.Fatalf("decryptOutputPath(%q) = %q, %v; want %q", test.input, actual, err, want)
		}
	}
	if got, err := decryptOutputPath("app.ipa", "custom.ipa"); err != nil || got != "custom.ipa" {
		t.Fatalf("requested output = %q, %v", got, err)
	}
	if _, err := decryptOutputPath(".ipa", ""); err == nil {
		t.Fatal("expected an extension-only input name to fail")
	}
}

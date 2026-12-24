package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseOptions(t *testing.T) {
	for _, args := range [][]string{
		{"--interface", "en1", "--output", "out.ipa", "in.ipa"},
		{"-i", "en1", "-o", "out.ipa", "in.ipa"},
	} {
		options, input, err := parseOptions(args, &bytes.Buffer{})
		if err != nil || input != "in.ipa" || options.hardwareInterface != "en1" || options.outputPath != "out.ipa" {
			t.Fatalf("parseOptions() = %+v, %q, %v", options, input, err)
		}
	}
	var usage bytes.Buffer
	if _, _, err := parseOptions([]string{"one.ipa", "two.ipa"}, &usage); err == nil {
		t.Error("multiple IPA paths were accepted")
	}
	if _, input, err := parseOptions(nil, &usage); err != nil || input != "" || !strings.Contains(usage.String(), "Usage: hermes") {
		t.Fatalf("empty arguments = %q, %v; usage = %q", input, err, usage.String())
	}
}

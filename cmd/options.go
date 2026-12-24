package cmd

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

type options struct {
	hardwareInterface string
	outputPath        string
}

func parseOptions(args []string, usage io.Writer) (options, string, error) {
	options := options{}
	set := flag.NewFlagSet("hermes", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.Usage = func() {
		_, _ = fmt.Fprintln(usage, "Usage: hermes [flags] [ipa path]")
		_, _ = fmt.Fprintln(usage, "Decrypt a licensed IPA with your Apple account.")
		set.SetOutput(usage)
		set.PrintDefaults()
		set.SetOutput(io.Discard)
	}
	set.StringVar(&options.outputPath, "output", "", "optional output IPA path; defaults beside the input with a -decrypted suffix")
	set.StringVar(&options.outputPath, "o", "", "shorthand for --output")
	set.StringVar(&options.hardwareInterface, "interface", "en0", "built-in Mac network interface")
	set.StringVar(&options.hardwareInterface, "i", "en0", "shorthand for --interface")
	if err := set.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options, "", nil
		}
		return options, "", err
	}
	if set.NArg() == 0 {
		set.Usage()
		return options, "", nil
	}
	if set.NArg() != 1 {
		return options, "", errors.New("expected exactly one IPA path")
	}
	return options, set.Arg(0), nil
}

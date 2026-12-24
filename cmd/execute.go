package cmd

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/majd/hermes/internal/macosfairplay/fairplay"
)

func run(ctx context.Context, args []string, output, progress io.Writer) error {
	options, inputPath, err := parseOptions(args, output)
	if err != nil || inputPath == "" {
		return err
	}
	result, err := decryptPackage(ctx, progress, inputPath, options)
	if err != nil {
		return err
	}
	writeResult(output, result)
	return nil
}

func execute(ctx context.Context, args []string, output, progress io.Writer) int {
	if err := run(ctx, args, output, progress); err != nil {
		_, _ = fmt.Fprintln(progress, "error:", err)
		return 1
	}
	return 0
}

func writeResult(output io.Writer, result *fairplay.DecryptResult) {
	_, _ = fmt.Fprintln(output, "decrypted app successfully")
}

// Execute runs the Hermes command-line interface.
func Execute() int {
	return execute(context.Background(), os.Args[1:], os.Stdout, os.Stderr)
}

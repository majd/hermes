package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/klauspost/compress/zstd"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
	"github.com/majd/hermes/internal/storelogin/runtime/store/profilegen"
)

func main() {
	output := flag.String("output", "", "generated profile directory")
	flag.Parse()
	if *output == "" {
		fatal(errors.New("profile output directory is required"))
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := generate(ctx, *output); err != nil {
		fatal(err)
	}
}

func generate(ctx context.Context, output string) error {
	bundle, err := assets.ResolveFresh(ctx)
	if err != nil {
		return fmt.Errorf("retrieve Store runtime assets: %w", err)
	}
	cache, err := assets.OpenRemoteStoreCache(ctx)
	if err != nil {
		return fmt.Errorf("open Store profile source: %w", err)
	}
	defer cache.Close()
	result, err := profilegen.Generate(ctx, cache, bundle)
	if err != nil {
		return err
	}
	metadata, err := json.Marshal(result.Profile)
	if err != nil {
		return fmt.Errorf("encode Store profile: %w", err)
	}
	workspace, err := os.MkdirTemp("", "hermes-store-profile-*")
	if err != nil {
		return fmt.Errorf("create Store profile workspace: %w", err)
	}
	defer os.RemoveAll(workspace)
	pluginPath := filepath.Join(workspace, "authentication-plugin")
	if err := cache.ExtractAuthenticationPlugin(pluginPath); err != nil {
		return err
	}
	plugin, err := os.ReadFile(pluginPath)
	if err != nil {
		return fmt.Errorf("read Store authentication plugin: %w", err)
	}
	if len(plugin) == 0 || len(plugin) > 64<<20 {
		return errors.New("store authentication plugin has an invalid size")
	}
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.SpeedBestCompression))
	if err != nil {
		return fmt.Errorf("create Store profile compressor: %w", err)
	}
	defer encoder.Close()
	if err := os.MkdirAll(output, 0o700); err != nil {
		return fmt.Errorf("create Store profile output: %w", err)
	}
	return writeGeneratedProfile(output, encoder, map[string][]byte{
		"generatedMetadata.zst": metadata,
		"generatedPages.zst":    result.Pages,
		"generatedPlugin.zst":   plugin,
	})
}

func writeGeneratedProfile(output string, encoder *zstd.Encoder, files map[string][]byte) error {
	for name, data := range files {
		if err := replaceFile(filepath.Join(output, name), encoder.EncodeAll(data, nil)); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	return nil
}

func replaceFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".generated-*")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

func fatal(err error) {
	_, _ = fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

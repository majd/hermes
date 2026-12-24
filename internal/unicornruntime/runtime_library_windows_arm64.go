package unicornruntime

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const windowsARM64TCGPatternCount = 16

var (
	tcgMaskFirstPattern  = []byte{0xe8, 0x21, 0xcc, 0x1a, 0xe8, 0x03, 0x28, 0x2a}
	tcgMaskSecondPattern = []byte{0xef, 0x21, 0xc8, 0x1a, 0xef, 0x03, 0x2f, 0x2a}
)

func patchWindowsARM64TCGMasks(image []byte) error {
	firstOffsets := patternOffsets(image, tcgMaskFirstPattern)
	secondOffsets := patternOffsets(image, tcgMaskSecondPattern)
	if len(firstOffsets) != windowsARM64TCGPatternCount || len(secondOffsets) != len(firstOffsets) {
		return fmt.Errorf("unexpected AArch64 TCG mask layout (%d/%d matches)", len(firstOffsets), len(secondOffsets))
	}
	for index, first := range firstOffsets {
		second := secondOffsets[index]
		if second != first+24 {
			return errors.New("unexpected AArch64 TCG mask instruction spacing")
		}
		image[first+3] |= 0x80
		image[first+7] |= 0x80
		image[second+3] |= 0x80
		image[second+7] |= 0x80
	}
	return nil
}

func prepareRuntimeLibrary(path string) (string, error) {
	image, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read Unicorn library: %w", err)
	}
	if err := patchWindowsARM64TCGMasks(image); err != nil {
		return "", fmt.Errorf("prepare Windows ARM64 Unicorn library: %w", err)
	}
	sum := sha256.Sum256(image)
	checksum := hex.EncodeToString(sum[:])
	destination := filepath.Join(filepath.Dir(path), "libunicorn-windows-arm64.dll")
	valid, err := fileMatchesSHA256(destination, checksum)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("verify prepared Unicorn library: %w", err)
	}
	if valid {
		return destination, nil
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".libunicorn-prepared-*")
	if err != nil {
		return "", fmt.Errorf("create prepared Unicorn library: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(image); err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("write prepared Unicorn library: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("sync prepared Unicorn library: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return "", fmt.Errorf("close prepared Unicorn library: %w", err)
	}
	if err := installLibrary(temporaryPath, destination, checksum); err != nil {
		return "", fmt.Errorf("install prepared Unicorn library: %w", err)
	}
	return destination, nil
}

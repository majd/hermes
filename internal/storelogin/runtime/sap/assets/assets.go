package assets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/machimage"
)

type Bundle struct {
	AppleMediaServices []byte
	Commerce           []byte
	ADID               []byte
	CoreFP             []byte
	CoreFPICXS         []byte
	FairPlayD          []byte
	FairPlayKext       []byte
}

type fileSpec struct {
	name   string
	size   int
	digest [32]byte
}

var macOSArtifactPins = pins.MacOSArtifacts()

var requiredFiles = func() []fileSpec {
	files := make([]fileSpec, len(macOSArtifactPins))
	for index, artifact := range macOSArtifactPins {
		files[index] = fileSpec{name: artifact.Name, size: int(artifact.Size), digest: mustDigest(artifact.SHA256)}
	}
	return files
}()

type bundleLoader struct {
	gate      chan struct{}
	installed *Bundle
	resolve   func(context.Context) (Bundle, error)
}

var defaultLoader = bundleLoader{gate: make(chan struct{}, 1), resolve: loadBundle}

// Load resolves and verifies the pinned macOS framework profile once per process.
// The returned slices are shared and must not be modified by callers.
func Load(ctx context.Context) (Bundle, error) {
	return defaultLoader.load(ctx)
}

// ResolveFresh retrieves and verifies the configured restore artifacts without
// consulting or updating the runtime cache. It is intended for go generate.
func ResolveFresh(ctx context.Context) (Bundle, error) { return resolveRemoteImage(ctx) }

func (l *bundleLoader) load(ctx context.Context) (Bundle, error) {
	if ctx == nil {
		return Bundle{}, errors.New("apple asset context is nil")
	}
	if err := ctx.Err(); err != nil {
		return Bundle{}, fmt.Errorf("load Apple assets: %w", err)
	}
	select {
	case l.gate <- struct{}{}:
	case <-ctx.Done():
		return Bundle{}, fmt.Errorf("load Apple assets: %w", ctx.Err())
	}
	defer func() { <-l.gate }()
	if err := ctx.Err(); err != nil {
		return Bundle{}, fmt.Errorf("load Apple assets: %w", err)
	}
	if l.installed != nil {
		return *l.installed, nil
	}
	bundle, err := l.resolve(ctx)
	if err != nil {
		return Bundle{}, err
	}
	if err := ctx.Err(); err != nil {
		return Bundle{}, fmt.Errorf("load Apple assets: %w", err)
	}
	l.installed = &bundle
	return bundle, nil
}

func loadBundle(ctx context.Context) (Bundle, error) {
	directory, err := cacheDirectory()
	if err != nil {
		return Bundle{}, err
	}
	if bundle, found := loadCachedBundle(directory); found {
		return bundle, nil
	}
	bundle, err := resolveRemoteImage(ctx)
	if err != nil {
		return Bundle{}, err
	}
	if err := writeCache(directory, bundle); err != nil {
		return Bundle{}, fmt.Errorf("cache Apple SAP assets: %w", err)
	}
	return bundle, nil
}

// Keep only the architecture used by the emulator after verifying and caching
// the original files. Cloning releases the unused slices of universal binaries.
func compactBundle(bundle Bundle) (Bundle, error) {
	for _, image := range []struct {
		name string
		data *[]byte
	}{
		{"AppleMediaServices", &bundle.AppleMediaServices},
		{"commerce", &bundle.Commerce},
		{"adid", &bundle.ADID},
		{"CoreFP", &bundle.CoreFP},
		{"fairplayd", &bundle.FairPlayD},
		{"FairPlayIOKit", &bundle.FairPlayKext},
	} {
		data, err := compactImage(image.name, *image.data)
		if err != nil {
			return Bundle{}, err
		}
		*image.data = data
	}
	return bundle, nil
}

func compactImage(name string, input []byte) ([]byte, error) {
	data, err := machimage.ARM64Slice(input)
	if err != nil {
		return nil, fmt.Errorf("select %s architecture: %w", name, err)
	}
	if len(data) != len(input) {
		return bytes.Clone(data), nil
	}
	return data, nil
}

func cacheDirectory() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find user cache directory: %w", err)
	}
	return filepath.Join(root, "hermes", "sap", "restore-"+ProfileID()), nil
}

// ProfileID identifies the configured restore image without exposing its URL.
func ProfileID() string {
	digest := sha256.Sum256([]byte(pins.MacOSRestoreURL))
	return hex.EncodeToString(digest[:8])
}

func loadCachedBundle(directory string) (Bundle, bool) {
	bundle, err := readCache(directory)
	return bundle, err == nil
}

func readCache(directory string) (Bundle, error) {
	return readCacheSpecs(directory, requiredFiles)
}

func readCacheSpecs(directory string, specs []fileSpec) (Bundle, error) {
	files := make(map[string][]byte, len(specs))
	for _, spec := range specs {
		data, err := readCacheData(filepath.Join(directory, spec.name), spec.size, &spec)
		if err != nil {
			return Bundle{}, fmt.Errorf("read cached Apple SAP asset %s: %w", spec.name, err)
		}
		files[spec.name] = data
	}
	return bundleFrom(files), nil
}

func readCacheData(path string, expectedSize int, spec *fileSpec) ([]byte, error) {
	if expectedSize < 0 {
		return nil, errors.New("invalid expected size")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open cached asset: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspect cached asset: %w", err)
	}
	if info.Size() != int64(expectedSize) {
		return nil, fmt.Errorf("has size %d, expected %d", info.Size(), expectedSize)
	}
	var reader io.Reader = file
	var digest hash.Hash
	if spec != nil {
		digest = sha256.New()
		reader = io.TeeReader(file, digest)
	}
	var data []byte
	if spec != nil && spec.name != "CoreFP.icxs" {
		data, err = machimage.ReadARM64(reader, expectedSize)
	} else {
		data = make([]byte, expectedSize)
		_, err = io.ReadFull(reader, data)
	}
	if err != nil {
		return nil, fmt.Errorf("read cached asset: %w", err)
	}
	var extra [1]byte
	if count, err := io.ReadFull(file, extra[:]); err == nil || count != 0 {
		return nil, fmt.Errorf("grew beyond expected size %d while being read", expectedSize)
	} else if !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("verify cached asset length: %w", err)
	}
	if spec != nil && !bytes.Equal(digest.Sum(nil), spec.digest[:]) {
		return nil, fmt.Errorf("apple SAP asset %s failed integrity verification", spec.name)
	}
	return data, nil
}

func writeCache(directory string, bundle Bundle) error {
	if err := validate(bundle); err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create SAP asset cache: %w", err)
	}
	files := bundleFiles(bundle)
	for _, spec := range requiredFiles {
		if err := replaceFile(filepath.Join(directory, spec.name), files[spec.name]); err != nil {
			return fmt.Errorf("write cached SAP asset %s: %w", spec.name, err)
		}
	}
	return nil
}

func replaceFile(path string, data []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".download-*")
	if err != nil {
		return fmt.Errorf("create temporary cache file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("set cache file permissions: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write temporary cache file: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary cache file: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err == nil {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove existing cache file: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("install cache file: %w", err)
	}
	return nil
}

func validate(bundle Bundle) error {
	files := bundleFiles(bundle)
	for _, spec := range requiredFiles {
		if err := validateFile(spec, files[spec.name]); err != nil {
			return err
		}
	}
	return nil
}

func validateFile(spec fileSpec, data []byte) error {
	if len(data) != spec.size {
		return fmt.Errorf("apple SAP asset %s has size %d, expected %d", spec.name, len(data), spec.size)
	}
	if sha256.Sum256(data) != spec.digest {
		return fmt.Errorf("apple SAP asset %s failed integrity verification", spec.name)
	}
	return nil
}

func bundleFrom(files map[string][]byte) Bundle {
	return Bundle{
		AppleMediaServices: files["AppleMediaServices"],
		Commerce:           files["commerce"],
		ADID:               files["adid"],
		CoreFP:             files["CoreFP"],
		CoreFPICXS:         files["CoreFP.icxs"],
		FairPlayD:          files["fairplayd"],
		FairPlayKext:       files["FairPlayIOKit"],
	}
}

func bundleFiles(bundle Bundle) map[string][]byte {
	return map[string][]byte{
		"AppleMediaServices": bundle.AppleMediaServices,
		"commerce":           bundle.Commerce,
		"adid":               bundle.ADID,
		"CoreFP":             bundle.CoreFP,
		"CoreFP.icxs":        bundle.CoreFPICXS,
		"fairplayd":          bundle.FairPlayD,
		"FairPlayIOKit":      bundle.FairPlayKext,
	}
}

func mustDigest(value string) [32]byte {
	var digest [32]byte
	decoded, err := hex.DecodeString(value)
	if err != nil {
		panic(err)
	}
	if len(decoded) != len(digest) {
		panic("invalid SHA-256 length")
	}
	copy(digest[:], decoded)
	return digest
}

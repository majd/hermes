package profileassets

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/majd/hermes/internal/pins"
)

const (
	cacheEnvironment       = "HERMES_ASSET_CACHE"
	profileFileName        = "profile-build"
	profileVersionFileName = "profile-version"
)

// Paths contains the immutable bridge inputs required by runtime provisioning.
type Paths struct {
	Build           string
	Version         string
	Machine         string
	Model           string
	DeviceProductID []byte
	FairPlayIOKit   string
	Kernelcache     string
	DeviceTree      string
}

type assetSpec struct {
	name       string
	target     string
	size       int64
	digest     [sha256.Size]byte
	alternates []assetFingerprint
	matches    func(string) bool
	assignPath func(*Paths, string)
}

type assetFingerprint struct {
	size   int64
	digest [sha256.Size]byte
}

var mobileArtifactPins = pins.MobileArtifacts()

var supportedAssets = []assetSpec{
	{
		name:       "FairPlayIOKit",
		target:     "FairPlayIOKit",
		size:       mobileArtifactPins[0].Size,
		digest:     mustDigest(mobileArtifactPins[0].SHA256),
		matches:    func(name string) bool { return name == "FairPlayIOKit" },
		assignPath: func(paths *Paths, path string) { paths.FairPlayIOKit = path },
	},
	{
		name:       "kernelcache",
		target:     "kernelcache",
		size:       mobileArtifactPins[1].Size,
		digest:     mustDigest(mobileArtifactPins[1].SHA256),
		matches:    func(name string) bool { return strings.HasPrefix(name, "kernelcache") },
		assignPath: func(paths *Paths, path string) { paths.Kernelcache = path },
	},
	{
		name:       "DeviceTree",
		target:     "DeviceTree.im4p",
		size:       mobileArtifactPins[2].Size,
		digest:     mustDigest(mobileArtifactPins[2].SHA256),
		matches:    func(name string) bool { return name == "DeviceTree.im4p" },
		assignPath: func(paths *Paths, path string) { paths.DeviceTree = path },
	},
}

// Install finds the supported build assets below source and copies them into
// the private Hermes cache after exact size and SHA-256 verification.
func Install(source string) (Paths, error) {
	if source == "" {
		return Paths{}, errors.New("asset source directory is empty")
	}
	info, err := os.Stat(source)
	if err != nil {
		return Paths{}, fmt.Errorf("inspect asset source directory: %w", err)
	}
	if !info.IsDir() {
		return Paths{}, errors.New("asset source is not a directory")
	}
	found, err := findAssets(source, supportedAssets)
	if err != nil {
		return Paths{}, err
	}
	destination, err := CacheDirectory()
	if err != nil {
		return Paths{}, err
	}
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return Paths{}, fmt.Errorf("create FairPlay asset cache: %w", err)
	}
	for _, spec := range supportedAssets {
		from := pathForSpec(found, spec)
		to := filepath.Join(destination, spec.target)
		if err := copyPrivateFile(from, to); err != nil {
			return Paths{}, fmt.Errorf("cache %s: %w", spec.name, err)
		}
	}
	if err := copyPrivateFile(filepath.Join(source, profileFileName), filepath.Join(destination, profileFileName)); err != nil {
		return Paths{}, fmt.Errorf("cache build profile: %w", err)
	}
	if err := copyPrivateFile(filepath.Join(source, profileVersionFileName), filepath.Join(destination, profileVersionFileName)); err != nil {
		return Paths{}, fmt.Errorf("cache profile version: %w", err)
	}
	return Load()
}

// Load verifies the cached assets and derives their build and device identity.
func Load() (Paths, error) {
	directory, err := CacheDirectory()
	if err != nil {
		return Paths{}, err
	}
	return loadFromDirectory(directory, supportedAssets)
}

// CacheDirectory returns the private cache directory for one exact profile.
func CacheDirectory() (string, error) {
	root := strings.TrimSpace(os.Getenv(cacheEnvironment))
	if root == "" {
		var err error
		root, err = os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("find user cache directory: %w", err)
		}
		root = filepath.Join(root, "hermes", "fairplay")
	}
	digest := sha256.Sum256([]byte(pins.MobileRestoreURL))
	return filepath.Join(root, "mobile-"+hex.EncodeToString(digest[:8])), nil
}

func findAssets(directory string, specs []assetSpec) (Paths, error) {
	var paths Paths
	remaining := len(specs)
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || remaining == 0 {
			return nil
		}
		for _, spec := range specs {
			if pathForSpec(paths, spec) != "" || !spec.matches(entry.Name()) {
				continue
			}
			if verifyErr := verifyFile(path, spec); verifyErr != nil {
				continue
			}
			spec.assignPath(&paths, path)
			remaining--
			break
		}
		return nil
	})
	if err != nil {
		return Paths{}, fmt.Errorf("scan asset source directory: %w", err)
	}
	if remaining != 0 {
		var missing []string
		for _, spec := range specs {
			if pathForSpec(paths, spec) == "" {
				missing = append(missing, spec.name)
			}
		}
		return Paths{}, fmt.Errorf("asset source does not contain the verified profile: missing %s", strings.Join(missing, ", "))
	}
	return paths, nil
}

func loadFromDirectory(directory string, specs []assetSpec) (Paths, error) {
	var paths Paths
	for _, spec := range specs {
		path := filepath.Join(directory, spec.target)
		if err := verifyFile(path, spec); err != nil {
			return Paths{}, fmt.Errorf("verify cached %s: %w", spec.name, err)
		}
		spec.assignPath(&paths, path)
	}
	build, err := os.ReadFile(filepath.Join(directory, profileFileName))
	if err != nil {
		return Paths{}, fmt.Errorf("read cached build profile: %w", err)
	}
	paths.Build = strings.TrimSpace(string(build))
	version, err := os.ReadFile(filepath.Join(directory, profileVersionFileName))
	if err != nil {
		return Paths{}, fmt.Errorf("read cached profile version: %w", err)
	}
	paths.Version = strings.TrimSpace(string(version))
	deviceTree, err := os.ReadFile(paths.DeviceTree)
	if err != nil {
		return Paths{}, fmt.Errorf("read cached DeviceTree: %w", err)
	}
	paths.Machine, paths.Model, paths.DeviceProductID, err = parseDeviceTreeIdentity(deviceTree)
	if err != nil {
		return Paths{}, fmt.Errorf("decode cached DeviceTree: %w", err)
	}
	if paths.Build == "" || len(paths.Build) > 64 || strings.ContainsAny(paths.Build, "/\\\x00") || paths.Version == "" || len(paths.Version) > 64 || strings.ContainsAny(paths.Version, "/\\\x00") {
		return Paths{}, errors.New("cached build profile is invalid")
	}
	return paths, nil
}

func verifyFile(path string, spec assetSpec) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("is not a regular file")
	}
	fingerprint := assetFingerprint{size: spec.size, digest: spec.digest}
	matchedSize := info.Size() == fingerprint.size
	for _, alternate := range spec.alternates {
		if info.Size() == alternate.size {
			fingerprint = alternate
			matchedSize = true
			break
		}
	}
	if !matchedSize {
		return fmt.Errorf("has unexpected size %d", info.Size())
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if !equalDigest(hash.Sum(nil), fingerprint.digest) {
		return errors.New("failed SHA-256 verification")
	}
	return nil
}

func copyPrivateFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".asset-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := io.Copy(temporary, input); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, destination); err == nil {
		return nil
	}
	if err := os.Remove(destination); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(temporaryPath, destination)
}

func pathForSpec(paths Paths, spec assetSpec) string {
	switch spec.target {
	case "FairPlayIOKit":
		return paths.FairPlayIOKit
	case "kernelcache":
		return paths.Kernelcache
	case "DeviceTree.im4p":
		return paths.DeviceTree
	default:
		return ""
	}
}

func mustDigest(value string) [sha256.Size]byte {
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != sha256.Size {
		panic("invalid asset digest")
	}
	var digest [sha256.Size]byte
	copy(digest[:], decoded)
	return digest
}

func equalDigest(actual []byte, expected [sha256.Size]byte) bool {
	if len(actual) != len(expected) {
		return false
	}
	var difference byte
	for index := range expected {
		difference |= actual[index] ^ expected[index]
	}
	return difference == 0
}

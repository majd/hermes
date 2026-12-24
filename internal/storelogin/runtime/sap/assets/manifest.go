package assets

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/majd/hermes/internal/pins"
	"howett.net/plist"
)

const (
	maximumManifestSize  = int64(64 << 20)
	maximumOSArchiveSize = int64(32 << 30)
	maximumOSImageSize   = int64(32 << 30)
	maximumCryptexSize   = int64(8 << 30)
	maximumKernelArchive = int64(512 << 20)
	maximumKernelImage   = int64(512 << 20)
)

type restoreProfile struct {
	version, build, productType string
	osPath, systemPath          string
	kernelPaths                 []string
}

type restoreManifest struct {
	ProductVersion        string   `plist:"ProductVersion"`
	ProductBuildVersion   string   `plist:"ProductBuildVersion"`
	SupportedProductTypes []string `plist:"SupportedProductTypes"`
	BuildIdentities       []struct {
		Manifest map[string]struct {
			Info map[string]any `plist:"Info"`
		} `plist:"Manifest"`
	} `plist:"BuildIdentities"`
}

func readRestoreProfile(ctx context.Context, archive *zip.Reader) (restoreProfile, error) {
	entry := archiveEntry(archive, pins.ManifestBuildManifest)
	if entry == nil {
		return restoreProfile{}, errors.New("macOS restore image has no BuildManifest.plist")
	}
	data, err := readArchiveEntry(ctx, entry, maximumManifestSize)
	if err != nil {
		return restoreProfile{}, fmt.Errorf("read macOS build manifest: %w", err)
	}
	var manifest restoreManifest
	if _, err := plist.Unmarshal(data, &manifest); err != nil {
		return restoreProfile{}, fmt.Errorf("decode macOS build manifest: %w", err)
	}
	profile := profileFromManifest(manifest)
	if profile.version == "" || profile.build == "" || profile.productType == "" || profile.osPath == "" || profile.systemPath == "" || len(profile.kernelPaths) == 0 {
		return restoreProfile{}, errors.New("macOS build manifest is incomplete")
	}
	return profile, nil
}

func profileFromManifest(manifest restoreManifest) restoreProfile {
	profile := restoreProfile{version: manifest.ProductVersion, build: manifest.ProductBuildVersion}
	if len(manifest.SupportedProductTypes) != 0 {
		profile.productType = manifest.SupportedProductTypes[0]
	}
	seenKernels := make(map[string]bool)
	for _, identity := range manifest.BuildIdentities {
		osPath, osOK := manifestItemPath(identity.Manifest, pins.ManifestOS)
		systemPath, systemOK := manifestItemPath(identity.Manifest, pins.ManifestSystemOS)
		kernelPath, kernelOK := manifestItemPath(identity.Manifest, pins.ManifestKernelCache)
		if !osOK || !systemOK || !kernelOK {
			continue
		}
		if profile.osPath == "" {
			profile.osPath, profile.systemPath = osPath, systemPath
		} else if profile.osPath != osPath || profile.systemPath != systemPath {
			continue
		}
		if !seenKernels[kernelPath] {
			seenKernels[kernelPath] = true
			profile.kernelPaths = append(profile.kernelPaths, kernelPath)
		}
	}
	return profile
}

func manifestItemPath(manifest map[string]struct {
	Info map[string]any `plist:"Info"`
}, name string) (string, bool) {
	item, ok := manifest[name]
	if !ok {
		return "", false
	}
	path, ok := item.Info["Path"].(string)
	return path, ok && path != "" && !strings.HasPrefix(path, "/") && !strings.Contains(path, "..")
}

func restoreEntry(archive *zip.Reader, path string, maximum int64) (*zip.File, error) {
	entry := archiveEntry(archive, path)
	if entry == nil {
		return nil, fmt.Errorf("macOS restore image does not contain manifest member %s", path)
	}
	if entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > uint64(maximum) {
		return nil, fmt.Errorf("macOS restore member %s has invalid size %d", path, entry.UncompressedSize64)
	}
	return entry, nil
}

func archiveEntry(archive *zip.Reader, path string) *zip.File {
	for _, entry := range archive.File {
		if entry.Name == path {
			return entry
		}
	}
	return nil
}

func readArchiveEntry(ctx context.Context, entry *zip.File, maximum int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if entry.UncompressedSize64 > uint64(maximum) {
		return nil, errors.New("archive member exceeds size limit")
	}
	reader, err := entry.Open()
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(reader, maximum+1))
	closeErr := reader.Close()
	if readErr != nil || closeErr != nil {
		return nil, errors.Join(readErr, closeErr)
	}
	if int64(len(data)) > maximum || uint64(len(data)) != entry.UncompressedSize64 {
		return nil, errors.New("archive member has an invalid decoded size")
	}
	return data, nil
}

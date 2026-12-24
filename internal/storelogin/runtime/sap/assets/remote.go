package assets

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/majd/hermes/internal/httpfile"
	"github.com/majd/hermes/internal/pins"
)

var frameworkImagePaths = []string{
	pins.CoreADIImage,
	pins.CommerceImage,
	pins.CoreFPImage,
	pins.CoreFPICXSImage,
	pins.FairPlayDImage,
}

func resolveRemoteImage(ctx context.Context) (Bundle, error) {
	client := &http.Client{}
	remote, err := httpfile.Open(ctx, client, pins.MacOSRestoreURL, 256<<10)
	if err != nil {
		return Bundle{}, fmt.Errorf("open macOS restore image: %w", err)
	}
	archive, err := zip.NewReader(remote, remote.Size())
	if err != nil {
		return Bundle{}, fmt.Errorf("read macOS restore image: %w", err)
	}
	profile, err := readRestoreProfile(ctx, archive)
	if err != nil {
		return Bundle{}, err
	}
	fileSystemEntry, err := restoreEntry(archive, profile.osPath, maximumOSArchiveSize)
	if err != nil {
		return Bundle{}, err
	}
	systemOSEntry, err := restoreEntry(archive, profile.systemPath, maximumCryptexSize)
	if err != nil {
		return Bundle{}, err
	}
	workspace, err := os.MkdirTemp("", "hermes-macos-assets-*")
	if err != nil {
		return Bundle{}, fmt.Errorf("create macOS image workspace: %w", err)
	}
	defer os.RemoveAll(workspace)
	frameworkDirectory := filepath.Join(workspace, "frameworks")
	if err := extractFrameworkFiles(ctx, client, remote, fileSystemEntry, frameworkDirectory); err != nil {
		return Bundle{}, err
	}
	appleMediaServicesPath := filepath.Join(frameworkDirectory, "AppleMediaServices")
	if err := extractAppleMediaServices(ctx, client, remote, systemOSEntry, appleMediaServicesPath); err != nil {
		return Bundle{}, fmt.Errorf("extract AppleMediaServices from macOS %s (%s): %w", profile.version, profile.build, err)
	}
	if err := extractFairPlayKext(ctx, archive, profile.kernelPaths, filepath.Join(frameworkDirectory, "FairPlayIOKit")); err != nil {
		return Bundle{}, err
	}
	bundle, err := bundleFromDirectory(frameworkDirectory)
	if err != nil {
		return Bundle{}, err
	}
	return validatedCompactBundle(bundle)
}

func bundleFromDirectory(directory string) (Bundle, error) {
	files := make(map[string][]byte, len(requiredFiles))
	for _, spec := range requiredFiles {
		data, err := os.ReadFile(filepath.Join(directory, spec.name))
		if err != nil {
			return Bundle{}, fmt.Errorf("read extracted %s: %w", spec.name, err)
		}
		files[spec.name] = data
	}
	return bundleFrom(files), nil
}

func validatedCompactBundle(input Bundle) (Bundle, error) {
	bundle, err := compactBundle(input)
	if err != nil {
		return Bundle{}, err
	}
	if err := validate(bundle); err != nil {
		return Bundle{}, err
	}
	return bundle, nil
}

func extractAppleMediaServices(ctx context.Context, client *http.Client, remote *httpfile.File, entry *zip.File, destination string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("extract AppleMediaServices: %w", err)
	}
	offset, err := entry.DataOffset()
	if err != nil {
		return fmt.Errorf("locate encrypted SystemOS cryptex: %w", err)
	}
	encryptedImage := io.NewSectionReader(remote, offset, int64(entry.CompressedSize64))
	image, err := newAEAReader(ctx, client, encryptedImage, int64(entry.CompressedSize64))
	if err != nil {
		return fmt.Errorf("open encrypted SystemOS cryptex: %w", err)
	}
	if image.size <= 0 || image.size > maximumCryptexSize {
		return fmt.Errorf("SystemOS cryptex has invalid size %d", image.size)
	}
	extractor, closeExtractor, err := newAPFSExtractor(image, image.size)
	if err != nil {
		return err
	}
	defer func() { _ = closeExtractor() }()
	opener := func(suffix string) (*dyldCacheFile, error) {
		file, err := extractor.openFile(ctx, pins.ARM64SharedCachePath+suffix)
		if err != nil {
			return nil, fmt.Errorf("open arm64e shared-cache member %q: %w", suffix, err)
		}
		return &dyldCacheFile{reader: file, size: file.size, close: func() error { return nil }}, nil
	}
	if err := extractDyldImageFromFiles(opener, pins.AppleMediaServicesImage, destination); err != nil {
		return fmt.Errorf("export AppleMediaServices from arm64e shared cache: %w", err)
	}
	return nil
}

func extractFrameworkFiles(ctx context.Context, client *http.Client, remote *httpfile.File, entry *zip.File, destination string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("extract framework files: %w", err)
	}
	offset, err := entry.DataOffset()
	if err != nil {
		return fmt.Errorf("locate encrypted macOS filesystem: %w", err)
	}
	encryptedImage := io.NewSectionReader(remote, offset, int64(entry.CompressedSize64))
	image, err := newAEAReader(ctx, client, encryptedImage, int64(entry.CompressedSize64))
	if err != nil {
		return fmt.Errorf("open encrypted macOS filesystem: %w", err)
	}
	if image.size <= 0 || image.size > maximumOSImageSize {
		return fmt.Errorf("macOS filesystem has invalid size %d", image.size)
	}
	if err := extractAPFSFiles(ctx, image, image.size, frameworkImagePaths, destination); err != nil {
		return fmt.Errorf("extract frameworks from macOS restore image: %w", err)
	}
	return nil
}

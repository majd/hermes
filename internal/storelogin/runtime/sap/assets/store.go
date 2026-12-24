package assets

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/majd/hermes/internal/httpfile"
	"github.com/majd/hermes/internal/pins"
)

// StoreCache reads shared-cache data without loading host frameworks.
type StoreCache struct {
	cache                       *dyldCache
	ctx                         context.Context
	opener                      dyldCacheOpener
	cleanup                     func() error
	slides                      map[uint64]map[uint64]uint64
	images                      map[string]uint64
	readSystemFile              func(string) ([]byte, error)
	version, build, productType string
}

// OpenRemoteStoreCache obtains data directly from the configured restore image.
func OpenRemoteStoreCache(ctx context.Context) (*StoreCache, error) {
	if ctx == nil {
		return nil, errors.New("store asset context is nil")
	}
	client := &http.Client{}
	remote, err := httpfile.Open(ctx, client, pins.MacOSRestoreURL, 256<<10)
	if err != nil {
		return nil, fmt.Errorf("open Store restore image: %w", err)
	}
	archive, err := zip.NewReader(remote, remote.Size())
	if err != nil {
		return nil, fmt.Errorf("read Store restore archive: %w", err)
	}
	profile, err := readRestoreProfile(ctx, archive)
	if err != nil {
		return nil, err
	}
	extractor, closeExtractor, err := openStoreCryptex(ctx, client, remote, archive, profile.systemPath, maximumCryptexSize)
	if err != nil {
		return nil, err
	}
	opener := func(suffix string) (*dyldCacheFile, error) {
		file, err := extractor.openFile(ctx, pins.ARM64SharedCachePath+suffix)
		if err != nil {
			return nil, fmt.Errorf("open Store cache member: %w", err)
		}
		return &dyldCacheFile{reader: file, size: file.size, close: func() error { return nil }}, nil
	}
	system := &systemFileReader{ctx: ctx, client: client, remote: remote, archive: archive, path: profile.osPath}
	cleanup := func() error {
		err := closeExtractor()
		if system.close != nil {
			err = errors.Join(err, system.close())
		}
		return err
	}
	s, err := newStoreCache(ctx, opener, cleanup)
	if err == nil {
		s.version, s.build, s.productType = profile.version, profile.build, profile.productType
		s.readSystemFile = system.read
	}
	return s, err
}

func openStoreCryptex(ctx context.Context, client *http.Client, remote *httpfile.File, archive *zip.Reader, path string, maximum int64) (*apfsExtractor, func() error, error) {
	entry, err := restoreEntry(archive, path, maximum)
	if err != nil {
		return nil, nil, err
	}
	offset, err := entry.DataOffset()
	if err != nil {
		return nil, nil, fmt.Errorf("locate Store cryptex: %w", err)
	}
	image, err := newAEAReader(ctx, client, io.NewSectionReader(remote, offset, int64(entry.CompressedSize64)), int64(entry.CompressedSize64))
	if err != nil {
		return nil, nil, fmt.Errorf("open Store cryptex: %w", err)
	}
	if image.size <= 0 || image.size > maximum {
		return nil, nil, errors.New("store cryptex has an invalid size")
	}
	return newAPFSExtractor(image, image.size)
}

type systemFileReader struct {
	ctx       context.Context
	client    *http.Client
	remote    *httpfile.File
	archive   *zip.Reader
	path      string
	extractor *apfsExtractor
	close     func() error
}

func (r *systemFileReader) read(path string) ([]byte, error) {
	if r.extractor == nil {
		var err error
		r.extractor, r.close, err = openStoreCryptex(r.ctx, r.client, r.remote, r.archive, r.path, maximumOSArchiveSize)
		if err != nil {
			return nil, err
		}
	}
	file, err := r.extractor.openFile(r.ctx, path)
	if err != nil {
		return nil, err
	}
	if file.size > 4<<20 {
		return nil, errors.New("store system file exceeds size limit")
	}
	return io.ReadAll(io.NewSectionReader(file, 0, file.size))
}

// RestoreIdentity returns the version and build read from BuildManifest.plist.
func (s *StoreCache) RestoreIdentity() (string, string, string) {
	return s.version, s.build, s.productType
}

func newStoreCache(ctx context.Context, opener dyldCacheOpener, cleanup func() error) (*StoreCache, error) {
	if ctx == nil {
		_ = cleanup()
		return nil, errors.New("store asset context is nil")
	}
	if err := ctx.Err(); err != nil {
		_ = cleanup()
		return nil, fmt.Errorf("open Store cache: %w", err)
	}
	cache, err := openDyldCache(opener)
	if err != nil {
		_ = cleanup()
		return nil, fmt.Errorf("open Store shared cache: %w", err)
	}
	return &StoreCache{cache: cache, ctx: ctx, opener: opener, cleanup: cleanup, slides: make(map[uint64]map[uint64]uint64)}, nil
}

func (s *StoreCache) Close() error {
	return errors.Join(s.cache.Close(), s.cleanup())
}

// Page returns one unslid 4 KiB data page. Runtime-initialized metadata is applied
// separately by the versioned Store profile; these bytes always come from Apple.
func (s *StoreCache) Page(address uint64) ([]byte, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, fmt.Errorf("read Store page: %w", err)
	}
	if address&4095 != 0 {
		return nil, errors.New("unaligned Store page")
	}
	mapping, err := s.cache.mappingForAddress(address)
	if err != nil {
		return nil, err
	}
	data := make([]byte, 4096)
	reader := &dyldCacheReader{cache: s.cache}
	if _, err = reader.ReadAtAddr(data, address); err != nil {
		return nil, fmt.Errorf("read Store page: %w", err)
	}
	if mapping.slideInfoSize == 0 {
		return data, nil
	}
	pageSize, err := s.cache.slidePageSize(*mapping)
	if err != nil {
		return nil, err
	}
	index := (address - mapping.address) / pageSize
	base := mapping.address + index*pageSize
	rebases, ok := s.slides[base]
	if !ok {
		values, err := s.cache.rebases(*mapping, index, index+1)
		if err != nil {
			return nil, err
		}
		rebases = make(map[uint64]uint64, len(values))
		for _, value := range values {
			rebases[value.address] = value.target
		}
		s.slides[base] = rebases
	}
	for location, target := range rebases {
		if location >= address && location+8 <= address+4096 {
			binary.LittleEndian.PutUint64(data[location-address:], target)
		}
	}
	return data, nil
}

// ExtractAuthenticationPlugin exports the same image on every host platform.
func (s *StoreCache) ExtractAuthenticationPlugin(destination string) error {
	if err := s.ctx.Err(); err != nil {
		return fmt.Errorf("extract authentication plugin: %w", err)
	}
	return extractDyldImageFromFiles(s.opener, pins.AuthenticationPlugin, destination)
}

// FeatureFlags reads the pinned operating system defaults used by Store metadata.
func (s *StoreCache) FeatureFlags(domain string) ([]byte, error) {
	switch domain {
	case "AppleMediaServices", "Foundation", "CFNetwork":
	default:
		return nil, errors.New("unsupported Store feature domain")
	}
	return s.readSystemFile(pins.FeatureFlagsDirectory + domain + ".plist")
}

// Package profile loads the Store runtime profile generated at build time.
package profile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/klauspost/compress/zstd"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

const (
	maximumMetadataSize = int64(128 << 20)
	maximumPagesSize    = int64(256 << 20)
	maximumPluginSize   = int64(64 << 20)
)

// Data contains immutable metadata, initialized guest pages, and the plugin image.
type Data struct{ Metadata, Pages, Plugin []byte }

type loader struct {
	gate      chan struct{}
	installed *Data
	load      func(context.Context) (Data, error)
}

var defaultLoader = loader{gate: make(chan struct{}, 1), load: decodeEmbedded}

// Load decodes the build-time Store profile once per process.
func Load(ctx context.Context) (Data, error) { return defaultLoader.loadData(ctx) }

// SharedCacheBindings returns exact-build function and data addresses.
func SharedCacheBindings(ctx context.Context) (map[uint64]string, map[uint64]string, error) {
	data, err := Load(ctx)
	if err != nil {
		return nil, nil, err
	}
	var metadata struct {
		SharedCacheFunctions map[uint64]string
		SharedCacheSlots     map[uint64]string
	}
	if err := json.Unmarshal(data.Metadata, &metadata); err != nil {
		return nil, nil, fmt.Errorf("decode Store shared-cache bindings: %w", err)
	}
	if err := validateBindings(metadata.SharedCacheFunctions); err != nil {
		return nil, nil, err
	}
	if err := validateBindings(metadata.SharedCacheSlots); err != nil {
		return nil, nil, err
	}
	return metadata.SharedCacheFunctions, metadata.SharedCacheSlots, nil
}

// StoreIdentity returns the OS version and build associated with the profile.
func StoreIdentity(ctx context.Context) (string, string, error) {
	data, err := Load(ctx)
	if err != nil {
		return "", "", err
	}
	var metadata struct{ ProductVersion, ProductBuildVersion string }
	if err := json.Unmarshal(data.Metadata, &metadata); err != nil {
		return "", "", fmt.Errorf("decode Store identity: %w", err)
	}
	if metadata.ProductVersion == "" || metadata.ProductBuildVersion == "" {
		return "", "", errors.New("store profile has no restore identity")
	}
	return metadata.ProductVersion, metadata.ProductBuildVersion, nil
}

// StoreProductType returns the manifest-selected Mac product identifier.
func StoreProductType(ctx context.Context) (string, error) {
	data, err := Load(ctx)
	if err != nil {
		return "", err
	}
	var metadata struct{ ProductType string }
	if err := json.Unmarshal(data.Metadata, &metadata); err != nil {
		return "", fmt.Errorf("decode Store product type: %w", err)
	}
	if metadata.ProductType == "" {
		return "", errors.New("store profile has no product type")
	}
	return metadata.ProductType, nil
}

// ConfiguratorUserAgent builds a client identity from generated restore data.
func ConfiguratorUserAgent(version, webKit string) string {
	productVersion, build, err := StoreIdentity(context.Background())
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("Configurator/%s (Macintosh; OS X %s; %s) AppleWebKit/%s", version, productVersion, build, webKit)
}

// RuntimeEntries returns exact-build offsets discovered during go generate.
func RuntimeEntries(ctx context.Context) (profileformat.RuntimeEntries, error) {
	data, err := Load(ctx)
	if err != nil {
		return profileformat.RuntimeEntries{}, err
	}
	var metadata struct{ RuntimeEntries profileformat.RuntimeEntries }
	if err := json.Unmarshal(data.Metadata, &metadata); err != nil {
		return profileformat.RuntimeEntries{}, fmt.Errorf("decode Store runtime entries: %w", err)
	}
	if err := validateRuntimeEntries(metadata.RuntimeEntries); err != nil {
		return profileformat.RuntimeEntries{}, err
	}
	return metadata.RuntimeEntries, nil
}

func validateBindings(bindings map[uint64]string) error {
	for address, name := range bindings {
		if name == "" || address == 0 {
			return errors.New("store profile has invalid shared-cache bindings")
		}
	}
	if len(bindings) == 0 {
		return errors.New("store profile has no shared-cache bindings")
	}
	return nil
}

func validateRuntimeEntries(entries profileformat.RuntimeEntries) error {
	for _, key := range []string{
		profileformat.EntryStoreGlobalClose, profileformat.EntryStoreGlobalInit, profileformat.EntryStoreKBSync,
		profileformat.EntryKeyBagImport, profileformat.EntryADIStart, profileformat.EntryADIEnd, profileformat.EntryADIOTP,
	} {
		if entries.Commerce[key] == 0 {
			return errors.New("store profile has incomplete Commerce entries")
		}
	}
	for _, key := range []string{profileformat.EntryKextStart, profileformat.EntryKextSetup, profileformat.EntryKextInit, profileformat.EntryKextMessage} {
		if entries.FairPlayKext[key] == 0 {
			return errors.New("store profile has incomplete FairPlayIOKit entries")
		}
	}
	if entries.ADIDMain == 0 || entries.FairPlayDMain == 0 || entries.FairPlayKextPageOffset >= 4096 {
		return errors.New("store profile has incomplete runtime entries")
	}
	return nil
}

func (l *loader) loadData(ctx context.Context) (Data, error) {
	if ctx == nil {
		return Data{}, errors.New("store profile context is nil")
	}
	select {
	case l.gate <- struct{}{}:
	case <-ctx.Done():
		return Data{}, fmt.Errorf("load Store profile: %w", ctx.Err())
	}
	defer func() { <-l.gate }()
	if err := ctx.Err(); err != nil {
		return Data{}, fmt.Errorf("load Store profile: %w", err)
	}
	if l.installed != nil {
		return *l.installed, nil
	}
	data, err := l.load(ctx)
	if err != nil {
		return Data{}, err
	}
	if err := validateData(data); err != nil {
		return Data{}, err
	}
	l.installed = &data
	return data, nil
}

func decodeEmbedded(ctx context.Context) (Data, error) {
	metadata, err := decodeArtifact(ctx, "metadata", generatedMetadata, maximumMetadataSize)
	if err != nil {
		return Data{}, err
	}
	pages, err := decodeArtifact(ctx, "pages", generatedPages, maximumPagesSize)
	if err != nil {
		return Data{}, err
	}
	plugin, err := decodeArtifact(ctx, "authentication plugin", generatedPlugin, maximumPluginSize)
	if err != nil {
		return Data{}, err
	}
	return Data{Metadata: metadata, Pages: pages, Plugin: plugin}, nil
}

func decodeArtifact(ctx context.Context, name string, compressed []byte, maximum int64) ([]byte, error) {
	decoder, err := zstd.NewReader(contextReader{ctx: ctx, reader: bytes.NewReader(compressed)}, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(uint64(maximum)))
	if err != nil {
		return nil, fmt.Errorf("open generated Store %s: %w", name, err)
	}
	defer decoder.Close()
	data, err := io.ReadAll(io.LimitReader(decoder, maximum+1))
	if err != nil {
		return nil, fmt.Errorf("decode generated Store %s: %w", name, err)
	}
	if len(data) == 0 || int64(len(data)) > maximum {
		return nil, fmt.Errorf("generated Store %s has an invalid size", name)
	}
	return data, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (reader contextReader) Read(data []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.reader.Read(data)
}

func validateData(data Data) error {
	var metadata struct {
		Revision, UUID, PluginUUID                       string
		ProductVersion, ProductBuildVersion, ProductType string
		RuntimeEntries                                   profileformat.RuntimeEntries
		Pages                                            []struct{ Address, Offset uint64 }
		SharedCacheFunctions, SharedCacheSlots           map[uint64]string
	}
	if err := json.Unmarshal(data.Metadata, &metadata); err != nil {
		return fmt.Errorf("decode Store metadata: %w", err)
	}
	if !completeProfile(metadata.Revision, metadata.UUID, metadata.PluginUUID, metadata.ProductVersion, metadata.ProductBuildVersion, metadata.ProductType, metadata.SharedCacheFunctions, metadata.SharedCacheSlots, metadata.Pages, data) {
		return errors.New("incomplete Store profile")
	}
	if err := validateRuntimeEntries(metadata.RuntimeEntries); err != nil {
		return err
	}
	for index, page := range metadata.Pages {
		if page.Address%4096 != 0 || page.Offset != uint64(index)*4096 {
			return errors.New("invalid Store page index")
		}
	}
	return nil
}

func completeProfile(revision, uuid, pluginUUID, version, build, productType string, functions, slots map[uint64]string, pages []struct{ Address, Offset uint64 }, data Data) bool {
	identity := revision == profileformat.CurrentRevision && uuid != "" && pluginUUID != "" && version != "" && build != "" && productType != ""
	bindings := len(functions) != 0 && len(slots) != 0
	pageData := len(pages) != 0 && len(pages) == len(data.Pages)/4096 && len(data.Pages)%4096 == 0
	return identity && bindings && pageData && len(data.Plugin) != 0
}

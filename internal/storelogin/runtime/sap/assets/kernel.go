package assets

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/asn1"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/blacktop/go-macho"
	"github.com/blacktop/go-macho/pkg/fixupchains"
	"github.com/blacktop/go-macho/types"
	"github.com/go-compressions/lzfse"
	"github.com/majd/hermes/internal/pins"
)

const maximumKernelCacheSymbols = 1 << 20

func extractFairPlayKext(ctx context.Context, archive *zip.Reader, paths []string, destination string) error {
	paths = slices.Clone(paths)
	slices.Sort(paths)
	var lastErr error
	for _, path := range paths {
		entry, err := restoreEntry(archive, path, maximumKernelArchive)
		if err == nil {
			err = extractKernelKext(ctx, entry, destination)
		}
		if err == nil {
			data, readErr := os.ReadFile(destination)
			if readErr == nil {
				for _, spec := range requiredFiles {
					if spec.name == "FairPlayIOKit" {
						err = validateFile(spec, data)
						break
					}
				}
			} else {
				err = readErr
			}
		}
		if err == nil {
			return nil
		}
		lastErr = err
		_ = os.Remove(destination)
	}
	return fmt.Errorf("no manifest kernel contains the verified FairPlayIOKit: %w", lastErr)
}

func extractKernelKext(ctx context.Context, entry *zip.File, destination string) error {
	collection, fixups, err := openKernelCollection(ctx, entry)
	if err != nil {
		return err
	}
	defer collection.Close()
	symbols, err := kernelCollectionSymbols(collection)
	if err != nil {
		return err
	}
	member, err := collection.GetFileSetFileByName(pins.FairPlayKextIdentifier)
	if err != nil {
		return fmt.Errorf("find FairPlayIOKit in kernel collection: %w", err)
	}
	resolved := resolveKernelSymbols(member, symbols)
	if err := member.Export(destination, fixups, collection.GetBaseAddress(), resolved); err != nil {
		return fmt.Errorf("export FairPlayIOKit from kernel collection: %w", err)
	}
	info, err := os.Stat(destination)
	if err != nil {
		return fmt.Errorf("inspect exported FairPlayIOKit: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("exported FairPlayIOKit is not a regular file")
	}
	return nil
}

func openKernelCollection(ctx context.Context, entry *zip.File) (*macho.File, *fixupchains.DyldChainedFixups, error) {
	data, err := readArchiveEntry(ctx, entry, maximumKernelArchive)
	if err != nil {
		return nil, nil, fmt.Errorf("read kernel collection: %w", err)
	}
	payload, err := im4pPayload(data)
	if err != nil {
		return nil, nil, fmt.Errorf("decode kernel collection: %w", err)
	}
	if len(payload) == 0 || int64(len(payload)) > maximumKernelArchive {
		return nil, nil, errors.New("kernel payload has an invalid size")
	}
	image, err := lzfse.Decompress(payload)
	if err != nil {
		return nil, nil, fmt.Errorf("decompress kernel collection: %w", err)
	}
	if len(image) == 0 || int64(len(image)) > maximumKernelImage {
		return nil, nil, errors.New("kernel image has an invalid size")
	}
	collection, err := macho.NewFile(bytes.NewReader(image))
	if err != nil {
		return nil, nil, fmt.Errorf("open kernel collection Mach-O: %w", err)
	}
	if collection.Type != types.MH_FILESET {
		_ = collection.Close()
		return nil, nil, errors.New("kernel collection is not a fileset")
	}
	var fixups *fixupchains.DyldChainedFixups
	if collection.HasFixups() {
		fixups, err = collection.DyldChainedFixups()
		if err != nil {
			_ = collection.Close()
			return nil, nil, fmt.Errorf("read kernel fixups: %w", err)
		}
	}
	return collection, fixups, nil
}

func kernelCollectionSymbols(collection *macho.File) (map[string]macho.Symbol, error) {
	symbols := make(map[string]macho.Symbol)
	for _, entry := range collection.FileSets() {
		member, openErr := collection.GetFileSetFileByName(entry.EntryID)
		if openErr != nil || member.Symtab == nil {
			continue
		}
		for _, symbol := range member.Symtab.Syms {
			if symbol.Type.IsExternalSym() && !symbol.Type.IsUndefinedSym() && symbol.Value != 0 {
				symbols[symbol.Name] = symbol
				if len(symbols) > maximumKernelCacheSymbols {
					return nil, errors.New("kernel symbol table exceeds the limit")
				}
			}
		}
	}
	return symbols, nil
}

func resolveKernelSymbols(member *macho.File, symbols map[string]macho.Symbol) []macho.Symbol {
	var resolved []macho.Symbol
	if member.Symtab != nil {
		for _, symbol := range member.Symtab.Syms {
			if !symbol.Type.IsUndefinedSym() || symbol.Name == "" {
				continue
			}
			if target, ok := symbols[symbol.Name]; ok {
				resolved = append(resolved, macho.Symbol{
					Name:  symbol.Name,
					Type:  types.N_ABS | types.N_EXT,
					Desc:  symbol.Desc,
					Value: target.Value,
				})
			}
		}
	}
	return resolved
}

func im4pPayload(data []byte) ([]byte, error) {
	var container asn1.RawValue
	rest, err := asn1.Unmarshal(data, &container)
	if err != nil || len(rest) != 0 || container.Tag != asn1.TagSequence || !container.IsCompound {
		return nil, errors.New("invalid IM4P container")
	}
	contents := container.Bytes
	fields := make([]asn1.RawValue, 0, 4)
	for len(contents) != 0 && len(fields) < 4 {
		var field asn1.RawValue
		contents, err = asn1.Unmarshal(contents, &field)
		if err != nil {
			return nil, fmt.Errorf("decode IM4P field: %w", err)
		}
		fields = append(fields, field)
	}
	if len(fields) != 4 || fields[0].Tag != asn1.TagIA5String || string(fields[0].Bytes) != "IM4P" || fields[1].Tag != asn1.TagIA5String || string(fields[1].Bytes) != "krnl" || fields[3].Tag != asn1.TagOctetString {
		return nil, errors.New("invalid IM4P kernel payload")
	}
	return append([]byte(nil), fields[3].Bytes...), nil
}

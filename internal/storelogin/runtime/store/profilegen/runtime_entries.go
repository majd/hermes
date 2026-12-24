package profilegen

import (
	"bytes"
	"encoding/hex"
	"fmt"

	"github.com/blacktop/go-macho"
	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

var currentCommerceSignatures = pins.CurrentCommerceSignatures()

var commerceEntrySignatures = map[string]string{
	profileformat.EntryStoreGlobalClose: currentCommerceSignatures.StoreGlobalClose,
	profileformat.EntryStoreGlobalInit:  currentCommerceSignatures.StoreGlobalInit,
	profileformat.EntryKeyBagImport:     currentCommerceSignatures.KeyBagImport,
	profileformat.EntryStoreKBSync:      currentCommerceSignatures.StoreKBSync,
	profileformat.EntryADIStart:         currentCommerceSignatures.ADIStart,
	profileformat.EntryADIEnd:           currentCommerceSignatures.ADIEnd,
	profileformat.EntryADIOTP:           currentCommerceSignatures.ADIOTP,
}

func discoverRuntimeEntries(bundle assets.Bundle) (profileformat.RuntimeEntries, error) {
	commerce := make(map[string]uint64, len(commerceEntrySignatures))
	for name, signature := range commerceEntrySignatures {
		offset, err := findCodeSignature(bundle.Commerce, signature)
		if err != nil {
			return profileformat.RuntimeEntries{}, fmt.Errorf("discover Commerce %s: %w", name, err)
		}
		commerce[name] = offset
	}
	adid, err := mainEntryOffset(bundle.ADID)
	if err != nil {
		return profileformat.RuntimeEntries{}, fmt.Errorf("discover ADID entry: %w", err)
	}
	fairPlayD, err := mainEntryOffset(bundle.FairPlayD)
	if err != nil {
		return profileformat.RuntimeEntries{}, fmt.Errorf("discover fairplayd entry: %w", err)
	}
	currentKextSymbols := pins.CurrentKextSymbols()
	kextSymbols := map[string]string{
		profileformat.EntryKextStart:   currentKextSymbols.Start,
		profileformat.EntryKextSetup:   currentKextSymbols.Setup,
		profileformat.EntryKextInit:    currentKextSymbols.Init,
		profileformat.EntryKextMessage: currentKextSymbols.Message,
	}
	kext := make(map[string]uint64, len(kextSymbols))
	for name, symbol := range kextSymbols {
		offset, err := symbolOffset(bundle.FairPlayKext, symbol)
		if err != nil {
			return profileformat.RuntimeEntries{}, fmt.Errorf("discover FairPlayIOKit %s: %w", name, err)
		}
		kext[name] = offset
	}
	file, err := macho.NewFile(bytes.NewReader(bundle.FairPlayKext))
	if err != nil {
		return profileformat.RuntimeEntries{}, fmt.Errorf("open FairPlayIOKit: %w", err)
	}
	defer file.Close()
	return profileformat.RuntimeEntries{
		Commerce: commerce, ADIDMain: adid, FairPlayDMain: fairPlayD,
		FairPlayKext: kext, FairPlayKextPageOffset: file.GetBaseAddress() & 0xfff,
	}, nil
}

func findCodeSignature(data []byte, encoded string) (uint64, error) {
	signature, err := hex.DecodeString(encoded)
	if err != nil || len(signature) < 16 {
		return 0, fmt.Errorf("invalid signature")
	}
	file, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	defer file.Close()
	var match uint64
	for _, section := range file.Sections {
		if !section.Flags.IsPureInstructions() && !section.Flags.IsSomeInstructions() {
			continue
		}
		contents, err := section.Data()
		if err != nil {
			return 0, err
		}
		for start := 0; start <= len(contents)-len(signature); {
			relative := bytes.Index(contents[start:], signature)
			if relative < 0 {
				break
			}
			address := section.Addr + uint64(start+relative)
			if match != 0 {
				return 0, fmt.Errorf("signature is ambiguous")
			}
			match = address
			start += relative + 4
		}
	}
	if match == 0 || match < file.GetBaseAddress() {
		return 0, fmt.Errorf("signature is missing")
	}
	return match - file.GetBaseAddress(), nil
}

func mainEntryOffset(data []byte) (uint64, error) {
	file, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	defer file.Close()
	for _, load := range file.Loads {
		if entry, ok := load.(*macho.EntryPoint); ok && entry.EntryOffset != 0 {
			return entry.EntryOffset, nil
		}
	}
	return 0, fmt.Errorf("LC_MAIN is missing")
}

func symbolOffset(data []byte, name string) (uint64, error) {
	file, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	defer file.Close()
	address, err := file.FindSymbolAddress(name)
	if err != nil || address < file.GetBaseAddress() {
		return 0, fmt.Errorf("symbol %s is missing", name)
	}
	return address - file.GetBaseAddress(), nil
}

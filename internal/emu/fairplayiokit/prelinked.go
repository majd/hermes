package fairplayiokit

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/blacktop/go-macho"
	"github.com/majd/hermes/internal/pins"
)

const maximumPrelinkedMetadataSize = int64(16 << 20)

type prelinkedMetadata struct {
	kernelSymbols   map[uint64]string
	kernelFunctions map[uint64]string
}

func readPrelinkedMetadata(kextPath, kernelSymbolsPath, kernelPath string) (*prelinkedMetadata, error) {
	if kernelSymbolsPath == "" && kernelPath == "" {
		kernelSymbolsPath = kextPath + ".symbols.json"
	}
	kernelSymbols, err := readKernelSymbolMap(kernelSymbolsPath)
	if err != nil {
		return nil, err
	}
	kernelFunctions, err := readKernelSymbolTable(kernelPath, kernelSymbols)
	if err != nil {
		return nil, err
	}
	if len(kernelSymbols) == 0 {
		return nil, errors.New("exact-build kernel symbols are empty")
	}
	return &prelinkedMetadata{kernelSymbols: kernelSymbols, kernelFunctions: kernelFunctions}, nil
}

func readKernelSymbolMap(path string) (map[uint64]string, error) {
	symbols := make(map[uint64]string)
	if path != "" {
		symbolData, err := readFile(path, maximumPrelinkedMetadataSize)
		if err != nil {
			return nil, fmt.Errorf("read exact-build kernel symbols: %w", err)
		}
		rawSymbols := make(map[string]string)
		if err := json.Unmarshal(symbolData, &rawSymbols); err != nil {
			return nil, fmt.Errorf("decode exact-build kernel symbols: %w", err)
		}
		if len(rawSymbols) == 0 || len(rawSymbols) > 1_000_000 {
			return nil, errors.New("exact-build kernel symbol map has an invalid entry count")
		}
		for rawAddress, name := range rawSymbols {
			address, parseErr := strconv.ParseUint(rawAddress, 10, 64)
			if parseErr != nil || address == 0 || name == "" {
				return nil, errors.New("exact-build kernel symbol map contains an invalid entry")
			}
			symbols[address] = normalizeKernelSymbol(name)
		}
	}
	return symbols, nil
}

func readKernelSymbolTable(path string, symbols map[uint64]string) (map[uint64]string, error) {
	functions := make(map[uint64]string)
	if path != "" {
		kernel, err := macho.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open exact-build kernelcache: %w", err)
		}
		defer kernel.Close()
		if kernel.Symtab == nil || len(kernel.Symtab.Syms) == 0 {
			return nil, errors.New("exact-build kernelcache has no symbol table")
		}
		for _, symbol := range kernel.Symtab.Syms {
			if symbol.Value == 0 || symbol.Name == "" || symbol.Type.IsUndefinedSym() {
				continue
			}
			name := normalizeKernelSymbol(symbol.Name)
			symbols[symbol.Value] = name
			if kernelSymbolIsCode(kernel, symbol.Sect) {
				functions[symbol.Value] = name
			}
		}
	}
	return functions, nil
}

func normalizeKernelSymbol(name string) string {
	if strings.HasPrefix(name, "_") {
		return name
	}
	return "_" + name
}

func kernelSymbolIsCode(file *macho.File, sectionIndex uint8) bool {
	if sectionIndex == 0 || int(sectionIndex) > len(file.Sections) {
		return false
	}
	section := file.Sections[int(sectionIndex)-1]
	return section.Seg == "__TEXT_EXEC"
}

func patchPrelinkedImports(file *macho.File, runtime *emulatedRuntime, image []byte, metadata *prelinkedMetadata) error {
	if metadata == nil {
		return errors.New("stripped FairPlayIOKit requires exact-build kernel symbols")
	}
	imports, err := prelinkedGOTImports(file, image)
	if err != nil {
		return err
	}
	for _, item := range imports {
		name, ok := metadata.kernelSymbols[item.target]
		if !ok {
			name = fmt.Sprintf("$kernel.%#x", item.target)
		}
		binding, err := runtime.bindAt(name, item.target)
		if err != nil {
			return fmt.Errorf("bind FairPlayIOKit import %s: %w", name, err)
		}
		binary.LittleEndian.PutUint64(image[item.offset:item.offset+8], binding)
	}
	for address, name := range metadata.kernelSymbols {
		if _, supported := emulatedKernelData(name, runtime.host); !supported {
			continue
		}
		if _, err := runtime.bindAt(name, address); err != nil {
			return fmt.Errorf("bind direct FairPlayIOKit data import %s: %w", name, err)
		}
	}
	if err := patchPrelinkedEncodedImports(file, runtime, image, metadata.kernelFunctions); err != nil {
		return err
	}
	return nil
}

type prelinkedImport struct{ slot, target, offset uint64 }

func prelinkedGOTImports(file *macho.File, image []byte) ([]prelinkedImport, error) {
	var imports []prelinkedImport
	for _, section := range file.Sections {
		if section.Seg != "__DATA_CONST" || section.Name != "__got" {
			continue
		}
		if imports != nil {
			return nil, errors.New("FairPlayIOKit contains multiple GOT sections")
		}
		if !validGOTSize(section.Size) {
			return nil, fmt.Errorf("FairPlayIOKit GOT has invalid size %#x", section.Size)
		}
		start := uint64(section.Offset)
		if start > uint64(len(image)) || section.Size > uint64(len(image))-start {
			return nil, errors.New("FairPlayIOKit GOT exceeds the image")
		}
		imports = make([]prelinkedImport, 0, section.Size/8)
		for relative := uint64(0); relative < section.Size; relative += 8 {
			slot, overflow := add(section.Addr, relative)
			if overflow {
				return nil, errors.New("FairPlayIOKit GOT address overflows")
			}
			offset := start + relative
			target := binary.LittleEndian.Uint64(image[offset : offset+8])
			if target == 0 || target&(uint64(1)<<63) == 0 || imageContainsAddress(file, target) {
				return nil, fmt.Errorf("FairPlayIOKit GOT slot %#x has invalid kernel target %#x", slot, target)
			}
			imports = append(imports, prelinkedImport{slot: slot, target: target, offset: offset})
		}
	}
	if imports == nil {
		return nil, errors.New("FairPlayIOKit contains no GOT section")
	}
	return imports, nil
}

func validGOTSize(size uint64) bool { return size != 0 && size%8 == 0 && size/8 <= 4096 }

const maximumEncodedImportAddend = uint64(15)

func patchPrelinkedEncodedImports(file *macho.File, runtime *emulatedRuntime, image []byte, symbols map[uint64]string) error {
	if len(symbols) == 0 {
		return errors.New("exact-build kernelcache has no executable symbols")
	}
	candidates := encodedImportCandidates(symbols)
	patched, err := patchEncodedImports(file, runtime, image, candidates)
	if err != nil {
		return err
	}
	if patched == 0 {
		return errors.New("FairPlayIOKit image contains no encoded kernel imports")
	}
	return nil
}

type encodedImport struct {
	name   string
	addend uint64
}

func encodedImportCandidates(symbols map[uint64]string) map[uint64]encodedImport {
	candidates := make(map[uint64]encodedImport, len(symbols)*int(maximumEncodedImportAddend+1))
	for address, name := range symbols {
		for addend := uint64(0); addend <= maximumEncodedImportAddend; addend++ {
			encoded, overflow := add(address, addend)
			if overflow {
				continue
			}
			candidate := encodedImport{name: name, addend: addend}
			if previous, exists := candidates[encoded]; exists && (previous.addend < addend || previous.addend == addend && previous.name <= name) {
				continue
			}
			candidates[encoded] = candidate
		}
	}
	return candidates
}

func patchEncodedImports(file *macho.File, runtime *emulatedRuntime, image []byte, candidates map[uint64]encodedImport) (int, error) {
	patched := 0
	for _, segment := range file.Segments() {
		if segment.Filesz < 8 || segment.Name == "__TEXT" || segment.Name == "__TEXT_EXEC" {
			continue
		}
		end, overflow := add(segment.Offset, segment.Filesz)
		if overflow || end > uint64(len(image)) {
			return 0, fmt.Errorf("FairPlayIOKit segment %s exceeds image", segment.Name)
		}
		for offset := segment.Offset; offset+8 <= end; offset += 8 {
			raw := binary.LittleEndian.Uint64(image[offset : offset+8])
			candidate, ok := candidates[raw]
			if !ok {
				continue
			}
			binding, err := runtime.bind(candidate.name)
			if err != nil {
				return 0, fmt.Errorf("bind FairPlayIOKit encoded import %s: %w", candidate.name, err)
			}
			encoded, overflow := add(binding, candidate.addend)
			if overflow {
				return 0, fmt.Errorf("encode FairPlayIOKit import %s: address overflows", candidate.name)
			}
			binary.LittleEndian.PutUint64(image[offset:offset+8], encoded)
			patched++
		}
	}
	return patched, nil
}

type instructionPattern = pins.InstructionPattern

func discoverStrippedFairPlaySymbols(file *macho.File, data []byte) (map[string]uint64, error) {
	text, err := fairPlayExecutableSegment(file, data)
	if err != nil {
		return nil, err
	}
	code := data[text.Offset : text.Offset+text.Filesz]
	patterns := pins.CurrentMobileKextPatterns()
	core, err := discoverCoreFairPlayEntries(file, text, code, patterns)
	if err != nil {
		return nil, err
	}
	client, err := discoverUserClientEntries(text, code, patterns)
	if err != nil {
		return nil, err
	}
	maps.Copy(core, client)
	return core, nil
}

func fairPlayExecutableSegment(file *macho.File, data []byte) (*macho.Segment, error) {
	for _, segment := range file.Segments() {
		if segment.Name == "__TEXT_EXEC" && segment.Filesz != 0 && segment.Offset <= uint64(len(data)) && segment.Filesz <= uint64(len(data))-segment.Offset {
			return segment, nil
		}
	}
	return nil, errors.New("stripped FairPlayIOKit has no valid executable segment")
}

func discoverCoreFairPlayEntries(file *macho.File, text *macho.Segment, code []byte, patterns pins.MobileKextPatterns) (map[string]uint64, error) {
	startOffset, err := findUniqueInstructionPattern(code, patterns.Start)
	if err != nil {
		return nil, fmt.Errorf("locate FairPlayIOKit startup entry: %w", err)
	}
	start := text.Addr + uint64(startOffset)
	openWrapperOffset, err := findUniqueInstructionPattern(code, patterns.Open)
	if err != nil {
		return nil, fmt.Errorf("locate FairPlayIOKit session wrapper: %w", err)
	}
	openBranch := binary.LittleEndian.Uint32(code[openWrapperOffset+20 : openWrapperOffset+24])
	open, ok := arm64BranchTarget(text.Addr+uint64(openWrapperOffset)+20, openBranch)
	if !ok || !imageContainsAddress(file, open) {
		return nil, errors.New("FairPlayIOKit session wrapper has an invalid target")
	}
	decryptWrappers := findInstructionPatterns(code[openWrapperOffset:], patterns.Decrypt)
	if len(decryptWrappers) < 2 {
		return nil, errors.New("locate FairPlayIOKit page-decrypt wrapper: pattern is missing")
	}
	decryptWrapperOffset := openWrapperOffset + decryptWrappers[1]
	decryptBranch := binary.LittleEndian.Uint32(code[decryptWrapperOffset+36 : decryptWrapperOffset+40])
	decrypt, ok := arm64BranchTarget(text.Addr+uint64(decryptWrapperOffset)+36, decryptBranch)
	if !ok || !imageContainsAddress(file, decrypt) {
		return nil, errors.New("FairPlayIOKit page-decrypt wrapper has an invalid target")
	}
	initialize, err := discoverFairPlayInitialize(file, text, code, start)
	if err != nil {
		return nil, err
	}
	return map[string]uint64{pins.KextStartSymbol: start, pins.KextSetupSymbol: initialize, pins.KextOpenSymbol: open, pins.KextPageDecryptSymbol: decrypt}, nil
}

func discoverFairPlayInitialize(file *macho.File, text *macho.Segment, code []byte, start uint64) (uint64, error) {
	initialize := uint64(0)
	for offset := 0; offset+12 <= len(code); offset += 4 {
		instruction := binary.LittleEndian.Uint32(code[offset : offset+4])
		target, branch := arm64BranchTarget(text.Addr+uint64(offset), instruction)
		if !branch || instruction&0xfc000000 != 0x94000000 || target != start {
			continue
		}
		next := binary.LittleEndian.Uint32(code[offset+8 : offset+12])
		candidate, call := arm64BranchTarget(text.Addr+uint64(offset)+8, next)
		if !call || next&0xfc000000 != 0x94000000 || !imageContainsAddress(file, candidate) {
			continue
		}
		if initialize != 0 && initialize != candidate {
			return 0, errors.New("locate FairPlayIOKit initialization entry: pattern is ambiguous")
		}
		initialize = candidate
	}
	if initialize == 0 {
		return 0, errors.New("locate FairPlayIOKit initialization entry: pattern is missing")
	}
	return initialize, nil
}

func discoverUserClientEntries(text *macho.Segment, code []byte, patterns pins.MobileKextPatterns) (map[string]uint64, error) {
	sendMessageOffset, err := findUniqueInstructionPattern(code, patterns.SendMessage)
	if err != nil {
		return nil, fmt.Errorf("locate FairPlayIOKit SendFPMessage user-client entry: %w", err)
	}
	selector22Offset, err := findUniqueInstructionPattern(code, patterns.Selector22)
	if err != nil {
		return nil, fmt.Errorf("locate FairPlayIOKit selector-22 user-client entry: %w", err)
	}
	selector23Offset, err := findUniqueInstructionPattern(code, patterns.Selector23)
	if err != nil {
		return nil, fmt.Errorf("locate FairPlayIOKit selector-23 user-client entry: %w", err)
	}
	providerSendOffset, err := findUniqueInstructionPattern(code, patterns.ProviderSend)
	if err != nil {
		return nil, fmt.Errorf("locate FairPlayIOKit SendFPMessage provider entry: %w", err)
	}
	providerSend := text.Addr + uint64(providerSendOffset)
	providerSelector22 := providerSend + 0x30
	providerSelector23 := providerSend + 0x34
	for name, address := range map[string]uint64{
		"selector-22": providerSelector22,
		"selector-23": providerSelector23,
	} {
		offset := address - text.Addr
		if offset+4 > uint64(len(code)) || binary.LittleEndian.Uint32(code[offset:offset+4])&0xfc000000 != 0x14000000 {
			return nil, fmt.Errorf("FairPlayIOKit %s provider entry has an invalid branch", name)
		}
	}
	return map[string]uint64{
		"$hermes.ucSendFPMessage":       text.Addr + uint64(sendMessageOffset),
		"$hermes.ucSelector22":          text.Addr + uint64(selector22Offset),
		"$hermes.ucSelector23":          text.Addr + uint64(selector23Offset),
		"$hermes.providerSendFPMessage": providerSend,
		"$hermes.providerSelector22":    providerSelector22,
		"$hermes.providerSelector23":    providerSelector23,
	}, nil
}

func findUniqueInstructionPattern(code []byte, pattern []instructionPattern) (int, error) {
	matches := findInstructionPatterns(code, pattern)
	if len(matches) != 1 {
		return 0, fmt.Errorf("expected one match, found %d", len(matches))
	}
	return matches[0], nil
}

func findInstructionPatterns(code []byte, pattern []instructionPattern) []int {
	if len(pattern) == 0 {
		return nil
	}
	width := len(pattern) * 4
	var matches []int
	for offset := 0; offset+width <= len(code); offset += 4 {
		matched := true
		for index, expected := range pattern {
			instruction := binary.LittleEndian.Uint32(code[offset+index*4 : offset+index*4+4])
			if instruction&expected.Mask != expected.Value&expected.Mask {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, offset)
		}
	}
	return matches
}

func arm64BranchTarget(pc uint64, instruction uint32) (uint64, bool) {
	if instruction&0x7c000000 != 0x14000000 {
		return 0, false
	}
	delta := int64(instruction&0x03ffffff) << 2
	if delta&(1<<27) != 0 {
		delta -= 1 << 28
	}
	return addPCRelative(pc, delta)
}

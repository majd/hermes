package fairplayiokit

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"github.com/blacktop/go-macho"
	"github.com/blacktop/go-macho/types"
	"github.com/majd/hermes/internal/sap/unicorn"
)

const (
	imageBase                 = uint64(0x20_0000_0000)
	heapBase                  = uint64(0x30_0000_0000)
	heapSize                  = uint64(256 << 20)
	stubBase                  = uint64(0xffff_fe00_0d00_0000)
	stubSize                  = uint64(2 << 20)
	shimDataBase              = stubBase + stubSize/2
	shimDataSize              = stubSize / 2
	stackBase                 = uint64(0x50_0000_0000)
	stackSize                 = uint64(8 << 20)
	stopBase                  = uint64(0x60_0000_0000)
	driverPageSize            = uint64(0x1000)
	maximumKextSize           = int64(64 << 20)
	maximumFixupSize          = int64(128 << 20)
	maximumImageSize          = uint64(512 << 20)
	arm64CPUType              = uint64(0x0100000c)
	arm64Subtype              = uint64(0)
	fairPlayOriginLibraryLoad = uint64(2)
)

var returnInstruction = []byte{0xc0, 0x03, 0x5f, 0xd6}

func readFairPlayIOKitFixups(kextPath string) ([]byte, error) {
	path := filepath.Join(filepath.Dir(kextPath), "FairPlayIOKit.fixups")
	data, err := readFile(path, maximumFixupSize)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read FairPlayIOKit fixups: %w", err)
	}
	return data, nil
}

// MobileHostOptions describes the verified FairPlayIOKit bridge profile.
type MobileHostOptions struct {
	KernelSymbolsPath string
	KernelPath        string
	DeviceProductID   []byte
	MachineID         []byte
	Build             string
	Model             string
	Machine           string
}

type loadedImage struct {
	base    uint64
	symbols map[string]uint64
}

func (i *loadedImage) symbol(name string) (uint64, error) {
	address, ok := i.symbols[name]
	if !ok {
		return 0, fmt.Errorf("FairPlayIOKit symbol %s is missing", name)
	}
	return address, nil
}

func loadImage(engine *unicorn.Engine, runtime *emulatedRuntime, data, prelinkedFixups []byte, metadata *prelinkedMetadata) (*loadedImage, error) {
	file, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse Mach-O: %w", err)
	}
	defer file.Close()
	if file.CPU != types.CPUArm64 {
		return nil, fmt.Errorf("expected ARM64 FairPlayIOKit image, found %s", file.CPU)
	}
	if file.Symtab == nil {
		return nil, errors.New("FairPlayIOKit image has no symbol table")
	}
	if len(prelinkedFixups) != 0 || file.GetBaseAddress()&(uint64(1)<<63) != 0 {
		return loadPrelinkedImage(engine, runtime, file, data, prelinkedFixups, metadata)
	}
	imageSize, err := imageMemorySize(file)
	if err != nil {
		return nil, err
	}
	if err := engine.MemMap(imageBase, imageSize); err != nil {
		return nil, fmt.Errorf("map image: %w", err)
	}
	image := make([]byte, imageSize)
	if err := copyImageSegments(file, data, image); err != nil {
		return nil, err
	}
	fixups, err := file.DyldChainedFixups()
	if err != nil {
		return nil, fmt.Errorf("parse chained fixups: %w", err)
	}
	if fixups == nil {
		return nil, errors.New("FairPlayIOKit image has no chained fixups")
	}
	if err := applyArm64eKernelFixups(file, runtime, data, image, fixups); err != nil {
		return nil, err
	}
	if err := engine.MemWrite(imageBase, image); err != nil {
		return nil, fmt.Errorf("write image: %w", err)
	}
	symbols := imageSymbols(file, imageBase, imageSize)
	return &loadedImage{base: imageBase, symbols: symbols}, nil
}

func imageMemorySize(file *macho.File) (uint64, error) {
	var size uint64
	for _, segment := range file.Segments() {
		end, overflow := add(segment.Addr, segment.Memsz)
		if overflow {
			return 0, fmt.Errorf("FairPlayIOKit segment %s overflows", segment.Name)
		}
		size = max(size, end)
	}
	size, overflow := align(size, driverPageSize)
	if overflow || size == 0 || size > maximumImageSize {
		return 0, errors.New("invalid FairPlayIOKit image size")
	}
	return size, nil
}

func copyImageSegments(file *macho.File, data, image []byte) error {
	for _, segment := range file.Segments() {
		if segment.Filesz == 0 {
			continue
		}
		fileEnd, overflow := add(segment.Offset, segment.Filesz)
		memoryEnd, memoryOverflow := add(segment.Addr, segment.Filesz)
		if overflow || memoryOverflow || fileEnd > uint64(len(data)) || memoryEnd > uint64(len(image)) {
			return fmt.Errorf("FairPlayIOKit segment %s exceeds image", segment.Name)
		}
		copy(image[segment.Addr:memoryEnd], data[segment.Offset:fileEnd])
		if segment.Name == "__TEXT_EXEC" {
			normalizeARM64eCode(image[segment.Addr:memoryEnd])
		}
	}
	return nil
}

func imageSymbols(file *macho.File, base, size uint64) map[string]uint64 {
	symbols := make(map[string]uint64, len(file.Symtab.Syms))
	for _, symbol := range file.Symtab.Syms {
		if !symbol.Type.IsUndefinedSym() && symbol.Value < size {
			symbols[symbol.Name] = base + symbol.Value
		}
	}
	return symbols
}

type imageRange struct {
	start uint64
	end   uint64
}

func loadPrelinkedImage(engine *unicorn.Engine, runtime *emulatedRuntime, file *macho.File, data, sidecar []byte, metadata *prelinkedMetadata) (*loadedImage, error) {
	var (
		fixups []fairPlayFixup
		pages  []fairPlayPage
		err    error
	)
	if len(sidecar) != 0 {
		fixups, pages, err = parseFairPlayFixups(sidecar)
		if err != nil {
			return nil, fmt.Errorf("parse FairPlayIOKit fixups: %w", err)
		}
	}
	image := append([]byte(nil), data...)
	externalSymbols := prelinkedExternalSymbols(file)
	if err := applyPrelinkedFixups(file, runtime, image, fixups, externalSymbols); err != nil {
		return nil, err
	}
	if err := preparePrelinkedImports(file, runtime, image, metadata); err != nil {
		return nil, err
	}
	ranges, err := prelinkedImageRanges(file, pages)
	if err != nil {
		return nil, err
	}
	if err := mapPrelinkedRanges(engine, ranges, pages); err != nil {
		return nil, err
	}
	instructionShims, err := loadPrelinkedSegments(engine, file, runtime, image, externalSymbols)
	if err != nil {
		return nil, err
	}
	if err := runtime.installInstructionShims(instructionShims); err != nil {
		return nil, err
	}
	symbols, err := prelinkedSymbols(file, data)
	if err != nil {
		return nil, err
	}
	return &loadedImage{base: file.GetBaseAddress(), symbols: symbols}, nil
}

func preparePrelinkedImports(file *macho.File, runtime *emulatedRuntime, image []byte, metadata *prelinkedMetadata) error {
	if len(file.Symtab.Syms) == 0 {
		return patchPrelinkedImports(file, runtime, image, metadata)
	}
	return applyIndirectSymbols(file, runtime, image)
}

func prelinkedSymbols(file *macho.File, data []byte) (map[string]uint64, error) {
	symbols := make(map[string]uint64, len(file.Symtab.Syms))
	for _, symbol := range file.Symtab.Syms {
		if symbol.Type.IsUndefinedSym() || !imageContainsAddress(file, symbol.Value) {
			continue
		}
		symbols[symbol.Name] = symbol.Value
	}
	if len(file.Symtab.Syms) == 0 {
		discovered, err := discoverStrippedFairPlaySymbols(file, data)
		if err != nil {
			return nil, err
		}
		maps.Copy(symbols, discovered)
	}
	return symbols, nil
}

func prelinkedExternalSymbols(file *macho.File) map[uint64]string {
	result := make(map[uint64]string)
	for _, symbol := range file.Symtab.Syms {
		if !symbol.Type.IsUndefinedSym() && symbol.Value != 0 && !imageContainsAddress(file, symbol.Value) {
			result[symbol.Value] = symbol.Name
		}
	}
	return result
}

func applyPrelinkedFixups(file *macho.File, runtime *emulatedRuntime, image []byte, fixups []fairPlayFixup, symbols map[uint64]string) error {
	for _, fixup := range fixups {
		if fixup.fileOffset > uint64(len(image)) || uint64(len(image))-fixup.fileOffset < 8 {
			return fmt.Errorf("FairPlayIOKit fixup at file offset %#x exceeds image", fixup.fileOffset)
		}
		value := fixup.target
		if name, ok := symbols[value]; ok && !imageContainsAddress(file, value) {
			var err error
			value, err = runtime.bind(name)
			if err != nil {
				return fmt.Errorf("bind FairPlayIOKit fixup %s: %w", name, err)
			}
		}
		binary.LittleEndian.PutUint64(image[fixup.fileOffset:fixup.fileOffset+8], value)
	}
	return nil
}

func mapPrelinkedRanges(engine *unicorn.Engine, ranges []imageRange, pages []fairPlayPage) error {
	for _, memory := range ranges {
		if err := engine.MemMap(memory.start, memory.end-memory.start); err != nil {
			return fmt.Errorf("map prelinked image at %#x: %w", memory.start, err)
		}
	}
	for _, page := range pages {
		if err := engine.MemWrite(page.address, page.data); err != nil {
			return fmt.Errorf("write FairPlay kernelcache page at %#x: %w", page.address, err)
		}
	}
	return nil
}

func loadPrelinkedSegments(engine *unicorn.Engine, file *macho.File, runtime *emulatedRuntime, image []byte, external map[uint64]string) (map[uint64]uint32, error) {
	shims := make(map[uint64]uint32)
	for _, segment := range file.Segments() {
		if segment.Filesz == 0 {
			continue
		}
		fileEnd, overflow := add(segment.Offset, segment.Filesz)
		if overflow || fileEnd > uint64(len(image)) {
			return nil, fmt.Errorf("FairPlayIOKit segment %s exceeds image", segment.Name)
		}
		contents := image[segment.Offset:fileEnd]
		if segment.Name == "__TEXT_EXEC" {
			contents = append([]byte(nil), contents...)
			normalizeARM64eCode(contents)
			if err := patchPrelinkedBranches(contents, segment.Addr, file, runtime, external); err != nil {
				return nil, err
			}
			maps.Copy(shims, patchUnsupportedInstructions(contents, segment.Addr))
		}
		if err := engine.MemWrite(segment.Addr, contents); err != nil {
			return nil, fmt.Errorf("write FairPlayIOKit segment %s: %w", segment.Name, err)
		}
	}
	return shims, nil
}

func imageContainsAddress(file *macho.File, address uint64) bool {
	for _, segment := range file.Segments() {
		end, overflow := add(segment.Addr, segment.Memsz)
		if !overflow && address >= segment.Addr && address < end {
			return true
		}
	}
	return false
}

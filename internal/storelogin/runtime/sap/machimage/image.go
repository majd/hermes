package machimage

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/blacktop/go-macho"
	"github.com/blacktop/go-macho/pkg/fixupchains"
	"github.com/blacktop/go-macho/types"

	"github.com/majd/hermes/internal/machoutil"
)

const (
	pageSize     = uint64(0x1000)
	maxImageSpan = uint64(1 << 30)
	pointerSize  = uint64(8)
)

type Memory interface {
	MemMap(address, size uint64) error
	MemWrite(address uint64, data []byte) error
}

type Image struct {
	name             string
	data             []byte
	modified         map[uint64][]byte
	instructions     map[uint64][]instructionPatch
	file             *macho.File
	base             uint64
	segments         []*macho.Segment
	binds            []types.Bind
	rebases          []types.Rebase
	chained          *fixupchains.DyldChainedFixups
	standaloneFixups *fixupchains.DyldChainedFixups
	fixups           []chainedRelocation
	threaded         []threadedStart
	ordinals         []types.Bind
	arm64Shims       map[uint64]uint32
	standalone       bool
	relocated        bool
	loadedBase       uint64
}

func (i *Image) Base() uint64 {
	return i.base
}

func openImage(name string, data []byte, modified map[uint64][]byte) (*Image, error) {
	image := &Image{name: name, data: data, modified: modified}
	file, preparation, cached, key, err := image.openMachO()
	if err != nil {
		return nil, err
	}
	image.file, image.base = file, file.GetBaseAddress()
	image.segments = file.Segments()
	if err := machoutil.ValidateSegments(image.name, uint64(len(image.data)), image.segments); err != nil {
		return nil, err
	}
	if cached {
		image.instructions, image.fixups = preparation.instructions, preparation.fixups
		image.binds, image.rebases = preparation.binds, preparation.rebases
		return image, nil
	}
	if err := image.prepareRelocations(); err != nil {
		return nil, err
	}
	if modified != nil {
		if err := image.cachePreparation(key); err != nil {
			return nil, err
		}
	}
	return image, nil
}

func (i *Image) openMachO() (*macho.File, imagePreparation, bool, [sha256.Size]byte, error) {
	var reader io.ReaderAt = bytes.NewReader(i.data)
	if i.modified != nil {
		reader = imageInput{i}
	}
	var key [sha256.Size]byte
	var preparation imagePreparation
	var cached bool
	if i.modified != nil {
		key = sha256.Sum256(i.data)
		preparation, cached = imagePreparations.get(key)
	}
	var file *macho.File
	var err error
	if cached {
		file, err = macho.NewFile(reader, macho.FileConfig{LoadExcluding: []types.LoadCmd{types.LC_SYMTAB, types.LC_DYSYMTAB, types.LC_CODE_SIGNATURE}})
		if err == nil {
			file.Symtab, file.Dysymtab = preparation.symtab, preparation.dysymtab
		}
	} else {
		file, err = macho.NewFile(reader)
	}
	if err != nil {
		return nil, preparation, cached, key, fmt.Errorf("open %s Mach-O: %w", i.name, err)
	}
	if file.CPU != types.CPUArm64 {
		return nil, preparation, cached, key, fmt.Errorf("open %s: expected arm64 Mach-O, found %s", i.name, file.CPU)
	}
	return file, preparation, cached, key, nil
}

func (i *Image) prepareRelocations() error {
	if err := i.removePointerAuthentication(); err != nil {
		return err
	}
	var err error
	if i.file.HasDyldChainedFixups() {
		i.chained, err = i.file.DyldChainedFixups()
		if err != nil {
			return fmt.Errorf("read %s chained fixups: %w", i.name, err)
		}
		if _, err := i.chained.Parse(); err != nil {
			return fmt.Errorf("parse %s chained fixups: %w", i.name, err)
		}
	} else {
		i.binds, err = i.file.GetBindInfo()
		if err != nil && !errors.Is(err, macho.ErrMachODyldInfoNotFound) {
			return fmt.Errorf("read %s bindings: %w", i.name, err)
		}
		i.rebases, err = i.file.GetRebaseInfo()
		if err != nil && !errors.Is(err, macho.ErrMachODyldInfoNotFound) {
			return fmt.Errorf("read %s rebases: %w", i.name, err)
		}
	}
	return nil
}

func (i *Image) cachePreparation(key [sha256.Size]byte) error {
	if i.chained != nil {
		fixups, err := i.decodeChainedRelocations()
		if err != nil {
			return err
		}
		i.fixups, i.chained = fixups, nil
	}
	imagePreparations.put(key, imagePreparation{instructions: i.instructions, fixups: i.fixups, binds: i.binds, rebases: i.rebases, symtab: i.file.Symtab, dysymtab: i.file.Dysymtab})
	return nil
}

func (i *Image) removePointerAuthentication() error {
	var ranges [][2]uint64
	for _, section := range i.file.Sections {
		if !section.Flags.IsPureInstructions() && !section.Flags.IsSomeInstructions() {
			continue
		}
		start := uint64(section.Offset)
		end, overflow := machoutil.Add(start, section.Size)
		if overflow || end > uint64(len(i.data)) {
			return fmt.Errorf("instruction section %s exceeds %s", section.Name, i.name)
		}
		ranges = append(ranges, [2]uint64{start, end})
	}
	for _, region := range ranges {
		for offset := region[0]; offset+4 <= region[1]; offset += 4 {
			instruction := binary.LittleEndian.Uint32(i.data[offset:])
			replacement := WithoutPointerAuthentication(instruction)
			if replacement == instruction {
				continue
			}
			i.writeInstruction(offset, replacement)
		}
	}
	return nil
}

// WithoutPointerAuthentication rewrites ARM64e authentication operations for a
// VM with canonical, unsigned pointers. Other instructions are unchanged.
func WithoutPointerAuthentication(instruction uint32) uint32 {
	const nop = uint32(0xd503201f)
	var replacement uint32
	switch instruction & 0xfffffc00 {
	case 0xd71f0800, 0xd71f0c00, 0xd61f0800, 0xd61f0c00:
		replacement = 0xd61f0000 | (instruction & 0x3e0) // br xN
	case 0xd73f0800, 0xd73f0c00, 0xd63f0800, 0xd63f0c00:
		replacement = 0xd63f0000 | (instruction & 0x3e0) // blr xN
	case 0xdac10000, 0xdac10400, 0xdac10800, 0xdac10c00,
		0xdac11000, 0xdac11400, 0xdac11800, 0xdac11c00:
		replacement = nop
	default:
		switch instruction {
		case 0xd65f0bff, 0xd65f0fff:
			replacement = 0xd65f03c0 // ret
		case 0xd503211f, 0xd503215f, 0xd503219f, 0xd50321df,
			0xd503233f, 0xd503237f, 0xd50323bf, 0xd50323ff,
			0xd50320ff:
			replacement = nop
		default:
			if isAuthenticationRegisterOpcode(instruction & 0xffffffe0) {
				replacement = nop
			}
		}
	}
	if replacement == 0 {
		return instruction
	}
	return replacement
}

func isAuthenticationRegisterOpcode(opcode uint32) bool {
	return opcode >= 0xdac123e0 && opcode <= 0xdac147e0 && (opcode-0xdac123e0)%0x400 == 0
}

// ARM64Slice selects the arm64e image without parsing the other architectures.
// The returned view aliases input and must not be modified by the caller.
func ARM64Slice(input []byte) ([]byte, error) {
	offset, size, err := ARM64Range(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		return nil, err
	}
	return input[offset : offset+size], nil
}

func (i *Image) Export(name string, loadBase uint64) (uint64, error) {
	return machoutil.SymbolAddress(i.file, i.name, name, i.base, loadBase)
}

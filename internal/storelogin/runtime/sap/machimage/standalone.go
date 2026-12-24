package machimage

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/blacktop/go-macho"
	"github.com/blacktop/go-macho/pkg/fixupchains"
	"github.com/blacktop/go-macho/types"

	"github.com/majd/hermes/internal/machoutil"
)

// Open copies and prepares a standalone ARM64 Mach-O image.
func Open(name string, input []byte) (*Image, error) {
	data, err := ARM64Slice(input)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	data = bytes.Clone(data)
	file, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("open %s Mach-O: %w", name, err)
	}
	if file.CPU != types.CPUArm64 {
		return nil, fmt.Errorf("open %s: expected arm64 Mach-O, found %s", name, file.CPU)
	}
	image := &Image{name: name, data: data, file: file, base: file.GetBaseAddress(), standalone: true}
	image.segments = file.Segments()
	if err := machoutil.ValidateSegments(name, uint64(len(data)), image.segments); err != nil {
		return nil, err
	}
	image.arm64Shims = normalizeARM64eSections(image.file, image.data)
	if err := image.prepareStandaloneRelocations(); err != nil {
		return nil, err
	}
	return image, nil
}

func (i *Image) prepareStandaloneRelocations() error {
	fixups, err := i.file.DyldChainedFixups()
	if err == nil && fixups != nil {
		i.standaloneFixups, err = fixups.Parse()
	}
	if err == nil && i.standaloneFixups != nil {
		return nil
	}
	i.standaloneFixups = nil
	i.binds, err = i.file.GetBindInfo()
	if err != nil && !strings.Contains(err.Error(), "LC_DYLD_INFO") {
		return fmt.Errorf("read %s bindings: %w", i.name, err)
	}
	i.rebases, err = i.file.GetRebaseInfo()
	if err != nil && !strings.Contains(err.Error(), "LC_DYLD_INFO") {
		return fmt.Errorf("read %s rebases: %w", i.name, err)
	}
	i.threaded, i.ordinals, err = i.threadedStarts()
	if err != nil {
		return fmt.Errorf("read %s threaded bindings: %w", i.name, err)
	}
	return nil
}

func (i *Image) relocateStandalone(loadBase uint64, resolve func(string) (uint64, error)) error {
	if i.standaloneFixups != nil {
		return i.relocateStandaloneChained(loadBase, resolve)
	}
	if len(i.threaded) != 0 {
		if err := i.relocateThreaded(loadBase, resolve); err != nil {
			return err
		}
	}
	if err := i.relocateRebases(loadBase); err != nil {
		return err
	}
	return i.relocateBindings(resolve)
}

func (i *Image) relocateStandaloneChained(loadBase uint64, resolve func(string) (uint64, error)) error {
	for index := range i.standaloneFixups.Starts {
		start := &i.standaloneFixups.Starts[index]
		i.standaloneFixups.PointerFormat = start.PointerFormat
		for _, fixup := range start.Fixups {
			offset := fixup.Offset()
			if offset > uint64(len(i.data))-pointerSize {
				return fmt.Errorf("chained fixup at %#x exceeds %s", offset, i.name)
			}
			value, err := i.standaloneChainedValue(fixup.Raw(), loadBase, resolve)
			if err != nil {
				return err
			}
			if err := i.putPointer(offset, value); err != nil {
				return err
			}
		}
	}
	return nil
}

func (i *Image) standaloneChainedValue(raw, loadBase uint64, resolve func(string) (uint64, error)) (uint64, error) {
	if imported, addend, ok := i.standaloneFixups.IsBind(raw); ok {
		address, err := resolve(imported.Name)
		if err != nil {
			return 0, fmt.Errorf("resolve %s for %s: %w", imported.Name, i.name, err)
		}
		value, err := machoutil.AddSigned(address, int64(imported.Addend())+addend)
		if err != nil {
			return 0, fmt.Errorf("apply addend for %s in %s: %w", imported.Name, i.name, err)
		}
		return value, nil
	}
	target, ok := chainedRebaseOffset(i.standaloneFixups, raw, i.base)
	if !ok {
		return 0, fmt.Errorf("unsupported chained fixup in %s", i.name)
	}
	value, overflow := machoutil.Add(loadBase, target)
	if overflow {
		return 0, fmt.Errorf("chained rebase overflows in %s", i.name)
	}
	return value, nil
}

func chainedRebaseOffset(fixups *fixupchains.DyldChainedFixups, raw, preferredBase uint64) (uint64, bool) {
	switch fixups.PointerFormat {
	case fixupchains.DYLD_CHAINED_PTR_ARM64E,
		fixupchains.DYLD_CHAINED_PTR_ARM64E_USERLAND,
		fixupchains.DYLD_CHAINED_PTR_ARM64E_USERLAND24:
		if fixupchains.DcpArm64eIsBind(raw) {
			return 0, false
		}
		if fixupchains.DcpArm64eIsAuth(raw) {
			return raw & 0xffff_ffff, true
		}
		target := raw & ((uint64(1) << 43) - 1)
		target |= ((raw >> 43) & 0xff) << 56
		if fixups.PointerFormat == fixupchains.DYLD_CHAINED_PTR_ARM64E {
			if target < preferredBase {
				return 0, false
			}
			target -= preferredBase
		}
		return target, true
	case fixupchains.DYLD_CHAINED_PTR_64_OFFSET:
		if raw>>63 != 0 {
			return 0, false
		}
		return raw & ((uint64(1) << 36) - 1), true
	default:
		return fixups.IsRebase(raw, preferredBase)
	}
}

func (i *Image) loadContiguous(memory Memory) error {
	span, err := i.loadSpan()
	if err != nil {
		return err
	}
	if err := memory.MemMap(i.loadedBase, span); err != nil {
		return fmt.Errorf("map %s: %w", i.name, err)
	}
	return i.writeSegments(memory)
}

func (i *Image) loadSpan() (uint64, error) {
	var span uint64
	for _, item := range i.segments {
		if item.Name == "__PAGEZERO" || item.Memsz == 0 {
			continue
		}
		if item.Addr < i.base {
			return 0, fmt.Errorf("segment %s in %s precedes image base", item.Name, i.name)
		}
		end, overflow := machoutil.Add(item.Addr-i.base, item.Memsz)
		if overflow || end > maxImageSpan {
			return 0, fmt.Errorf("segment %s makes %s too large", item.Name, i.name)
		}
		span = max(span, end)
	}
	span = machoutil.Align(span, pageSize)
	if span == 0 {
		return 0, fmt.Errorf("%s has no loadable segments", i.name)
	}
	if _, overflow := machoutil.Add(i.loadedBase, span); overflow {
		return 0, fmt.Errorf("load range for %s overflows", i.name)
	}
	return span, nil
}

func normalizeARM64eSections(file *macho.File, data []byte) map[uint64]uint32 {
	shims := make(map[uint64]uint32)
	for _, section := range file.Sections {
		if !standaloneCodeSection(section.Name) {
			continue
		}
		end, overflow := machoutil.Add(uint64(section.Offset), section.Size)
		if overflow || end > uint64(len(data)) {
			continue
		}
		code := data[section.Offset:end]
		for offset := 0; offset+4 <= len(code); offset += 4 {
			instruction := binary.LittleEndian.Uint32(code[offset : offset+4])
			replacement, preserve := normalizedARM64Instruction(instruction)
			if preserve {
				shims[section.Addr+uint64(offset)] = instruction
			}
			if replacement != instruction {
				binary.LittleEndian.PutUint32(code[offset:offset+4], replacement)
			}
		}
	}
	return shims
}

func standaloneCodeSection(name string) bool {
	switch name {
	case "__text", "__stubs", "__auth_stubs", "__objc_stubs", "__stub_helper":
		return true
	default:
		return false
	}
}

func normalizedARM64Instruction(instruction uint32) (uint32, bool) {
	const nop, str, ret = uint32(0xd503201f), uint32(0x39000000), uint32(0xd65f03c0)
	masked := instruction & 0xfffffc00
	switch {
	case instruction&0xffe08000 == 0xce000000, instruction&0x3f208c00 == 0x38208000:
		return nop, true
	case instruction&0x3fa07c00 == 0x08a07c00:
		return str | instruction>>30<<30 | instruction&0x3ff, false
	case authenticatedNoop(instruction, masked):
		return nop, false
	case instruction == 0xd65f0bff || instruction == 0xd65f0fff:
		return ret, false
	case masked == 0xd73f0800 || masked == 0xd73f0c00 || masked == 0xd63f0800 || masked == 0xd63f0c00:
		return 0xd63f0000 | instruction>>5&0x1f<<5, false
	case masked == 0xd71f0800 || masked == 0xd71f0c00 || masked == 0xd61f0800 || masked == 0xd61f0c00:
		return 0xd61f0000 | instruction>>5&0x1f<<5, false
	default:
		return instruction, false
	}
}

func authenticatedNoop(instruction, masked uint32) bool {
	if instruction == 0xd503233f || instruction == 0xd50323bf || instruction == 0xd503237f || instruction == 0xd50323ff {
		return true
	}
	return masked >= 0xdac10000 && masked <= 0xdac14400 && (masked-0xdac10000)%0x400 == 0
}

// ARM64InstructionShims returns unsupported instructions replaced by Open.
func (i *Image) ARM64InstructionShims(loadBase uint64) map[uint64]uint32 {
	if i == nil || len(i.arm64Shims) == 0 {
		return nil
	}
	shims := make(map[uint64]uint32, len(i.arm64Shims))
	for address, instruction := range i.arm64Shims {
		shims[loadBase+address-i.base] = instruction
	}
	return shims
}

// NormalizeSharedCacheDataPointers strips pointer-authentication metadata.
func (i *Image) NormalizeSharedCacheDataPointers() int {
	if i == nil {
		return 0
	}
	const payloadMask = uint64(0x0000_01ff_ffff_ffff)
	count := 0
	for _, item := range i.segments {
		if item.Name == "__TEXT" || item.Name == "__LINKEDIT" || item.Filesz < pointerSize {
			continue
		}
		for offset, end := item.Offset, item.Offset+item.Filesz; offset+pointerSize <= end; offset += pointerSize {
			raw := i.pointerAt(offset)
			target := raw & payloadMask
			if raw == target || target < 0x0000_0001_8000_0000 || target >= 0x0000_0002_2000_0000 {
				continue
			}
			if err := i.putPointer(offset, target); err == nil {
				count++
			}
		}
	}
	return count
}

// Entry returns the relocated LC_MAIN entry point.
func (i *Image) Entry(loadBase uint64) (uint64, error) {
	for _, command := range i.file.Loads {
		entry, ok := command.(*macho.EntryPoint)
		if !ok {
			continue
		}
		address, overflow := machoutil.Add(loadBase, entry.EntryOffset)
		if overflow {
			return 0, fmt.Errorf("entry point address overflows in %s", i.name)
		}
		return address, nil
	}
	return 0, fmt.Errorf("%s has no LC_MAIN entry point", i.name)
}

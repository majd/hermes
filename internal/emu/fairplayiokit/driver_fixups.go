package fairplayiokit

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"

	"github.com/blacktop/go-macho"
	"github.com/blacktop/go-macho/pkg/fixupchains"
	"github.com/blacktop/go-macho/types"
)

func prelinkedImageRanges(file *macho.File, pages []fairPlayPage) ([]imageRange, error) {
	var (
		ranges = make([]imageRange, 0, len(file.Segments())+len(pages))
		total  uint64
	)
	for _, segment := range file.Segments() {
		if segment.Memsz == 0 {
			continue
		}
		end, overflow := add(segment.Addr, segment.Memsz)
		if overflow {
			return nil, fmt.Errorf("FairPlayIOKit segment %s overflows", segment.Name)
		}
		end, overflow = align(end, driverPageSize)
		if overflow {
			return nil, fmt.Errorf("FairPlayIOKit segment %s overflows", segment.Name)
		}
		ranges = append(ranges, imageRange{start: segment.Addr &^ (driverPageSize - 1), end: end})
	}
	for _, page := range pages {
		end, overflow := add(page.address, uint64(len(page.data)))
		if overflow || page.address%driverPageSize != 0 || end%driverPageSize != 0 {
			return nil, fmt.Errorf("invalid FairPlay kernelcache page at %#x", page.address)
		}
		ranges = append(ranges, imageRange{start: page.address, end: end})
	}
	sort.Slice(ranges, func(left, right int) bool { return ranges[left].start < ranges[right].start })
	merged := ranges[:0]
	for _, current := range ranges {
		if len(merged) != 0 && current.start <= merged[len(merged)-1].end {
			merged[len(merged)-1].end = max(merged[len(merged)-1].end, current.end)
			continue
		}
		merged = append(merged, current)
	}
	for _, memory := range merged {
		size := memory.end - memory.start
		if size > maximumImageSize-total {
			return nil, errors.New("invalid FairPlayIOKit prelinked image size")
		}
		total += size
	}
	if total == 0 {
		return nil, errors.New("invalid FairPlayIOKit prelinked image size")
	}
	return merged, nil
}

func applyIndirectSymbols(file *macho.File, runtime *emulatedRuntime, image []byte) error {
	if file.Dysymtab == nil {
		return errors.New("prelinked FairPlayIOKit image has no dynamic symbol table")
	}
	for _, section := range file.Sections {
		if !section.Flags.IsNonLazySymbolPointers() && !section.Flags.IsLazySymbolPointers() {
			continue
		}
		if section.Size%8 != 0 {
			return fmt.Errorf("FairPlayIOKit pointer section %s has invalid size", section.Name)
		}
		count := section.Size / 8
		for index := range count {
			indirectIndex := uint64(section.Reserved1) + index
			if indirectIndex >= uint64(len(file.Dysymtab.IndirectSyms)) {
				return fmt.Errorf("FairPlayIOKit pointer section %s exceeds indirect symbols", section.Name)
			}
			symbolIndex := file.Dysymtab.IndirectSyms[indirectIndex]
			if symbolIndex&(types.INDIRECT_SYMBOL_LOCAL|types.INDIRECT_SYMBOL_ABS) != 0 {
				continue
			}
			if symbolIndex >= uint32(len(file.Symtab.Syms)) {
				return fmt.Errorf("FairPlayIOKit pointer section %s has invalid symbol", section.Name)
			}
			address, err := runtime.bind(file.Symtab.Syms[symbolIndex].Name)
			if err != nil {
				return err
			}
			fileOffset := uint64(section.Offset) + index*8
			if fileOffset > uint64(len(image)) || uint64(len(image))-fileOffset < 8 {
				return fmt.Errorf("FairPlayIOKit pointer section %s exceeds image", section.Name)
			}
			binary.LittleEndian.PutUint64(image[fileOffset:fileOffset+8], address)
		}
	}
	return nil
}

func patchPrelinkedBranches(code []byte, address uint64, file *macho.File, runtime *emulatedRuntime, externalSymbols map[uint64]string) error {
	const (
		branchMask   = uint32(0x7c00_0000)
		branchOpcode = uint32(0x1400_0000)
	)
	for offset := 0; offset+4 <= len(code); offset += 4 {
		instruction := binary.LittleEndian.Uint32(code[offset : offset+4])
		if instruction&branchMask != branchOpcode {
			continue
		}
		delta := int64(instruction&0x03ff_ffff) << 2
		if delta&(1<<27) != 0 {
			delta -= 1 << 28
		}
		pc := address + uint64(offset)
		target, ok := addPCRelative(pc, delta)
		if !ok || imageContainsAddress(file, target) {
			continue
		}
		name, ok := externalSymbols[target]
		if !ok {
			continue
		}
		stub, err := runtime.bind(name)
		if err != nil {
			return fmt.Errorf("bind FairPlayIOKit branch %s: %w", name, err)
		}
		newDelta := int64(stub - pc)
		if stub < pc {
			newDelta = -int64(pc - stub)
		}
		if newDelta%4 != 0 || newDelta < -(1<<27) || newDelta >= 1<<27 {
			return fmt.Errorf("FairPlayIOKit branch stub %s is out of range", name)
		}
		instruction = instruction&0xfc00_0000 | uint32(newDelta>>2)&0x03ff_ffff
		binary.LittleEndian.PutUint32(code[offset:offset+4], instruction)
	}
	return nil
}

func addPCRelative(pc uint64, delta int64) (uint64, bool) {
	if delta >= 0 {
		value, overflow := add(pc, uint64(delta))
		return value, !overflow
	}
	amount := uint64(-(delta + 1)) + 1
	if amount > pc {
		return 0, false
	}
	return pc - amount, true
}

func patchUnsupportedInstructions(code []byte, address uint64) map[uint64]uint32 {
	const (
		nop        = uint32(0xd503_201f)
		eor3Mask   = uint32(0xffe0_8000)
		eor3Opcode = uint32(0xce00_0000)
	)
	patched := make(map[uint64]uint32)
	for offset := 0; offset+4 <= len(code); offset += 4 {
		instruction := binary.LittleEndian.Uint32(code[offset : offset+4])
		if instruction&eor3Mask != eor3Opcode {
			continue
		}
		patched[address+uint64(offset)] = instruction
		binary.LittleEndian.PutUint32(code[offset:offset+4], nop)
	}
	return patched
}

func normalizeARM64eCode(code []byte) {
	const (
		nop   = uint32(0xd503201f)
		ret   = uint32(0xd65f03c0)
		br    = uint32(0xd61f0000)
		blr   = uint32(0xd63f0000)
		mask2 = uint32(0xfffffc00)
	)
	for offset := 0; offset+4 <= len(code); offset += 4 {
		instruction := binary.LittleEndian.Uint32(code[offset : offset+4])
		replacement := instruction
		switch {
		case instruction == 0xd503237f, // PACIBSP
			instruction == 0xd50323ff,       // AUTIBSP
			instruction&mask2 == 0xdac10000, // PACIA
			instruction&mask2 == 0xdac10800, // PACDA
			instruction&mask2 == 0xdac11800, // AUTDA
			instruction&mask2 == 0xdac14400: // XPACD
			replacement = nop
		case instruction == 0xd65f0fff: // RETAB
			replacement = ret
		case instruction&mask2 == 0xd73f0800, // BLRAA
			instruction&mask2 == 0xd63f0800: // BLRAAZ
			replacement = blr | (((instruction >> 5) & 0x1f) << 5)
		case instruction&mask2 == 0xd71f0800: // BRAA
			replacement = br | (((instruction >> 5) & 0x1f) << 5)
		}
		if replacement != instruction {
			binary.LittleEndian.PutUint32(code[offset:offset+4], replacement)
		}
	}
}

func applyArm64eKernelFixups(file *macho.File, runtime *emulatedRuntime, data, image []byte, fixups *fixupchains.DyldChainedFixups) error {
	for _, start := range fixups.Starts {
		if len(start.PageStarts) == 0 {
			continue
		}
		if start.PointerFormat != fixupchains.DYLD_CHAINED_PTR_ARM64E_KERNEL {
			return fmt.Errorf("unsupported FairPlayIOKit chained pointer format %s", start.PointerFormat)
		}
		for pageIndex, pageStart := range start.PageStarts {
			if pageStart == fixupchains.DYLD_CHAINED_PTR_START_NONE {
				continue
			}
			if pageStart&fixupchains.DYLD_CHAINED_PTR_START_MULTI != 0 {
				return errors.New("FairPlayIOKit multi-start fixup chains are unsupported")
			}
			fileOffset := start.SegmentOffset + uint64(pageIndex)*uint64(start.PageSize) + uint64(pageStart)
			for {
				if fileOffset > uint64(len(data))-8 {
					return errors.New("FairPlayIOKit fixup chain exceeds file")
				}
				raw := binary.LittleEndian.Uint64(data[fileOffset : fileOffset+8])
				location, err := fileOffsetToVM(file, fileOffset)
				if err != nil {
					return err
				}
				if location > uint64(len(image))-8 {
					return errors.New("FairPlayIOKit fixup exceeds image")
				}
				value, err := resolveArm64eKernelFixup(runtime, fixups, raw)
				if err != nil {
					return fmt.Errorf("resolve FairPlayIOKit fixup at %#x: %w", fileOffset, err)
				}
				binary.LittleEndian.PutUint64(image[location:location+8], value)
				next := fixupchains.DcpArm64eNext(raw)
				if next == 0 {
					break
				}
				fileOffset += next * 4
			}
		}
	}
	return nil
}

func resolveArm64eKernelFixup(runtime *emulatedRuntime, fixups *fixupchains.DyldChainedFixups, raw uint64) (uint64, error) {
	if fixupchains.DcpArm64eIsBind(raw) {
		ordinal := raw & 0xffff
		if ordinal >= uint64(len(fixups.Imports)) {
			return 0, errors.New("bind ordinal exceeds imports")
		}
		item := fixups.Imports[ordinal]
		value, err := runtime.bind(item.Name)
		if err != nil {
			return 0, err
		}
		addend := int64(item.Addend())
		if !fixupchains.DcpArm64eIsAuth(raw) {
			pointerAddend := int64((raw >> 32) & 0x7ffff)
			if pointerAddend&0x40000 != 0 {
				pointerAddend |= ^int64(0x7ffff)
			}
			addend += pointerAddend
		}
		return addSigned(value, addend)
	}
	var target uint64
	if fixupchains.DcpArm64eIsAuth(raw) {
		target = raw & 0xffffffff
	} else {
		target = raw & ((uint64(1) << 43) - 1)
		high8 := (raw >> 43) & 0xff
		if high8 != 0 {
			target |= high8 << 56
		}
	}
	value, overflow := add(imageBase, target)
	if overflow {
		return 0, errors.New("rebase overflows")
	}
	return value, nil
}

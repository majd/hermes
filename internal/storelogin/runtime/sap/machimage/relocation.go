package machimage

import (
	"fmt"

	"github.com/blacktop/go-macho/pkg/fixupchains"
	"github.com/blacktop/go-macho/types"

	"github.com/majd/hermes/internal/machoutil"
)

func (i *Image) Relocate(loadBase uint64, resolve func(string) (uint64, error)) error {
	if i.relocated {
		return fmt.Errorf("%s is already relocated", i.name)
	}
	if i.standalone {
		if err := i.relocateStandalone(loadBase, resolve); err != nil {
			return err
		}
		i.relocated = true
		i.loadedBase = loadBase
		return nil
	}
	if len(i.threaded) != 0 {
		if err := i.relocateThreaded(loadBase, resolve); err != nil {
			return err
		}
	}
	if err := i.relocateRebases(loadBase); err != nil {
		return err
	}
	if err := i.relocateBindings(resolve); err != nil {
		return err
	}
	if err := i.relocateChained(loadBase, resolve); err != nil {
		return err
	}
	i.relocated = true
	i.loadedBase = loadBase
	return nil
}

func (i *Image) relocateRebases(loadBase uint64) error {
	for _, relocation := range i.rebases {
		if relocation.Type != types.REBASE_TYPE_POINTER {
			return fmt.Errorf("%s uses unsupported rebase type %d", i.name, relocation.Type)
		}
		if relocation.Value < i.base {
			return fmt.Errorf("%s contains a rebase below its image base", i.name)
		}
		offset, err := machoutil.SegmentFileOffset(i.name, uint64(len(i.data)), i.segments, relocation.Segment, relocation.Offset, pointerSize)
		if err != nil {
			return err
		}
		address, overflow := machoutil.Add(loadBase, relocation.Value-i.base)
		if overflow {
			return fmt.Errorf("rebase address overflows in %s", i.name)
		}
		if err := i.putPointer(offset, address); err != nil {
			return err
		}
	}
	return nil
}

func (i *Image) relocateBindings(resolve func(string) (uint64, error)) error {
	for _, binding := range i.binds {
		if i.standalone && (binding.Segment == "" || len(i.threaded) != 0) {
			continue
		}
		if binding.Type != 0 && binding.Type != types.BIND_TYPE_POINTER {
			return fmt.Errorf("%s uses unsupported bind type %d for %s", i.name, binding.Type, binding.Name)
		}
		offset, err := machoutil.SegmentFileOffset(i.name, uint64(len(i.data)), i.segments, binding.Segment, binding.SegOffset, pointerSize)
		if err != nil {
			return err
		}
		address, err := resolve(binding.Name)
		if err != nil {
			return fmt.Errorf("resolve %s for %s: %w", binding.Name, i.name, err)
		}
		address, err = machoutil.AddSigned(address, binding.Addend)
		if err != nil {
			return fmt.Errorf("apply addend for %s in %s: %w", binding.Name, i.name, err)
		}
		if err := i.putPointer(offset, address); err != nil {
			return err
		}
	}
	return nil
}

// RelocateKernelCachePointers decodes authenticated pointers embedded in an
// executable extracted from a kernel collection. These are already fixed up
// for the collection and are not described by the image's standalone Mach-O
// bind/rebase streams.
func (i *Image) RelocateKernelCachePointers(loadBase, kernelBase uint64, resolve func(string) (uint64, error)) error {
	externalSymbols := i.externalSymbols()
	for _, item := range i.segments {
		if item.Name == "__TEXT" || item.Name == "__TEXT_EXEC" || item.Name == "__LINKEDIT" || item.Filesz < pointerSize {
			continue
		}
		const kernelFixupStride = uint64(4)
		start := item.Offset
		if remainder := item.Addr % kernelFixupStride; remainder != 0 {
			start += kernelFixupStride - remainder
		}
		end := item.Offset + item.Filesz
		for offset := start; offset <= end-pointerSize; offset += kernelFixupStride {
			relocated, ok, err := i.kernelCachePointer(offset, loadBase, kernelBase, externalSymbols, resolve)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if err := i.putPointer(offset, relocated); err != nil {
				return err
			}
		}
	}
	return nil
}

func (i *Image) externalSymbols() map[uint64]string {
	symbols := make(map[uint64]string)
	if i.file.Symtab != nil {
		for _, symbol := range i.file.Symtab.Syms {
			if symbol.Value != 0 && !i.containsAddress(symbol.Value) {
				symbols[symbol.Value] = symbol.Name
			}
		}
	}
	return symbols
}

func (i *Image) kernelCachePointer(offset, loadBase, kernelBase uint64, symbols map[uint64]string, resolve func(string) (uint64, error)) (uint64, bool, error) {
	pointer := fixupchains.DyldChainedPtr64KernelCacheRebase{Pointer: i.pointerAt(offset)}
	if pointer.CacheLevel() != 0 || pointer.Target() == 0 {
		return 0, false, nil
	}
	original, overflow := machoutil.Add(kernelBase, pointer.Target())
	if overflow {
		return 0, false, nil
	}
	if i.containsAddress(original) {
		relocated, overflow := machoutil.Add(loadBase, original-i.base)
		if overflow {
			return 0, false, fmt.Errorf("kernel-cache pointer at %#x overflows in %s", offset, i.name)
		}
		return relocated, true, nil
	}
	name, ok := symbols[original]
	if !ok {
		return 0, false, nil
	}
	relocated, err := resolve(name)
	if err != nil {
		return 0, false, fmt.Errorf("resolve kernel-cache pointer %s at %#x in %s: %w", name, offset, i.name, err)
	}
	return relocated, true, nil
}

func (i *Image) containsAddress(address uint64) bool {
	for _, item := range i.segments {
		if address >= item.Addr && address-item.Addr < item.Memsz {
			return true
		}
	}
	return false
}

func (i *Image) decodeChainedRelocations() ([]chainedRelocation, error) {
	if i.chained == nil {
		return nil, nil
	}
	var relocations []chainedRelocation
	for _, start := range i.chained.Starts {
		for _, fixup := range start.Fixups {
			relocation, err := i.decodeChainedRelocation(fixup)
			if err != nil {
				return nil, err
			}
			relocations = append(relocations, relocation)
		}
	}
	return relocations, nil
}

func (i *Image) decodeChainedRelocation(fixup fixupchains.Fixup) (chainedRelocation, error) {
	offset := fixup.Offset()
	if offset > uint64(len(i.data)) || pointerSize > uint64(len(i.data))-offset {
		return chainedRelocation{}, fmt.Errorf("chained fixup at %#x exceeds %s", offset, i.name)
	}
	if fixup.IsRebase() {
		target, err := i.decodeChainedRebase(fixup, offset)
		return chainedRelocation{offset: offset, target: target}, err
	}
	if !fixup.IsBind() {
		return chainedRelocation{}, fmt.Errorf("unknown chained fixup at %#x in %s", offset, i.name)
	}
	binding, ok := fixup.(fixupchains.Bind)
	if !ok {
		return chainedRelocation{}, fmt.Errorf("invalid chained bind at %#x in %s", offset, i.name)
	}
	addend := chainedBindAddend(fixup, binding)
	if ordinal := binding.Ordinal(); ordinal < uint64(len(i.chained.Imports)) {
		addend += int64(i.chained.Imports[ordinal].Addend())
	}
	return chainedRelocation{offset: offset, isBind: true, symbol: binding.Name(), addend: addend}, nil
}

func (i *Image) decodeChainedRebase(fixup fixupchains.Fixup, offset uint64) (uint64, error) {
	switch rebase := fixup.(type) {
	case fixupchains.DyldChainedPtr64RebaseOffset:
		return rebase.UnpackedTarget(), nil
	case fixupchains.DyldChainedPtrArm64eRebase:
		if i.chained.PointerFormat != fixupchains.DYLD_CHAINED_PTR_ARM64E {
			return rebase.Target(), nil
		}
		absolute := rebase.UnpackTarget() & 0x00ffffffffffffff
		if absolute < i.base {
			return 0, fmt.Errorf("chained rebase at %#x precedes the base of %s", offset, i.name)
		}
		return absolute - i.base, nil
	case fixupchains.DyldChainedPtrArm64eAuthRebase:
		return rebase.Target(), nil
	default:
		target, err := i.chained.Rebase(offset, i.base)
		if err != nil {
			return 0, fmt.Errorf("decode chained rebase at %#x in %s: %w", offset, i.name, err)
		}
		return target, nil
	}
}

func chainedBindAddend(fixup fixupchains.Fixup, binding fixupchains.Bind) int64 {
	switch arm64e := fixup.(type) {
	case fixupchains.DyldChainedPtrArm64eBind:
		return arm64e.SignExtendedAddend()
	case fixupchains.DyldChainedPtrArm64eBind24:
		return arm64e.SignExtendedAddend()
	default:
		return int64(binding.Addend())
	}
}

func (i *Image) relocateChained(loadBase uint64, resolve func(string) (uint64, error)) error {
	relocations := i.fixups
	if i.chained != nil {
		var err error
		relocations, err = i.decodeChainedRelocations()
		if err != nil {
			return err
		}
	}
	for _, relocation := range relocations {
		var address uint64
		if relocation.isBind {
			value, err := resolve(relocation.symbol)
			if err != nil {
				return fmt.Errorf("resolve %s for %s: %w", relocation.symbol, i.name, err)
			}
			address, err = machoutil.AddSigned(value, relocation.addend)
			if err != nil {
				return fmt.Errorf("apply chained addend for %s in %s: %w", relocation.symbol, i.name, err)
			}
		} else {
			var overflow bool
			address, overflow = machoutil.Add(loadBase, relocation.target)
			if overflow {
				return fmt.Errorf("chained rebase at %#x with target %#x overflows in %s", relocation.offset, relocation.target, i.name)
			}
		}
		if err := i.putPointer(relocation.offset, address); err != nil {
			return err
		}
	}
	return nil
}

// PreparePrelinked prepares an image extracted from a dyld shared cache. Such
// images have already had their cache slide information applied, so they must
// remain at their preferred addresses. external maps cache symbol addresses to
// the import names implemented by the emulator.
func (i *Image) PreparePrelinked(external map[uint64]string, resolve func(string) (uint64, error)) error {
	if i.relocated {
		return fmt.Errorf("%s is already relocated", i.name)
	}
	patched := make(map[uint64]uint64, len(external))
	for address, name := range external {
		value, err := resolve(name)
		if err != nil {
			return fmt.Errorf("resolve %s for %s: %w", name, i.name, err)
		}
		patched[address] = value
	}
	if len(patched) == 0 {
		i.relocated = true
		i.loadedBase = i.base
		return nil
	}
	for _, item := range i.segments {
		if item.Name == "__TEXT" || item.Name == "__LINKEDIT" || item.Filesz < pointerSize {
			continue
		}
		start := item.Offset
		if remainder := item.Addr % pointerSize; remainder != 0 {
			start += pointerSize - remainder
		}
		end := item.Offset + item.Filesz
		for offset := start; offset <= end-pointerSize; offset += pointerSize {
			current := i.pointerAt(offset)
			value, ok := patched[current]
			if !ok {
				continue
			}
			if err := i.putPointer(offset, value); err != nil {
				return err
			}
		}
	}
	i.relocated = true
	i.loadedBase = i.base
	return nil
}

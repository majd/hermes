// Package profilegen bootstraps Store metadata from retrieved Apple images.
package profilegen

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"github.com/blacktop/go-macho"
	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

const (
	amsImage  = pins.AppleMediaServicesImage
	authImage = pins.AuthenticationPlugin
)

type source struct {
	ctx           context.Context
	cache         *assets.StoreCache
	pages         map[uint64][]byte
	images        map[string]*macho.File
	exports       map[string]uint64
	symbols       map[uint64]string
	symbolsLoaded map[string]bool
	code          [][2]uint64
	target        [][2]uint64
	selectorBase  uint64
	classes       map[uint64]*profileformat.Class
}

func newSource(ctx context.Context, cache *assets.StoreCache) (*source, error) {
	s := &source{ctx: ctx, cache: cache, pages: map[uint64][]byte{}, images: map[string]*macho.File{}, exports: map[string]uint64{}, symbols: map[uint64]string{}, symbolsLoaded: map[string]bool{}, classes: map[uint64]*profileformat.Class{}}
	if e := s.loadImage(pins.AppleMediaServicesImage); e != nil {
		s.close()
		return nil, fmt.Errorf("load bootstrap metadata: %w", e)
	}
	if e := s.loadImage(pins.AuthenticationPlugin); e != nil {
		s.close()
		return nil, fmt.Errorf("load bootstrap metadata: %w", e)
	}
	objc := s.images[pins.ObjectiveCLibraryPath]
	if objc == nil {
		return nil, fmt.Errorf("libobjc is not a Store dependency")
	}
	for _, sec := range objc.Sections {
		if sec.Name == "__objc_opt_ro" {
			s.selectorBase = sec.Addr + s.u64(sec.Addr+40)
		}
	}
	sort.Slice(s.code, func(i, j int) bool { return s.code[i][0] < s.code[j][0] })
	sort.Slice(s.target, func(i, j int) bool { return s.target[i][0] < s.target[j][0] })
	return s, nil
}
func (s *source) close() {
	for _, f := range s.images {
		_ = f.Close()
	}
}
func (s *source) loadImage(name string) error {
	if _, ok := s.images[name]; ok {
		return nil
	}
	if e := s.ctx.Err(); e != nil {
		return fmt.Errorf("load bootstrap metadata: %w", e)
	}
	f, e := s.cache.OpenImage(name)
	if e != nil {
		return fmt.Errorf("load %s: %w", name, e)
	}
	s.images[name] = f
	if err := s.indexImage(name, f); err != nil {
		return err
	}
	weak, delayed := dependencyKinds(f)
	return s.loadDependencies(name, f.ImportedLibraries(), weak, delayed)
}

func (s *source) indexImage(name string, file *macho.File) error {
	exports, err := file.DyldExports()
	if err != nil && file.DyldExportsTrie() != nil {
		return fmt.Errorf("load bootstrap metadata: %w", err)
	}
	for _, v := range exports {
		if v.Address != 0 && !v.Flags.ReExport() {
			s.exports[v.Name] = v.Address
			s.symbols[v.Address] = strings.TrimPrefix(v.Name, "_")
		}
	}
	for _, sec := range file.Sections {
		if sec.Flags.IsPureInstructions() || sec.Flags.IsSomeInstructions() {
			s.code = append(s.code, [2]uint64{sec.Addr, sec.Addr + sec.Size})
		}
	}
	if name == amsImage || name == authImage {
		for _, seg := range file.Segments() {
			if seg.Name != "__LINKEDIT" {
				s.target = append(s.target, [2]uint64{seg.Addr, seg.Addr + seg.Memsz})
			}
		}
	}
	return nil
}

func dependencyKinds(file *macho.File) (map[string]bool, map[string]bool) {
	weak := map[string]bool{}
	delayed := map[string]bool{}
	for _, load := range file.Loads {
		switch d := load.(type) {
		case *macho.WeakDylib:
			weak[d.Name] = true
		case *macho.LoadDylib:
			if uint32(d.Flags)&8 != 0 {
				delayed[d.Name] = true
			}
			if uint32(d.Flags)&1 != 0 {
				weak[d.Name] = true
			}
		}
	}
	return weak, delayed
}

func (s *source) loadDependencies(name string, dependencies []string, weak, delayed map[string]bool) error {
	for _, dep := range dependencies {
		if delayed[dep] {
			continue
		}
		if weak[dep] {
			images, err := s.cache.Images()
			if err != nil {
				return fmt.Errorf("load bootstrap metadata: %w", err)
			}
			if _, ok := images[dep]; !ok {
				continue
			}
		}
		if err := s.loadImage(dep); err != nil {
			return fmt.Errorf("dependency of %s: %w", name, err)
		}
	}
	return nil
}
func (s *source) read(address, size uint64) []byte {
	if size > 64<<20 {
		panic("bootstrap read exceeds size limit")
	}
	data := make([]byte, size)
	for offset := uint64(0); offset < size; {
		addr := address + offset
		base := addr &^ 4095
		p, ok := s.pages[base]
		if !ok {
			var e error
			p, e = s.cache.Page(base)
			if e != nil {
				panic(e)
			}
			s.pages[base] = p
		}
		n := min(size-offset, 4096-(addr&4095))
		copy(data[offset:offset+n], p[addr&4095:(addr&4095)+n])
		offset += n
	}
	return data
}
func (s *source) u64(a uint64) uint64 { return binary.LittleEndian.Uint64(s.read(a, 8)) }
func (s *source) u32(a uint64) uint32 { return binary.LittleEndian.Uint32(s.read(a, 4)) }
func (s *source) cstring(a uint64) string {
	if a == 0 {
		return ""
	}
	var out []byte
	for len(out) < 1<<20 {
		n := uint64(4096) - (a & 4095)
		p := s.read(a, n)
		if before, _, ok := bytes.Cut(p, []byte{0}); ok {
			return string(append(out, before...))
		}
		out = append(out, p...)
		a += n
	}
	panic("unterminated bootstrap string")
}
func inside(a uint64, regions [][2]uint64) bool {
	i := sort.Search(len(regions), func(i int) bool { return regions[i][0] > a }) - 1
	return i >= 0 && a < regions[i][1]
}
func (s *source) imageNames() []string {
	names := make([]string, 0, len(s.images))
	for name := range s.images {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *source) importedTargets(image string, names map[string]string) map[uint64]string {
	result := map[uint64]string{}
	file := s.images[image]
	if file == nil || file.Symtab == nil || file.Dysymtab == nil {
		return result
	}
	for _, section := range file.Sections {
		if section.Name != "__got" && section.Name != "__auth_got" && section.Name != "__lazy_load_got" {
			continue
		}
		for index := uint64(0); index < section.Size/8; index++ {
			indirect := uint64(section.Reserved1) + index
			if indirect >= uint64(len(file.Dysymtab.IndirectSyms)) {
				continue
			}
			symbolIndex := file.Dysymtab.IndirectSyms[indirect]
			if symbolIndex >= uint32(len(file.Symtab.Syms)) {
				continue
			}
			runtimeName := matchingBindingName(file.Symtab.Syms[symbolIndex].Name, names)
			target := s.u64(section.Addr + index*8)
			if runtimeName != "" && target != 0 {
				result[target] = runtimeName
			}
		}
	}
	return result
}

func (s *source) referencedTargets(image string, names map[string]string) map[uint64]string {
	result := map[uint64]string{}
	seen := map[uint64]bool{}
	for _, section := range s.images[image].Sections {
		if section.Flags.IsPureInstructions() || section.Flags.IsSomeInstructions() || section.Name == "__cstring" {
			continue
		}
		start := section.Addr + (8-section.Addr%8)%8
		for address := start; address+8 <= section.Addr+section.Size; address += 8 {
			target, ok := s.tryU64(address)
			if !ok || target == 0 || seen[target] || !s.cache.Contains(target, 1) {
				continue
			}
			seen[target] = true
			if name := matchingBindingName(s.symbol(target), names); name != "" {
				result[target] = name
			}
		}
	}
	return result
}

func (s *source) importedSlots(image string, names map[string]string) map[uint64]string {
	result := map[uint64]string{}
	file := s.images[image]
	if file == nil || file.Symtab == nil || file.Dysymtab == nil {
		return result
	}
	for _, section := range file.Sections {
		if section.Name != "__got" && section.Name != "__auth_got" && section.Name != "__lazy_load_got" {
			continue
		}
		for index := uint64(0); index < section.Size/8; index++ {
			indirect := uint64(section.Reserved1) + index
			if indirect >= uint64(len(file.Dysymtab.IndirectSyms)) {
				continue
			}
			symbolIndex := file.Dysymtab.IndirectSyms[indirect]
			if symbolIndex >= uint32(len(file.Symtab.Syms)) {
				continue
			}
			if name := matchingBindingName(file.Symtab.Syms[symbolIndex].Name, names); name != "" {
				result[section.Addr+index*8] = name
			}
		}
	}
	return result
}

func (s *source) referencedSlots(image string, names map[string]string, functions map[uint64]string) map[uint64]string {
	targets := make(map[uint64]string, len(names))
	for symbol, runtimeName := range names {
		if address := s.exports[symbol]; address != 0 {
			targets[address] = runtimeName
		}
	}
	for address, name := range functions {
		if names[name] != "" {
			targets[address] = name
		}
	}
	result := map[uint64]string{}
	for _, section := range s.images[image].Sections {
		if !section.Flags.IsPureInstructions() && !section.Flags.IsSomeInstructions() {
			continue
		}
		for address := section.Addr; address+8 <= section.Addr+section.Size; address += 4 {
			instructions, ok := s.tryU64(address)
			if !ok {
				continue
			}
			first, second := uint32(instructions), uint32(instructions>>32)
			slot, ok := pointerLoadSlot(first, second, address)
			if !ok || !s.cache.Contains(slot, 8) {
				continue
			}
			target, ok := s.tryU64(slot)
			if !ok {
				continue
			}
			name := targets[target]
			if name == "" {
				name = matchingBindingName(s.symbol(target), names)
			}
			if name != "" {
				result[slot] = name
			}
		}
	}
	return result
}

func matchingBindingName(symbol string, names map[string]string) string {
	symbol = normalizedBindingName(symbol)
	for _, name := range names {
		if normalizedBindingName(name) == symbol {
			return name
		}
	}
	return ""
}

func normalizedBindingName(name string) string {
	name = strings.TrimLeft(name, "_")
	for _, prefix := range []string{"platform_", "thread_"} {
		name = strings.TrimPrefix(name, prefix)
	}
	return name
}

func (s *source) tryU64(address uint64) (uint64, bool) {
	base := address &^ 4095
	page, ok := s.pages[base]
	if !ok {
		var err error
		page, err = s.cache.Page(base)
		if err != nil {
			return 0, false
		}
		s.pages[base] = page
	}
	offset := address - base
	if offset+8 > uint64(len(page)) {
		return 0, false
	}
	return binary.LittleEndian.Uint64(page[offset:]), true
}

func pointerLoadSlot(adrpWord, offsetWord uint32, pc uint64) (uint64, bool) {
	if adrpWord&0x9f000000 != 0x90000000 {
		return 0, false
	}
	register := adrpWord & 31
	if offsetWord&0xffc00000 == 0xf9400000 && register == offsetWord>>5&31 {
		return adrp(adrpWord, pc) + uint64(offsetWord>>10&0xfff)*8, true
	}
	if offsetWord&0xff800000 != 0x91000000 || register != offsetWord>>5&31 || register != offsetWord&31 {
		return 0, false
	}
	shift := uint64(0)
	if offsetWord&(1<<22) != 0 {
		shift = 12
	}
	return adrp(adrpWord, pc) + uint64(offsetWord>>10&0xfff)<<shift, true
}

func (s *source) describe(a uint64) string {
	var best uint64
	var name string
	for address, n := range s.symbols {
		if address <= a && address > best {
			best = address
			name = n
		}
	}
	return fmt.Sprintf("%s+%#x", name, a-best)
}

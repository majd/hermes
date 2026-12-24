package profilegen

import (
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/blacktop/go-macho/types"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

type typeRequest struct{ Address, Length uint64 }
type metadataAccessor struct{ Descriptor, Address uint64 }
type globalRequest struct {
	Name    string
	Address uint64
}
type swiftRequests struct {
	Types        []typeRequest
	Accessors    []string
	Globals      []globalRequest
	Nominals     []metadataAccessor
	Conformances []uint64
}

// mangledNameLength honors the embedded relative and absolute symbolic references
// described by Swift's ABI; their payloads can contain zero bytes.
func mangledNameLength(data []byte) (int, error) {
	for i := 0; i < len(data); {
		b := data[i]
		if b == 0 {
			return i, nil
		}
		i++
		size := 0
		switch {
		case b >= 1 && b <= 0x17:
			size = 4
		case b >= 0x18 && b <= 0x1f:
			size = 8
		}
		if size > len(data)-i {
			return 0, fmt.Errorf("truncated Swift symbolic reference")
		}
		i += size
	}
	return 0, fmt.Errorf("unterminated Swift mangled name")
}

// concreteTypeRecords reads the compiler's relative-name/length records. Matching
// both fields against actual typeref boundaries excludes reflection records and
// unrelated constants; no virtual addresses are supplied by the host.
func concreteTypeRecords(base uint64, data []byte, names map[uint64]uint64) []typeRequest {
	var result []typeRequest
	for off := 0; off+8 <= len(data); off += 4 {
		address := uint64(int64(base+uint64(off)) + int64(int32(binary.LittleEndian.Uint32(data[off:]))))
		length := uint64(binary.LittleEndian.Uint32(data[off+4:]))
		if length != 0 && names[address] == length {
			result = append(result, typeRequest{address, length})
		}
	}
	return result
}

// discoverSwiftRequests inventories the concrete metadata records, nominal type
// descriptors, imported accessors, and protocol conformances of the Store images.
func (s *source) discoverSwiftRequests() (*swiftRequests, error) {
	req := &swiftRequests{}
	types := map[uint64]uint64{}
	conformances := map[uint64]bool{}
	exportedConformances := s.exportedConformances()
	for _, name := range []string{amsImage, authImage} {
		if err := s.discoverImageSwiftRequests(name, req, types, conformances, exportedConformances); err != nil {
			return nil, err
		}
	}
	for a, n := range types {
		req.Types = append(req.Types, typeRequest{a, n})
	}
	for a := range conformances {
		req.Conformances = append(req.Conformances, a)
	}
	accessors, globals := s.swiftCallRequests()
	for name := range accessors {
		req.Accessors = append(req.Accessors, name)
	}
	for name := range globals {
		a := s.exports["_"+name]
		if a == 0 {
			return nil, fmt.Errorf("missing Swift global accessor %s", name)
		}
		req.Globals = append(req.Globals, globalRequest{name, a})
	}
	sort.Slice(req.Types, func(i, j int) bool { return req.Types[i].Address < req.Types[j].Address })
	sort.Slice(req.Nominals, func(i, j int) bool { return req.Nominals[i].Descriptor < req.Nominals[j].Descriptor })
	slices.Sort(req.Conformances)
	sort.Strings(req.Accessors)
	sort.Slice(req.Globals, func(i, j int) bool { return req.Globals[i].Name < req.Globals[j].Name })
	if len(req.Types) == 0 {
		return nil, fmt.Errorf("store images have no concrete Swift type records")
	}
	return req, nil
}

func (s *source) exportedConformances() map[uint64]bool {
	result := map[uint64]bool{}
	for name, address := range s.exports {
		if strings.HasSuffix(name, "Mc") && strings.HasPrefix(name, "_$s") {
			result[address] = true
		}
	}
	return result
}

func (s *source) discoverImageSwiftRequests(name string, req *swiftRequests, types map[uint64]uint64, conformances, exported map[uint64]bool) error {
	file := s.images[name]
	names, err := s.swiftTypeReferences(name)
	if err != nil {
		return err
	}
	for _, section := range file.Sections {
		s.discoverSectionSwiftRequests(section, req, names, types, conformances, exported)
	}
	return nil
}

func (s *source) swiftTypeReferences(image string) (map[uint64]uint64, error) {
	names := map[uint64]uint64{}
	for _, section := range s.images[image].Sections {
		if section.Name != "__swift5_typeref" {
			continue
		}
		data := s.read(section.Addr, section.Size)
		for offset := 0; offset < len(data); {
			if data[offset] == 0 || data[offset] == 0xff {
				offset++
				continue
			}
			length, err := mangledNameLength(data[offset:])
			if err != nil {
				return nil, fmt.Errorf("read %s type references: %w", image, err)
			}
			names[section.Addr+uint64(offset)] = uint64(length)
			offset += length + 1
		}
	}
	return names, nil
}

func (s *source) discoverSectionSwiftRequests(section *types.Section, req *swiftRequests, names, typeRequests map[uint64]uint64, conformances, exported map[uint64]bool) {
	if section.Flags.IsPureInstructions() || section.Flags.IsSomeInstructions() {
		s.discoverReferencedConformances(section, conformances, exported)
	}
	switch section.Name {
	case "__const":
		if section.Seg == "__TEXT" {
			for _, request := range concreteTypeRecords(section.Addr, s.read(section.Addr, section.Size), names) {
				typeRequests[request.Address] = request.Length
			}
		}
	case "__swift5_types":
		for offset := uint64(0); offset+4 <= section.Size; offset += 4 {
			descriptor := s.relative(section.Addr + offset)
			flags := s.u32(descriptor)
			if validNominalDescriptor(flags, s.u32(descriptor+12)) {
				req.Nominals = append(req.Nominals, metadataAccessor{descriptor, s.relative(descriptor + 12)})
			}
		}
	case "__swift5_proto":
		for offset := uint64(0); offset+4 <= section.Size; offset += 4 {
			conformances[s.relative(section.Addr+offset)] = true
		}
	case "__got", "__auth_got":
		for offset := uint64(0); offset+8 <= section.Size; offset += 8 {
			if address := s.u64(section.Addr + offset); exported[address] {
				conformances[address] = true
			}
		}
	}
}

func (s *source) discoverReferencedConformances(section *types.Section, conformances, exported map[uint64]bool) {
	data := s.read(section.Addr, section.Size)
	for offset := 0; offset+8 <= len(data); offset += 4 {
		slot, ok := referencedPointer(binary.LittleEndian.Uint32(data[offset:]), binary.LittleEndian.Uint32(data[offset+4:]), section.Addr+uint64(offset))
		if ok && s.cache.Contains(slot, 8) {
			if address := s.u64(slot); exported[address] {
				conformances[address] = true
			}
		}
	}
}

func validNominalDescriptor(flags, accessor uint32) bool {
	kind := flags & 0x1f
	return flags&0x80 == 0 && kind >= 16 && kind <= 18 && accessor != 0
}

func (s *source) swiftCallRequests() (map[string]bool, map[string]bool) {
	accessors, globals := map[string]bool{}, map[string]bool{}
	for _, call := range s.storeCalls() {
		name := call.Symbol
		if !strings.HasPrefix(name, "$s") {
			continue
		}
		if prefix, ok := strings.CutSuffix(name, "Ma"); ok {
			descriptor := s.exports["_"+prefix+"Mn"]
			if descriptor != 0 && s.u32(descriptor)&0x80 == 0 {
				accessors[name] = true
			}
		}
		if strings.HasSuffix(name, "vau") {
			globals[name] = true
		}
	}
	return accessors, globals
}

func (s *source) relative(address uint64) uint64 {
	return uint64(int64(address) + int64(int32(s.u32(address))))
}

// storeCalls resolves imported branch targets, including shared-cache stubs that
// no longer appear in the individual image's symbol or import tables.
func (s *source) storeCalls() map[uint64]profileformat.Call {
	c := &collector{v: &bootstrapVM{source: s}, calls: map[uint64]profileformat.Call{}}
	for _, name := range []string{amsImage, authImage} {
		for _, sec := range s.images[name].Sections {
			if !sec.Flags.IsPureInstructions() && !sec.Flags.IsSomeInstructions() {
				continue
			}
			data := s.read(sec.Addr, sec.Size)
			for off := uint64(0); off+4 <= sec.Size; off += 4 {
				w := binary.LittleEndian.Uint32(data[off:])
				if w&0x7c000000 != 0x14000000 {
					continue
				}
				imm := int64(w & 0x3ffffff)
				if imm&(1<<25) != 0 {
					imm -= 1 << 26
				}
				c.resolve(uint64(int64(sec.Addr+off) + imm*4))
			}
		}
	}
	return c.calls
}

// referencedPointer recognizes compiler loads from dyld-coalesced GOT slots,
// which may live outside the importing image's own GOT sections.
func referencedPointer(page, load uint32, pc uint64) (uint64, bool) {
	if page&0x9f000000 != 0x90000000 || load&0xffc00000 != 0xf9400000 || page&31 != (load>>5)&31 {
		return 0, false
	}
	return adrp(page, pc) + uint64(load>>10&0xfff)*8, true
}

package profilegen

import (
	"encoding/binary"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

func (v *bootstrapVM) collect(p *profileformat.Profile, classes []profileformat.Class) []byte {
	p.Classes = classes
	p.UUID = v.source.images[amsImage].UUID().String()
	p.PluginUUID = v.source.images[authImage].UUID().String()
	p.Strings = map[string]string{}
	p.Constants = map[string]profileformat.Constant{}
	c := &collector{v: v, p: p, pages: map[uint64]bool{}, metadataPages: map[uint64]bool{}, calls: map[uint64]profileformat.Call{}, classes: map[uint64]string{}, references: map[uint64]bool{}, classNames: map[uint64]string{}, neededClasses: map[string]bool{}}
	c.indexClasses(classes)
	c.scanImages()
	c.addExternalCalls()
	c.collectMetadata()
	c.collectMetadataPatches()
	pages := c.collectPages()
	c.finishProfile(classes)
	return pages
}

func (c *collector) indexClasses(classes []profileformat.Class) {
	for _, class := range classes {
		c.classes[class.Address] = class.Name
		c.classNames[class.Address] = class.Name
		c.classNames[class.MetaAddress] = class.Name
	}
}

func (c *collector) scanImages() {
	s := c.v.source
	for _, name := range []string{amsImage, authImage} {
		for _, sec := range s.images[name].Sections {
			if sec.Flags.IsPureInstructions() || sec.Flags.IsSomeInstructions() {
				c.scanCode(sec.Addr, sec.Size)
			} else if sec.Name != "__bss" && sec.Name != "__common" {
				c.scanData(sec.Name, sec.Addr, sec.Size)
			}
		}
	}
}

func (c *collector) scanCode(address, size uint64) {
	data := c.v.source.read(address, size)
	dataReferences(data, address, c.reference)
	for offset := uint64(0); offset+4 <= size; offset += 4 {
		word := binary.LittleEndian.Uint32(data[offset:])
		if word&0x7c000000 != 0x14000000 {
			continue
		}
		immediate := int64(word & 0x3ffffff)
		if immediate&(1<<25) != 0 {
			immediate -= 1 << 26
		}
		c.resolve(uint64(int64(address+offset) + immediate*4))
	}
}

func (c *collector) scanData(name string, address, size uint64) {
	data := c.v.source.read(address, size)
	if name == "__cstring" || name == "__objc_classname" {
		for value := range strings.SplitSeq(string(data), "\x00") {
			c.neededClasses[className(value)] = true
		}
	}
	for offset := uint64(0); offset+8 <= size; offset += 8 {
		if name == "__cfstring" && offset%32 == 0 {
			c.recordString(address + offset)
		}
		if isReferenceSection(name) {
			c.reference(binary.LittleEndian.Uint64(data[offset:]))
		}
		class := c.classes[binary.LittleEndian.Uint64(data[offset:])]
		if class == "NSConstantDictionary" || class == "NSConstantArray" || class == "NSConstantIntegerNumber" {
			c.constant(address+offset, 0)
		}
	}
}

func isReferenceSection(name string) bool {
	switch name {
	case "__got", "__auth_got", "__objc_classrefs", "__objc_superrefs", "__objc_selrefs", "__la_symbol_ptr", "__nl_symbol_ptr":
		return true
	default:
		return false
	}
}

func (c *collector) addExternalCalls() {
	s := c.v.source
	for _, call := range c.calls {
		if a := s.exports["_"+call.Symbol]; a != 0 && !inside(a, s.target) {
			c.calls[a] = profileformat.Call{Address: a, Symbol: canonicalSymbol(call.Symbol)}
		}
	}
	for _, name := range []string{"___chkstk_darwin", "gmtime_r", "localtime_r"} {
		if a := s.exports["_"+name]; a != 0 {
			c.calls[a] = profileformat.Call{Address: a, Symbol: canonicalSymbol(name)}
		}
	}
}

func (c *collector) collectMetadata() {
	p, v := c.p, c.v
	for _, m := range []map[string]uint64{p.SwiftTypes, p.SwiftAccessors, p.SwiftSingletons, p.SwiftForeign, p.ObjCMetadata} {
		for _, a := range m {
			c.metadata(a)
			c.metadata(v.u64(a - 8))
		}
	}
	for _, a := range p.Bridges {
		c.metadata(a)
	}
	c.metadata(v.u64(p.Bridges["anyHashableStringMetadata"] - 8))
	for _, a := range p.SwiftWitnesses {
		c.metadata(a)
	}
	for _, a := range p.SwiftGlobals {
		c.metadata(a)
		c.metadata(v.u64(a))
	}
	for _, layout := range p.SwiftDictionaries {
		c.metadata(layout.Metadata)
	}
	for name, a := range p.Symbols {
		c.reference(a)
		if strings.HasSuffix(name, "N") {
			off := uint64(8)
			if name == "$sypN" {
				off = 0
			}
			c.metadata(v.u64(a - off))
		}
	}
}

func (c *collector) collectMetadataPatches() {
	v, s, p := c.v, c.v.source, c.p
	for page := range v.mapped {
		if inside(page, s.target) && !inside(page, s.code) {
			b := v.read(page, 4096)
			original := s.read(page, 4096)
			for off := 0; off < 4096; off += 8 {
				if binary.LittleEndian.Uint64(b[off:]) != binary.LittleEndian.Uint64(original[off:]) {
					p.MetadataPatches = append(p.MetadataPatches, profileformat.MetadataPatch{Address: page + uint64(off), Data: append([]byte(nil), b[off:off+8]...)})
				}
			}
		}
	}
	sort.Slice(p.MetadataPatches, func(i, j int) bool { return p.MetadataPatches[i].Address < p.MetadataPatches[j].Address })
}

func (c *collector) collectPages() []byte {
	v, p := c.v, c.p
	var pages []byte
	done := map[uint64]bool{}
	for pass := range 2 {
		addresses := make([]uint64, 0, len(c.pages))
		for a := range c.pages {
			addresses = append(addresses, a)
		}
		slices.Sort(addresses)
		for _, a := range addresses {
			if done[a] {
				continue
			}
			done[a] = true
			b := v.snapshotPage(a)
			for off := 0; off < 4096; off += 8 {
				ptr := binary.LittleEndian.Uint64(b[off:])
				c.inspectPagePointer(a, ptr)
				if pass == 0 && c.metadataPages[a] {
					c.addPage(ptr)
				}
			}
			p.Pages = append(p.Pages, profileformat.Page{Address: a, Offset: uint64(len(pages))})
			pages = append(pages, b...)
		}
	}
	return pages
}

func (c *collector) inspectPagePointer(page, pointer uint64) {
	if name := c.classNames[pointer]; name != "" {
		c.neededClasses[name] = true
	}
	s := c.v.source
	if !c.inCache(pointer) || !c.metadataPages[page] || inside(pointer, s.target) || !inside(pointer, s.code) {
		return
	}
	if name := s.symbol(pointer); name != "" {
		c.calls[pointer] = profileformat.Call{Address: pointer, Symbol: canonicalSymbol(name)}
	}
}

func (c *collector) finishProfile(classes []profileformat.Class) {
	p, s := c.p, c.v.source
	for _, name := range []string{"_kCFBooleanTrue", "_kCFBooleanFalse"} {
		if a := s.exports[name]; a != 0 {
			c.constant(s.u64(a), 0)
		}
	}
	for _, call := range c.calls {
		p.Calls = append(p.Calls, call)
	}
	sort.Slice(p.Calls, func(i, j int) bool { return p.Calls[i].Address < p.Calls[j].Address })
	for name := range p.ObjCMetadata {
		c.neededClasses[name] = true
	}
	if len(p.Strings) != 0 {
		c.neededClasses["NSString"] = true
	}
	for _, constant := range p.Constants {
		c.neededClasses[constant.Kind] = true
	}
	p.Classes = reachableClasses(classes, c.neededClasses)
}

// Snapshot untouched pages directly from the binary. Mapping thousands of
// read-only pages into Unicorn here would make export needlessly quadratic.
func (v *bootstrapVM) snapshotPage(a uint64) []byte {
	if !v.mapped[a] && (a < bootHeap || a >= bootHeap+v.cursor) {
		return v.source.read(a, 4096)
	}
	b := v.read(a, 4096)
	if v.source.cache.Contains(a, 4096) {
		for off := uint64(0); off < 4096; off += 4 {
			if inside(a+off, v.source.code) {
				copy(b[off:off+4], v.source.read(a+off, 4))
			}
		}
	}
	return b
}

func canonicalSymbol(name string) string {
	switch name {
	case "swift_release_preservemost":
		return "swift_release"
	case "swift_retain_preservemost":
		return "swift_retain"
	case "dispatch_channel_async":
		return "dispatch_async"
	case "dispatch_queue_create_with_target$V2":
		return "dispatch_queue_create_with_target"
	case "exp2l":
		return "exp2"
	case "_platform_bzero":
		return "__bzero"
	case "objc_release_x0":
		return "objc_release"
	case "objc_retain_x0":
		return "objc_retain"
	case "powl":
		return "pow"
	case "dispatch_assert_queue$V2":
		return "dispatch_assert_queue"
	case "dispatch_assert_queue_not$V2":
		return "dispatch_assert_queue_not"
	}
	return name
}

func (c *collector) stringValue(a uint64) (string, bool) {
	if a == 0 || !c.inCache(a) {
		return "", false
	}
	s := c.v.source
	name := c.classes[s.u64(a)]
	if name != "__NSCFConstantString" && name != "NSConstantString" {
		return "", false
	}
	ptr, n := s.u64(a+16), s.u64(a+24)
	if n > 1<<20 {
		panic("constant string too large")
	}
	if s.u32(a+8)&0x10 != 0 {
		b := s.read(ptr, n*2)
		u := make([]uint16, n)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[i*2:])
		}
		return string(utf16.Decode(u)), true
	}
	return string(s.read(ptr, n)), true
}
func (c *collector) recordString(a uint64) bool {
	key := strconv.FormatUint(a, 10)
	if _, ok := c.p.Strings[key]; ok {
		return true
	}
	if text, ok := c.stringValue(a); ok {
		c.p.Strings[key] = text
		return true
	}
	return false
}

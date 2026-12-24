package profilegen

import (
	"encoding/binary"
	"fmt"
	"strconv"

	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

type collector struct {
	v             *bootstrapVM
	p             *profileformat.Profile
	pages         map[uint64]bool
	metadataPages map[uint64]bool
	calls         map[uint64]profileformat.Call
	classes       map[uint64]string
	references    map[uint64]bool
	classNames    map[uint64]string
	neededClasses map[string]bool
}

func adrp(word uint32, pc uint64) uint64 {
	imm := int64((word>>5&0x7ffff)<<2 | word>>29&3)
	if imm&(1<<20) != 0 {
		imm -= 1 << 21
	}
	return uint64(int64(pc&^4095) + (imm << 12))
}

// addPage excludes objects represented by the host bridge. Their class layouts
// and values are exported separately; copying their runtime internals pulls in
// unrelated Objective-C registries and methods from other frameworks.
func (c *collector) addPage(a uint64) {
	if c.classNames[a] != "" {
		return
	}
	key := strconv.FormatUint(a, 10)
	if _, ok := c.p.Strings[key]; ok {
		return
	}
	if _, ok := c.p.Constants[key]; ok {
		return
	}
	c.rawPage(a)
}

// rawPage retains storage required by native Swift metadata even when its
// address also identifies a class handled by the Objective-C bridge.
func (c *collector) rawPage(a uint64) {
	if !inside(a, c.v.source.target) && !inside(a, c.v.source.code) && c.inCache(a) {
		c.pages[a&^4095] = true
	}
	if a >= bootHeap && a < bootHeap+c.v.cursor {
		c.pages[a&^4095] = true
	}
}

// reference records an actual address operand or pointer slot. Object graphs
// start at these roots, never at incidental pointers elsewhere in a copied page.
func (c *collector) reference(a uint64) {
	for !c.references[a] && c.inCache(a) && !inside(a, c.v.source.code) {
		c.references[a] = true
		if name := c.classNames[a]; name != "" {
			c.neededClasses[name] = true
			return
		}
		if c.recordString(a) {
			return
		}
		c.constant(a, 0)
		if _, ok := c.p.Constants[strconv.FormatUint(a, 10)]; ok {
			return
		}
		c.addPage(a)
		a = c.v.source.u64(a)
	}
	c.addPage(a)
}

func (c *collector) inCache(a uint64) bool {
	return c.v.source.cache.Contains(a, 32)
}
func (c *collector) metadata(a uint64) {
	if a != 0 {
		c.rawPage(a)
		c.reference(a)
		c.metadataPages[a&^4095] = true
	}
}
func (c *collector) resolve(a uint64) {
	s := c.v.source
	if inside(a, s.target) {
		return
	}
	if _, ok := c.calls[a]; ok {
		return
	}
	b := s.read(a, 16)
	w0, w1, w2 := binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:]), binary.LittleEndian.Uint32(b[8:])
	if w0&0x9f000000 == 0x90000000 {
		ptr := adrp(w0, a)
		switch w1 & 0xffc00000 {
		case 0x91000000:
			ptr += uint64(w1 >> 10 & 0xfff)
		case 0xf9400000:
			ptr = s.u64(ptr + uint64(w1>>10&0xfff)*8)
		default:
			ptr = 0
		}
		if ptr != 0 && w0&31 == 1 {
			c.calls[a] = profileformat.Call{Address: a, Selector: s.cstring(ptr), SelectorAddress: ptr}
			return
		}
		if ptr != 0 && w0&31 == 17 && w2&0xffc00000 == 0xf9400000 {
			ptr = s.u64(ptr)
			name := s.symbol(ptr)
			if name == "" {
				name = fmt.Sprintf("unresolved_%x", ptr)
			}
			c.calls[a] = profileformat.Call{Address: a, Symbol: canonicalSymbol(name)}
			return
		}
	}
	if name := s.symbol(a); name != "" {
		c.calls[a] = profileformat.Call{Address: a, Symbol: canonicalSymbol(name)}
	}
}
func (c *collector) constant(a uint64, depth int) {
	if a == 0 || depth > 16 || !c.inCache(a) {
		return
	}
	key := strconv.FormatUint(a, 10)
	if _, ok := c.p.Constants[key]; ok {
		return
	}
	s := c.v.source
	name := c.classes[s.u64(a)]
	item := profileformat.Constant{}
	switch name {
	case "__NSCFConstantString", "NSConstantString":
		item.Kind = "NSString"
		item.Text, _ = c.stringValue(a)
	case "NSConstantIntegerNumber":
		item.Kind = "NSNumber"
		item.Number = int64(s.u64(a + 16))
	case "__NSCFBoolean":
		item.Kind = "NSNumber"
		item.IsBoolean = true
		item.Boolean = a == s.u64(s.exports["_kCFBooleanTrue"])
		if item.Boolean {
			item.Number = 1
		}
	case "__NSDictionary0":
		item.Kind = "NSDictionary"
		item.Entries = map[string]uint64{}
	case "__NSArray0":
		item.Kind = "NSArray"
		item.Items = []uint64{}
	case "NSConstantDictionary":
		item = c.constantDictionary(a, key, depth)
	case "NSConstantArray":
		item = c.constantArray(a, key, depth)
	default:
		return
	}
	c.p.Constants[key] = item
}

func (c *collector) constantDictionary(address uint64, key string, depth int) profileformat.Constant {
	item := profileformat.Constant{Kind: "NSDictionary", Entries: map[string]uint64{}}
	c.p.Constants[key] = item
	s := c.v.source
	count, keys, values := s.u64(address+16), s.u64(address+24), s.u64(address+32)
	if count > 1<<20 {
		panic("constant dictionary too large")
	}
	for index := range count {
		keyAddress, value := s.u64(keys+index*8), s.u64(values+index*8)
		c.constant(value, depth+1)
		if text, ok := c.stringValue(keyAddress); ok {
			item.Entries[text] = value
		}
	}
	return item
}

func (c *collector) constantArray(address uint64, key string, depth int) profileformat.Constant {
	item := profileformat.Constant{Kind: "NSArray", Items: []uint64{}}
	c.p.Constants[key] = item
	s := c.v.source
	count, values := s.u64(address+8), s.u64(address+16)
	if count > 1<<20 {
		panic("constant array too large")
	}
	for index := range count {
		value := s.u64(values + index*8)
		c.constant(value, depth+1)
		item.Items = append(item.Items, value)
	}
	return item
}

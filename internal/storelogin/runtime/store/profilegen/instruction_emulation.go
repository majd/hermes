package profilegen

import (
	"encoding/binary"

	"strconv"

	"github.com/majd/hermes/internal/sap/unicorn"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/machimage"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

func (v *bootstrapVM) invoke(fn uint64, args []uint64, after func()) {
	link, _ := v.engine.RegRead(unicorn.RegLR)
	resume := v.alloc(16)
	v.write(resume, []byte{0xc0, 3, 0x5f, 0xd6})
	v.callbacks[resume] = func() {
		delete(v.callbacks, resume)
		v.writeRegister(unicorn.RegLR, link)
		v.writeRegister(unicorn.RegPC, link)
		after()
	}
	for i, a := range args {
		v.set(i, a)
	}
	v.writeRegister(unicorn.RegLR, resume)
	v.writeRegister(unicorn.RegPC, fn)
}

// Bootstrap is single-threaded: RCpc acquire loads have ordinary load semantics.
// Unicorn 2.1 does not decode LDAPR even with its maximum ARM64 CPU model.
func bootstrapInstruction(word uint32) uint32 {
	switch word & 0xfffffc00 {
	case 0xf8bfc000:
		return 0xf9400000 | word&0x3ff
	case 0xb8bfc000:
		return 0xb9400000 | word&0x3ff
	case 0x78bfc000:
		return 0x79400000 | word&0x3ff
	case 0x38bfc000:
		return 0x39400000 | word&0x3ff
	}
	return machimage.WithoutPointerAuthentication(word)
}

func (v *bootstrapVM) reg(n uint32) uint64 {
	switch n {
	case 31:
		return 0
	case 30:
		x, _ := v.engine.RegRead(unicorn.RegLR)
		return x
	case 29:
		x, _ := v.engine.RegRead(unicorn.RegX29)
		return x
	default:
		return v.arg(int(n))
	}
}
func (v *bootstrapVM) setReg(n uint32, x uint64) {
	switch n {
	case 31:
		return
	case 30:
		v.writeRegister(unicorn.RegLR, x)
	case 29:
		v.writeRegister(unicorn.RegX29, x)
	default:
		v.set(int(n), x)
	}
}
func (v *bootstrapVM) atomic(word uint32) {
	if word&0x3fa07c00 == 0x08a07c00 || word&0xbfa07c00 == 0x08207c00 {
		v.compareExchange(word)
		return
	}
	n, t, s := (word>>5)&31, word&31, (word>>16)&31
	address := v.reg(n)
	if n == 31 {
		address, _ = v.engine.RegRead(unicorn.RegSP)
	}
	size := uint64(1) << ((word >> 30) & 3)
	var b [8]byte
	copy(b[:], v.read(address, size))
	old := binary.LittleEndian.Uint64(b[:])
	rhs := v.reg(s)
	mask := ^uint64(0) >> (64 - size*8)
	rhs &= mask
	signed := func(x uint64) int64 { return int64(x<<(64-size*8)) >> (64 - size*8) }
	value := atomicValue((word>>12)&15, old, rhs, signed)
	binary.LittleEndian.PutUint64(b[:], value&mask)
	v.write(address, b[:size])
	v.setReg(t, old)
}

func atomicValue(operation uint32, old, rhs uint64, signed func(uint64) int64) uint64 {
	switch operation {
	case 0:
		return old + rhs
	case 1:
		return old &^ rhs
	case 2:
		return old ^ rhs
	case 3:
		return old | rhs
	case 4:
		if signed(rhs) > signed(old) {
			return rhs
		}
	case 5:
		if signed(rhs) < signed(old) {
			return rhs
		}
	case 6:
		return max(old, rhs)
	case 7:
		return min(old, rhs)
	case 8:
		return rhs
	default:
		panic("unsupported atomic")
	}
	return old
}

func isBootstrapAtomic(word uint32) bool {
	return word&0x3f200c00 == 0x38200000 && (word>>12)&15 <= 8 || word&0x3fa07c00 == 0x08a07c00 || word&0xbfa07c00 == 0x08207c00
}
func (v *bootstrapVM) compareExchange(word uint32) {
	n, t, s := (word>>5)&31, word&31, (word>>16)&31
	address := v.reg(n)
	if n == 31 {
		address, _ = v.engine.RegRead(unicorn.RegSP)
	}
	size := uint64(1) << ((word >> 30) & 3)
	count := uint32(1)
	if word&0xbfa07c00 == 0x08207c00 {
		size = 4 << ((word >> 30) & 1)
		count = 2
	}
	mask := ^uint64(0) >> (64 - size*8)
	old := make([]uint64, count)
	match := true
	for i := uint32(0); i < count; i++ {
		var b [8]byte
		copy(b[:], v.read(address+uint64(i)*size, size))
		old[i] = binary.LittleEndian.Uint64(b[:])
		match = match && old[i] == v.reg(s+i)&mask
	}
	if match {
		for i := uint32(0); i < count; i++ {
			var b [8]byte
			binary.LittleEndian.PutUint64(b[:], v.reg(t+i)&mask)
			v.write(address+uint64(i)*size, b[:size])
		}
	}
	for i := uint32(0); i < count; i++ {
		v.setReg(s+i, old[i])
	}
}

func (v *bootstrapVM) writeRegister(register int, value uint64) {
	if err := v.engine.RegWrite(register, value); err != nil {
		panic(err)
	}
}

type metadataReturn struct {
	Stack            uint64
	Name, Key, Alias string
}

// observeMetadataCall records the caller's return address and stack pointer.
// Matching both associates results with the correct nested guest invocation.
func (v *bootstrapVM) observeMetadataCall(name string) {
	if v.metadata == nil {
		return
	}
	var key, alias string
	switch name {
	case "swift_getSingletonMetadata", "swift_getForeignTypeMetadata":
		key = strconv.FormatUint(v.arg(1), 10)
	case "swift_getWitnessTable":
		key = profileformat.WitnessKey(v.arg(0), v.arg(1))
		alias = strconv.FormatUint(v.arg(0), 10)
	default:
		return
	}
	link, _ := v.engine.RegRead(unicorn.RegLR)
	stack, _ := v.engine.RegRead(unicorn.RegSP)
	if v.metadataReturns == nil {
		v.metadataReturns = map[uint64][]metadataReturn{}
	}
	v.metadataReturns[link] = append(v.metadataReturns[link], metadataReturn{stack, name, key, alias})
}

func (v *bootstrapVM) observeMetadataReturn(pc uint64) {
	pending := v.metadataReturns[pc]
	if len(pending) == 0 {
		return
	}
	stack, _ := v.engine.RegRead(unicorn.RegSP)
	remaining := pending[:0]
	for _, r := range pending {
		if r.Stack != stack {
			remaining = append(remaining, r)
			continue
		}
		var target map[string]uint64
		switch r.Name {
		case "swift_getSingletonMetadata":
			target = v.metadata.SwiftSingletons
		case "swift_getForeignTypeMetadata":
			target = v.metadata.SwiftForeign
		case "swift_getWitnessTable":
			target = v.metadata.SwiftWitnesses
		}
		if value := v.arg(0); value != 0 && (r.Name == "swift_getWitnessTable" || v.arg(1) == 0) {
			target[r.Key] = value
			if r.Alias != "" && target[r.Alias] == 0 {
				target[r.Alias] = value
			}
		}
	}
	if len(remaining) == 0 {
		delete(v.metadataReturns, pc)
	} else {
		v.metadataReturns[pc] = remaining
	}
}

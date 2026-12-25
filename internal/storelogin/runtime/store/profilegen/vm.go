package profilegen

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"github.com/majd/hermes/internal/sap/unicorn"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/machimage"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

const bootHeap = uint64(0x30000000000)
const bootStack = uint64(0x31000000000)
const bootReturn = uint64(0x100000000)
const bootHeapSize = uint64(64 << 20)
const bootRegionSize = uint64(64 << 10)

type bootstrapVM struct {
	metadata        *profileformat.Profile
	metadataReturns map[uint64][]metadataReturn
	atomics         map[uint64]uint32
	ctx             context.Context
	source          *source
	engine          *unicorn.Engine
	mapped          map[uint64]bool
	cursor          uint64
	mainHeader      uint64
	allocations     map[uint64]uint64
	tls             map[uint64]uint64
	callbacks       map[uint64]func()
	fault           error
	steps           uint64
	recent          []string
}

func newBootstrapVM(ctx context.Context, s *source) (*bootstrapVM, error) {
	e, err := unicorn.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create bootstrap VM: %w", err)
	}
	v := &bootstrapVM{metadata: newMetadataProfile(), ctx: ctx, source: s, engine: e, mapped: map[uint64]bool{}, atomics: map[uint64]uint32{}, allocations: map[uint64]uint64{}, tls: map[uint64]uint64{}, callbacks: map[uint64]func(){}}
	for _, r := range [][2]uint64{{bootHeap, bootHeapSize}, {bootStack, 8 << 20}, {bootReturn, 4096}} {
		if err = e.MemMap(r[0], r[1]); err != nil {
			e.Close()
			return nil, fmt.Errorf("create bootstrap VM: %w", err)
		}
	}
	if _, err = e.AddMemoryFaultHook(v.pageFault); err != nil {
		e.Close()
		return nil, fmt.Errorf("create bootstrap VM: %w", err)
	}
	if _, err = e.AddCodeHook(1, 0, v.step); err != nil {
		e.Close()
		return nil, fmt.Errorf("create bootstrap VM: %w", err)
	}
	if env := s.exports["_environ"]; env != 0 {
		v.put(env, v.alloc(8))
	}
	return v, nil
}

func (v *bootstrapVM) pageFault(address uint64, size uint32) (ok bool) {
	defer func() {
		if p := recover(); p != nil {
			pc, _ := v.engine.RegRead(unicorn.RegPC)
			code, _ := v.engine.MemRead(pc-16, 48)
			regs := make([]uint64, 29)
			for i := range regs {
				regs[i] = v.arg(i)
			}
			lr, _ := v.engine.RegRead(unicorn.RegLR)
			v.fault = fmt.Errorf("bootstrap memory at %#x (%s), address %#x size %d: %v; code=%x regs=%x lr=%#x; recent %v", pc, v.source.describe(pc), address, size, p, code, regs, lr, v.recent)
			ok = false
		}
	}()
	if size > 1<<20 {
		panic("oversized guest access")
	}
	for page := address &^ 4095; page < (address+uint64(size)+4095)&^4095; page += 4096 {
		if v.mapped[page] {
			continue
		}
		v.mapRegion(bootstrapRegion(page, v.source.cache.Contains))
	}
	return true
}

// Unicorn limits the number of mappings. Aligned, power-of-two regions
// keep neighboring faults disjoint even at the edge of a cache mapping.
func bootstrapRegion(page uint64, contains func(uint64, uint64) bool) (uint64, uint64) {
	for size := bootRegionSize; size > 4096; size >>= 1 {
		base := page &^ (size - 1)
		if contains(base, size) {
			return base, size
		}
	}
	return page, 4096
}

func (v *bootstrapVM) mapRegion(base, size uint64) {
	data := v.source.read(base, size)
	for off := uint64(0); off < size; off += 4 {
		if !inside(base+off, v.source.code) {
			continue
		}
		word := binary.LittleEndian.Uint32(data[off:])
		if isBootstrapAtomic(word) {
			v.atomics[base+off] = word
			word = 0xd503201f
		}
		binary.LittleEndian.PutUint32(data[off:], bootstrapInstruction(word))
	}
	if err := v.engine.MemMap(base, size); err != nil {
		panic(err)
	}
	if err := v.engine.MemWrite(base, data); err != nil {
		panic(err)
	}
	for page := base; page < base+size; page += 4096 {
		v.mapped[page] = true
	}
}

func (v *bootstrapVM) read(a, n uint64) []byte {
	if n > bootHeapSize || a > ^uint64(0)-n-4095 {
		panic("read too large")
	}
	for p := a &^ 4095; p < (a+n+4095)&^4095; p += 4096 {
		if p >= bootHeap && p < bootHeap+bootHeapSize || p >= bootStack && p < bootStack+8<<20 {
			continue
		}
		if !v.mapped[p] && !v.pageFault(p, 4096) {
			panic(v.fault)
		}
	}
	b, e := v.engine.MemRead(a, n)
	if e != nil {
		panic(e)
	}
	return b
}
func (v *bootstrapVM) write(a uint64, b []byte) {
	v.read(a, uint64(len(b)))
	if e := v.engine.MemWrite(a, b); e != nil {
		panic(e)
	}
}
func (v *bootstrapVM) u64(a uint64) uint64 { return binary.LittleEndian.Uint64(v.read(a, 8)) }
func (v *bootstrapVM) put(a, x uint64) {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, x)
	v.write(a, b)
}
func (v *bootstrapVM) alloc(n uint64) uint64 {
	if n > bootHeapSize || v.cursor > bootHeapSize {
		panic("bootstrap heap exhausted")
	}
	n = (n + 15) &^ 15
	if n == 0 {
		n = 16
	}
	if n > bootHeapSize-v.cursor {
		panic("bootstrap heap exhausted")
	}
	a := bootHeap + v.cursor
	v.cursor += n
	v.allocations[a] = n
	return a
}
func (v *bootstrapVM) arg(i int) uint64 {
	x, e := v.engine.RegRead(unicorn.RegX0 + i)
	if e != nil {
		panic(e)
	}
	return x
}
func (v *bootstrapVM) set(i int, x uint64) {
	v.writeRegister(unicorn.RegX0+i, x)
}
func (v *bootstrapVM) string(a uint64) string {
	if a == 0 {
		return ""
	}
	var b []byte
	for len(b) < 1<<20 {
		p := v.read(a, 1)
		if p[0] == 0 {
			return string(b)
		}
		b = append(b, p[0])
		a++
	}
	panic("bootstrap string too long")
}
func (v *bootstrapVM) cstring(s string) uint64 {
	a := v.alloc(uint64(len(s) + 1))
	v.write(a, append([]byte(s), 0))
	return a
}
func (v *bootstrapVM) call(name string, args ...uint64) (uint64, uint64, error) {
	entry := v.source.exports["_"+name]
	if entry == 0 {
		return 0, 0, fmt.Errorf("bootstrap export %s is missing", name)
	}
	return v.callAddress(entry, args...)
}
func (v *bootstrapVM) callAddress(entry uint64, args ...uint64) (uint64, uint64, error) {
	name := v.source.describe(entry)
	for i := range 8 {
		x := uint64(0)
		if i < len(args) {
			x = args[i]
		}
		v.set(i, x)
	}
	v.writeRegister(unicorn.RegSP, bootStack+(8<<20)-4096)
	v.writeRegister(unicorn.RegLR, bootReturn)
	err := v.engine.StartBounded(entry, bootReturn, 30*time.Second, 20_000_000)
	if v.fault != nil {
		return 0, 0, v.fault
	}
	pc, _ := v.engine.RegRead(unicorn.RegPC)
	if err != nil || pc != bootReturn {
		return 0, 0, fmt.Errorf("bootstrap %s stopped at %#x: %v; recent %v", name, pc, fmt.Errorf("%v bytes=%x loc=%s", err, v.read(pc, 16), v.source.describe(pc)), v.recent)
	}
	v.observeMetadataReturn(bootReturn)
	return v.arg(0), v.arg(1), nil
}
func (v *bootstrapVM) step(pc uint64, _ uint32) {
	defer func() {
		if p := recover(); p != nil {
			v.fault = fmt.Errorf("bootstrap at %#x: %v; recent %v", pc, p, v.recent)
			_ = v.engine.Stop()
		}
	}()
	v.observeMetadataReturn(pc)
	if word, ok := v.atomics[pc]; ok {
		v.atomic(word)
		v.writeRegister(unicorn.RegPC, pc+4)
		return
	}
	if f := v.callbacks[pc]; f != nil {
		f()
		return
	}
	if !inside(pc, v.source.code) {
		if v.emulatePointerAuthentication(pc) {
			return
		}
	}
	v.steps++
	if v.steps%4096 == 0 {
		if err := v.ctx.Err(); err != nil {
			panic(err)
		}
	}
	name := v.source.symbols[pc]
	if name == "" {
		return
	}
	if len(v.recent) == 0 || v.recent[len(v.recent)-1] != name {
		v.recent = append(v.recent, name)
		if len(v.recent) > 16 {
			v.recent = v.recent[1:]
		}
	}
	v.observeMetadataCall(name)
	if v.host(name) {
		lr, _ := v.engine.RegRead(unicorn.RegLR)
		v.writeRegister(unicorn.RegPC, lr)
	}
}

func (v *bootstrapVM) emulatePointerAuthentication(pc uint64) bool {
	raw, err := v.engine.MemRead(pc, 4)
	if err != nil {
		panic(err)
	}
	word := binary.LittleEndian.Uint32(raw)
	replacement := machimage.WithoutPointerAuthentication(word)
	if replacement == word {
		return false
	}
	switch {
	case replacement == 0xd503201f:
		v.writeRegister(unicorn.RegPC, pc+4)
	case replacement == 0xd65f03c0:
		lr, _ := v.engine.RegRead(unicorn.RegLR)
		v.writeRegister(unicorn.RegPC, lr)
	case replacement&0xfffffc1f == 0xd61f0000:
		v.writeRegister(unicorn.RegPC, v.arg(int((replacement>>5)&31)))
	case replacement&0xfffffc1f == 0xd63f0000:
		target := v.arg(int((replacement >> 5) & 31))
		v.writeRegister(unicorn.RegLR, pc+4)
		v.writeRegister(unicorn.RegPC, target)
	default:
		panic("unsupported PAC replacement")
	}
	return true
}

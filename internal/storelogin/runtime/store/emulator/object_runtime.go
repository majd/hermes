package emulator

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *Runtime) MemWrite(address uint64, data []byte) error {
	if err := r.engine.MemWrite(address, data); err != nil {
		return fmt.Errorf("write guest memory: %w", err)
	}
	return nil
}
func (r *Runtime) alloc(size uint64) uint64 {
	if size > heapSize {
		panic("guest allocation exceeds heap budget")
	}
	size = (size + 15) &^ 15
	if size == 0 {
		size = 16
	}
	if size > heapSize-r.cursor {
		panic("guest heap exhausted")
	}
	address := heapBase + r.cursor
	r.cursor += size
	if r.allocations == nil {
		r.allocations = map[uint64]uint64{}
	}
	r.allocations[address] = size
	return address
}
func (r *Runtime) read64(address uint64) uint64 {
	b, e := r.engine.MemRead(address, 8)
	if e != nil {
		panic(fmt.Sprintf("read guest pointer %#x: %v", address, e))
	}
	return binary.LittleEndian.Uint64(b)
}
func (r *Runtime) write64(address, value uint64) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], value)
	if e := r.MemWrite(address, b[:]); e != nil {
		panic(e)
	}
}
func (r *Runtime) arg(i int) uint64 {
	reg := unicorn.RegX0 + i
	if i >= 8 {
		sp, _ := r.engine.RegRead(unicorn.RegSP)
		return r.read64(sp + uint64(i-8)*8)
	}
	v, e := r.engine.RegRead(reg)
	if e != nil {
		panic(e)
	}
	return v
}
func (r *Runtime) set(value uint64) {
	if e := r.engine.RegWrite(unicorn.RegX0, value); e != nil {
		panic(e)
	}
}
func (r *Runtime) cstring(address uint64) string {
	if address == 0 {
		return ""
	}
	if value, ok := r.selectors[address]; ok {
		return value
	}
	var b []byte
	for i := range uint64(16384) {
		v, e := r.engine.MemRead(address+i, 1)
		if e != nil {
			panic(fmt.Sprintf("read C string %#x: %v", address, e))
		}
		if v[0] == 0 {
			return string(b)
		}
		b = append(b, v[0])
	}
	panic("unterminated guest string")
}
func (r *Runtime) selector(value string) uint64 {
	if addr := r.selectorAddresses[value]; addr != 0 {
		return addr
	}
	addr := r.alloc(uint64(len(value) + 1))
	if err := r.MemWrite(addr, append([]byte(value), 0)); err != nil {
		panic(err)
	}
	r.selectorAddresses[value] = addr
	r.selectors[addr] = value
	return addr
}
func (r *Runtime) New(class string, value any) uint64 {
	size := uint64(256)
	if c := r.classes[class]; c != nil {
		size = max(c.Size, 16)
	}
	address := r.alloc(size)
	obj := &Object{Class: class, Value: value, Properties: map[string]uint64{}}
	r.objects[address] = obj
	if c := r.classes[class]; c != nil {
		r.write64(address, c.Address)
	}
	return address
}
func (r *Runtime) SetIvar(object uint64, name string, value uint64) error {
	obj := r.objects[object]
	if obj == nil {
		return errors.New("unknown guest object")
	}
	for class := obj.Class; class != ""; {
		c := r.classes[class]
		if c == nil {
			break
		}
		if offset, ok := c.Ivars[name]; ok {
			r.write64(object+offset, value)
			return nil
		}
		class = c.Super
	}
	return fmt.Errorf("unknown ivar %s.%s", obj.Class, name)
}
func (r *Runtime) String(address uint64) string {
	if address == 0 {
		return ""
	}
	obj := r.objects[address]
	if obj == nil {
		panic(fmt.Sprintf("unknown string object %#x", address))
	}
	value, ok := obj.Value.(string)
	if !ok {
		panic(fmt.Sprintf("object %s is not a string", obj.Class))
	}
	return value
}
func (r *Runtime) lookup(class, selector string, meta bool) uint64 {
	for class != "" {
		if address := r.methods[methodKey(class, selector, meta)]; address != 0 {
			return address
		}
		c := r.classes[class]
		if c == nil {
			break
		}
		class = c.Super
	}
	return 0
}

func (r *Runtime) Invoke(object uint64, selector string, args ...uint64) (result uint64, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = recoveredError("guest setup", p)
		}
	}()
	class, meta := r.classNames[object]
	if !meta {
		obj := r.objects[object]
		if obj == nil {
			return 0, fmt.Errorf("unknown receiver %#x for %s", object, selector)
		}
		class = obj.Class
	}
	entry := r.lookup(class, selector, meta)
	if entry == 0 {
		block := r.hostBlock(func() { r.message(object, selector, false) })
		entry = r.read64(block + 16)
	}
	arguments := append([]uint64{object, r.selector(selector)}, args...)
	return r.call(entry, arguments...)
}
func (r *Runtime) call(entry uint64, arguments ...uint64) (uint64, error) {
	var err error
	for i := range 8 {
		var v uint64
		if i < len(arguments) {
			v = arguments[i]
		}
		if e := r.engine.RegWrite(unicorn.RegX0+i, v); e != nil {
			return 0, fmt.Errorf("write guest register: %w", e)
		}
	}
	sp := stackBase + stackSize - 4096
	for i := 8; i < len(arguments); i++ {
		r.write64(sp+uint64(i-8)*8, arguments[i])
	}
	_ = r.engine.RegWrite(unicorn.RegSP, sp)
	_ = r.engine.RegWrite(unicorn.RegLR, returnPC)
	r.fault = nil
	err = r.engine.StartBounded(entry, returnPC, 2*time.Minute, 20_000_000)
	if r.fault != nil {
		return 0, r.fault
	}
	pc, _ := r.engine.RegRead(unicorn.RegPC)
	if err != nil {
		lr, _ := r.engine.RegRead(unicorn.RegLR)
		return 0, fmt.Errorf("guest stopped at %#x from %#x: %w; recent=%v", pc, lr, err, r.trace)
	}
	if pc != returnPC {
		return 0, fmt.Errorf("instruction budget exhausted at %#x", pc)
	}
	value, err := r.engine.RegRead(unicorn.RegX0)
	if err != nil {
		return 0, fmt.Errorf("read guest return register: %w", err)
	}
	return value, nil
}
func (r *Runtime) step(address uint64, _ uint32) {
	defer func() {
		if p := recover(); p != nil {
			r.fault = fmt.Errorf("guest bridge at %#x: %w; recent=%v", address, recoveredError("runtime", p), r.trace)
			_ = r.engine.Stop()
		}
	}()
	if callback := r.callbacks[address]; callback != nil {
		callback()
		return
	}
	if name := r.entries[address]; name != "" {
		r.trace = append(r.trace, name)
		if len(r.trace) > 12 {
			r.trace = r.trace[len(r.trace)-12:]
		}
	}
	call, ok := r.calls[address]
	if !ok {
		allowed := false
		for _, region := range r.codeRanges {
			if address >= region[0] && address < region[1] {
				allowed = true
				break
			}
		}
		if !allowed {
			panic(fmt.Sprintf("execution outside the pinned image at %#x", address))
		}
		r.steps++
		if r.steps%4096 == 0 {
			if err := r.ctx.Err(); err != nil {
				panic(err)
			}
		}
		return
	}
	if call.Selector != "" {
		r.message(r.arg(0), call.Selector, false)
		return
	}
	r.symbol(strings.TrimLeft(call.Symbol, "_"))
}
func (r *Runtime) jump(entry, receiver uint64, selector string) {
	_ = r.engine.RegWrite(unicorn.RegX0, receiver)
	_ = r.engine.RegWrite(unicorn.RegX1, r.selector(selector))
	_ = r.engine.RegWrite(unicorn.RegPC, entry)
}

func (r *Runtime) ClassAddress(name string) uint64 {
	if c := r.classes[name]; c != nil {
		return c.Address
	}
	return 0
}

// Export copies a Foundation value out of the guest without exposing guest pointers.
func (r *Runtime) Export(address uint64) (any, error) {
	return r.export(address, map[uint64]bool{}, 0)
}

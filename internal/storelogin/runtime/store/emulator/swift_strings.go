package emulator

import (
	"encoding/binary"
	"maps"
	"unicode/utf8"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *Runtime) returnSwiftString(value string) {
	var words [16]byte
	if len(value) <= 15 {
		copy(words[:], value)
		words[15] = 0xa0 | byte(len(value))
		if isASCII(value) {
			words[15] |= 0x40
		}
		r.set(binary.LittleEndian.Uint64(words[:8]))
		_ = r.engine.RegWrite(unicorn.RegX1, binary.LittleEndian.Uint64(words[8:]))
		return
	}
	p := r.alloc(uint64(len(value) + 33))
	if err := r.MemWrite(p+32, append([]byte(value), 0)); err != nil {
		panic(err)
	}
	flags := uint64(len(value)) | 0x3000000000000000
	if isASCII(value) {
		flags |= 0xc000000000000000
	}
	r.set(flags)
	_ = r.engine.RegWrite(unicorn.RegX1, p|0x8000000000000000)
}
func isASCII(s string) bool {
	for _, b := range []byte(s) {
		if b >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
func (r *Runtime) swiftString(first, second uint64) string {
	if second&(1<<61) != 0 {
		var b [16]byte
		binary.LittleEndian.PutUint64(b[:8], first)
		binary.LittleEndian.PutUint64(b[8:], second)
		return string(b[:(second>>56)&15])
	}
	ptr := second & 0x0fffffffffffffff
	if second&(1<<60) != 0 {
		return r.String(ptr)
	}
	if second&(1<<63) == 0 {
		panic("unsupported mortal Swift string")
	}
	n := first & 0x0000ffffffffffff
	if n > 1<<20 {
		panic("Swift string exceeds runtime limit")
	}
	data, err := r.engine.MemRead(ptr+32, n)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func (r *Runtime) mutableSwiftRequest() uint64 {
	self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
	source := r.read64(self)
	object := r.objects[source]
	if object == nil {
		panic("invalid Swift request storage")
	}
	copied := r.New(object.Class, object.Value)
	if c := r.classes[object.Class]; c != nil {
		data, err := r.engine.MemRead(source, c.Size)
		if err != nil {
			panic(err)
		}
		if err = r.MemWrite(copied, data); err != nil {
			panic(err)
		}
	}
	maps.Copy(r.objects[copied].Properties, object.Properties)
	if p := object.Properties["allHTTPHeaderFields"]; p != 0 {
		r.objects[copied].Properties["allHTTPHeaderFields"] = r.foundationCopy(p, true)
	}
	r.write64(self, copied)
	return copied
}

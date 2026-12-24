package profilegen

import "encoding/binary"

// pageReference tracks an ADRP-derived address within a basic block. Unresolved
// uses retain the old conservative window; understood address arithmetic and
// memory operands retain only the pages they actually address.
type pageReference struct {
	address  uint64
	valid    bool
	resolved bool
}

// dataReferences decodes immediate ARM64 address construction without executing
// a particular operation. Every basic block in both Store images is scanned, so
// collection also covers server-dependent branches not taken by our tests.
func dataReferences(code []byte, pc uint64, add func(uint64)) {
	scanner := referenceScanner{add: add}
	for off := 0; off+4 <= len(code); off += 4 {
		word := binary.LittleEndian.Uint32(code[off:])
		scanner.instruction(word, pc+uint64(off))
	}
	scanner.flush()
}

type referenceScanner struct {
	registers [32]pageReference
	add       func(uint64)
}

func (s *referenceScanner) forget(register uint32) {
	ref := s.registers[register]
	if ref.valid && !ref.resolved {
		for offset := uint64(0); offset < 16*4096; offset += 4096 {
			s.add(ref.address + offset)
		}
	}
	s.registers[register] = pageReference{}
}

func (s *referenceScanner) uncertain(register uint32) {
	s.registers[register].resolved = false
	s.forget(register)
}

func (s *referenceScanner) flush() {
	for register := range s.registers {
		s.uncertain(uint32(register))
	}
}

func (s *referenceScanner) access(register uint32, offset int64, size uint64) {
	ref := &s.registers[register]
	if ref.valid {
		address := uint64(int64(ref.address) + offset)
		s.add(address)
		s.add(address + size - 1)
		ref.resolved = true
	}
}

func (s *referenceScanner) instruction(word uint32, pc uint64) {
	if s.addressInstruction(word, pc) || s.loadStoreInstruction(word) || s.controlInstruction(word) {
		return
	}
	s.uncertain(word >> 5 & 31)
	s.uncertain(word >> 16 & 31)
	s.forget(word & 31)
}

func (s *referenceScanner) addressInstruction(word uint32, pc uint64) bool {
	rd, rn := word&31, word>>5&31
	switch word & 0x9f000000 {
	case 0x90000000: // ADRP
		s.forget(rd)
		address := adrp(word, pc)
		s.add(address)
		s.registers[rd] = pageReference{address: address, valid: rd != 31}
	case 0x10000000: // ADR (signed, byte-relative)
		s.forget(rd)
		imm := int64(word>>5&0x7ffff)<<2 | int64(word>>29&3)
		if imm&(1<<20) != 0 {
			imm -= 1 << 21
		}
		address := uint64(int64(pc) + imm)
		s.add(address)
		s.registers[rd] = pageReference{address: address, valid: rd != 31, resolved: true}
	case 0x91000000: // 64-bit ADD/SUB immediate
		ref := s.registers[rn]
		if ref.valid {
			imm := int64(word >> 10 & 0xfff)
			if word&(1<<22) != 0 {
				imm <<= 12
			}
			if word&(1<<30) != 0 {
				imm = -imm
			}
			s.access(rn, imm, 1)
			ref.address = uint64(int64(ref.address) + imm)
			ref.resolved = true
		}
		s.forget(rd)
		s.registers[rd] = ref
	default:
		return false
	}
	return true
}

func (s *referenceScanner) loadStoreInstruction(word uint32) bool {
	if word&0x3a000000 == 0x28000000 {
		s.loadStorePair(word)
		return true
	}
	rd, rn := word&31, word>>5&31
	switch {
	case word&0x3b000000 == 0x39000000: // unsigned-immediate LDR/STR (including SIMD)
		scale := word >> 30
		if word&(1<<26) != 0 && word&(1<<23) != 0 {
			scale = 4
		}
		s.access(rn, int64(word>>10&0xfff)<<scale, 1<<scale)
		if word&(1<<26) == 0 && word&0x00c00000 != 0 {
			s.forget(rd)
		}
	case word&0x3b200000 == 0x38000000: // unscaled/pre/post-indexed load/store
		imm := int64(int32(word<<11) >> 23)
		mode := word >> 10 & 3
		if mode == 1 { // post-index uses the original address
			s.access(rn, 0, 16)
		} else {
			s.access(rn, imm, 16)
		}
		if (mode == 1 || mode == 3) && s.registers[rn].valid {
			s.registers[rn].address = uint64(int64(s.registers[rn].address) + imm)
		}
		if word&(1<<26) == 0 && word&0x00c00000 != 0 {
			s.forget(rd)
		}
	default:
		return false
	}
	return true
}

func (s *referenceScanner) loadStorePair(word uint32) {
	rd, rn := word&31, word>>5&31
	scale := uint32(2) + word>>31
	if word&(1<<26) != 0 {
		scale = 2 + word>>30
	}
	immediate := int64(int32(word<<10)>>25) << scale
	mode := word >> 23 & 3
	if mode == 1 {
		s.access(rn, 0, 2<<scale)
	} else {
		s.access(rn, immediate, 2<<scale)
	}
	if (mode == 1 || mode == 3) && s.registers[rn].valid {
		s.registers[rn].address = uint64(int64(s.registers[rn].address) + immediate)
	}
	if word&(1<<26) == 0 && word&(1<<22) != 0 {
		s.forget(rd)
		s.forget(word >> 10 & 31)
	}
}

func (s *referenceScanner) controlInstruction(word uint32) bool {
	switch {
	case word&0x1f800000 == 0x12800000: // MOVN/MOVZ/MOVK immediate
		s.forget(word & 31)
	case word == 0xd503201f: // NOP
	case word&0x1c000000 == 0x14000000: // branch, exception, or system instruction
		s.flush()
	default:
		return false
	}
	return true
}

package machimage

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/blacktop/go-macho/types"

	"github.com/majd/hermes/internal/machoutil"
)

type threadedStart struct {
	segment int
	offset  uint64
}

type threadedBindState struct {
	segmentIndex  int
	segmentOffset uint64
	threaded      bool
	starts        []threadedStart
	ordinals      []types.Bind
	binding       types.Bind
}

func (i *Image) threadedStarts() ([]threadedStart, []types.Bind, error) {
	info := i.file.DyldInfo()
	if info == nil {
		if only := i.file.DyldInfoOnly(); only != nil {
			info = &only.DyldInfo
		}
	}
	if info == nil || info.BindSize == 0 {
		return nil, nil, nil
	}
	end := uint64(info.BindOff) + uint64(info.BindSize)
	if end > uint64(len(i.data)) {
		return nil, nil, errors.New("bind opcodes exceed image")
	}
	reader := bytes.NewReader(i.data[info.BindOff:end])
	state := threadedBindState{segmentIndex: -1, binding: types.Bind{Type: types.BIND_TYPE_POINTER}}
	for reader.Len() > 0 {
		op, err := reader.ReadByte()
		if err != nil {
			return nil, nil, fmt.Errorf("read bind opcode: %w", err)
		}
		done, err := state.apply(reader, op&types.BIND_OPCODE_MASK, op&types.BIND_IMMEDIATE_MASK)
		if err != nil {
			return nil, nil, err
		}
		if done {
			break
		}
	}
	return state.starts, state.ordinals, nil
}

func (s *threadedBindState) apply(reader *bytes.Reader, opcode, immediate byte) (bool, error) {
	var err error
	switch opcode {
	case types.BIND_OPCODE_DONE:
		return true, nil
	case types.BIND_OPCODE_SET_DYLIB_ORDINAL_IMM, types.BIND_OPCODE_SET_DYLIB_SPECIAL_IMM:
	case types.BIND_OPCODE_SET_DYLIB_ORDINAL_ULEB:
		_, err = readULEB(reader)
	case types.BIND_OPCODE_SET_SYMBOL_TRAILING_FLAGS_IMM:
		s.binding.Name, err = readCString(reader)
		s.binding.Flags = immediate
	case types.BIND_OPCODE_SET_TYPE_IMM:
		s.binding.Type = immediate
	case types.BIND_OPCODE_SET_ADDEND_SLEB:
		s.binding.Addend, err = readSLEB(reader)
	case types.BIND_OPCODE_SET_SEGMENT_AND_OFFSET_ULEB:
		s.segmentIndex = int(immediate)
		s.segmentOffset, err = readULEB(reader)
	case types.BIND_OPCODE_ADD_ADDR_ULEB:
		var delta uint64
		delta, err = readULEB(reader)
		s.segmentOffset += delta
	default:
		err = s.applyBinding(reader, opcode, immediate)
	}
	return false, err
}

func (s *threadedBindState) applyBinding(reader *bytes.Reader, opcode, immediate byte) error {
	switch opcode {
	case types.BIND_OPCODE_DO_BIND:
		if s.threaded {
			s.ordinals = append(s.ordinals, s.binding)
		} else {
			s.segmentOffset += pointerSize
		}
	case types.BIND_OPCODE_DO_BIND_ADD_ADDR_ULEB:
		delta, err := readULEB(reader)
		s.segmentOffset += pointerSize + delta
		return err
	case types.BIND_OPCODE_DO_BIND_ADD_ADDR_IMM_SCALED:
		s.segmentOffset += pointerSize + uint64(immediate)*pointerSize
	case types.BIND_OPCODE_DO_BIND_ULEB_TIMES_SKIPPING_ULEB:
		count, err := readULEB(reader)
		if err != nil {
			return err
		}
		skip, err := readULEB(reader)
		s.segmentOffset += count * (pointerSize + skip)
		return err
	case types.BIND_OPCODE_THREADED:
		return s.applyThreaded(reader, immediate)
	}
	return nil
}

func (s *threadedBindState) applyThreaded(reader *bytes.Reader, immediate byte) error {
	switch immediate {
	case types.BIND_SUBOPCODE_THREADED_SET_BIND_ORDINAL_TABLE_SIZE_ULEB:
		_, err := readULEB(reader)
		s.threaded = true
		return err
	case types.BIND_SUBOPCODE_THREADED_APPLY:
		if s.segmentIndex < 0 {
			return errors.New("threaded apply has no segment")
		}
		s.starts = append(s.starts, threadedStart{segment: s.segmentIndex, offset: s.segmentOffset})
		return nil
	default:
		return fmt.Errorf("unknown threaded bind subopcode %#x", immediate)
	}
}

func readULEB(reader *bytes.Reader) (uint64, error) {
	var value uint64
	for shift := uint(0); shift < 64; shift += 7 {
		item, err := reader.ReadByte()
		if err != nil {
			return 0, fmt.Errorf("read ULEB128 byte: %w", err)
		}
		value |= uint64(item&0x7f) << shift
		if item&0x80 == 0 {
			return value, nil
		}
	}
	return 0, errors.New("ULEB128 overflows")
}

func readSLEB(reader *bytes.Reader) (int64, error) {
	var value int64
	for shift := uint(0); shift < 64; shift += 7 {
		item, err := reader.ReadByte()
		if err != nil {
			return 0, fmt.Errorf("read SLEB128 byte: %w", err)
		}
		value |= int64(item&0x7f) << shift
		if item&0x80 == 0 {
			if shift < 63 && item&0x40 != 0 {
				value |= ^int64(0) << (shift + 7)
			}
			return value, nil
		}
	}
	return 0, errors.New("SLEB128 overflows")
}

func readCString(reader *bytes.Reader) (string, error) {
	var value []byte
	for {
		item, err := reader.ReadByte()
		if err != nil {
			return "", fmt.Errorf("read C string byte: %w", err)
		}
		if item == 0 {
			return string(value), nil
		}
		value = append(value, item)
	}
}

func (i *Image) relocateThreaded(loadBase uint64, resolve func(string) (uint64, error)) error {
	for _, start := range i.threaded {
		if start.segment < 0 || start.segment >= len(i.segments) {
			return fmt.Errorf("threaded fixup references segment %d in %s", start.segment, i.name)
		}
		item := i.segments[start.segment]
		offset := start.offset
		for {
			if offset > item.Filesz-pointerSize {
				return fmt.Errorf("threaded fixup at %#x exceeds segment %s in %s", offset, item.Name, i.name)
			}
			fileOffset := item.Offset + offset
			raw := i.pointerAt(fileOffset)
			value, err := i.threadedPointer(raw, loadBase, resolve)
			if err != nil {
				return err
			}
			if err := i.putPointer(fileOffset, value); err != nil {
				return err
			}
			next := (raw >> 51) & 0x7ff
			if next == 0 {
				break
			}
			offset += next * pointerSize
		}
	}
	return nil
}

func (i *Image) threadedPointer(raw, loadBase uint64, resolve func(string) (uint64, error)) (uint64, error) {
	if raw&(uint64(1)<<62) != 0 {
		return i.threadedBinding(raw, resolve)
	}
	target := raw & ((uint64(1) << 43) - 1)
	if raw&(uint64(1)<<63) != 0 {
		target = raw & 0xffffffff
	} else {
		target |= raw >> 43 & 0xff << 56
		if target < i.base {
			return 0, fmt.Errorf("threaded rebase target %#x precedes base in %s", target, i.name)
		}
		target -= i.base
	}
	value, overflow := machoutil.Add(loadBase, target)
	if overflow {
		return 0, fmt.Errorf("threaded rebase overflows in %s", i.name)
	}
	return value, nil
}

func (i *Image) threadedBinding(raw uint64, resolve func(string) (uint64, error)) (uint64, error) {
	ordinal := raw & 0xffff
	if ordinal >= uint64(len(i.ordinals)) {
		return 0, fmt.Errorf("threaded bind ordinal %d exceeds imports in %s", ordinal, i.name)
	}
	binding := i.ordinals[ordinal]
	address, err := resolve(binding.Name)
	if err != nil {
		return 0, fmt.Errorf("resolve %s for %s: %w", binding.Name, i.name, err)
	}
	addend := binding.Addend
	if raw&(uint64(1)<<63) == 0 {
		pointerAddend := int64(raw>>32) & 0x7ffff
		if pointerAddend&0x40000 != 0 {
			pointerAddend |= ^int64(0x7ffff)
		}
		addend += pointerAddend
	}
	value, err := machoutil.AddSigned(address, addend)
	if err != nil {
		return 0, fmt.Errorf("apply addend for %s in %s: %w", binding.Name, i.name, err)
	}
	return value, nil
}

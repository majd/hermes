package machine

import (
	"errors"
	"fmt"
	"math"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/unicorn"
)

func (s *shims) objcMsgSend() error {
	selectorAddress, err := s.argument(1)
	if err != nil {
		return err
	}
	selector, err := s.readCString(selectorAddress)
	if err != nil {
		return err
	}
	if selector == keyedMessage {
		return s.setResult(fakeHandle)
	}
	return s.setResult(0)
}

func (s *shims) open() error {
	pathAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	path, err := s.readCString(pathAddress)
	if err != nil {
		return err
	}
	flags, err := s.argument(1)
	if err != nil {
		return err
	}
	if path == "/var/db" || path == "/var/setup" {
		return s.setResult(4)
	}
	if isADIStatePath(path) {
		if _, exists := s.adiFiles[path]; !exists {
			if flags&0x200 == 0 { // O_CREAT
				return s.returnMinusOne()
			}
			s.adiFiles[path] = []byte{}
		}
		s.adiPath = path
		s.adiOffset = 0
		return s.setResult(adiFile)
	}
	if path == icxsPath {
		s.icxsOffset = 0
		return s.setResult(coreFPFile)
	}
	return s.returnMinusOne()
}

func (s *shims) fstat() error {
	descriptor, err := s.argument(0)
	if err != nil {
		return err
	}
	if descriptor != adiFile {
		return s.returnMinusOne()
	}
	result, err := s.argument(1)
	if err != nil {
		return err
	}
	if err := s.engine.MemWrite(result, make([]byte, 144)); err != nil {
		return fmt.Errorf("clear guest stat: %w", err)
	}
	if err := s.engine.MemWrite(result+4, []byte{0x80, 0x81}); err != nil {
		return fmt.Errorf("write guest file mode: %w", err)
	}
	if err := s.writeUint64(result+96, uint64(len(s.adiFiles[s.adiPath]))); err != nil {
		return err
	}
	return s.setResult(0)
}

func (s *shims) ftruncate() error {
	descriptor, err := s.argument(0)
	if err != nil {
		return err
	}
	if descriptor != adiFile {
		return s.returnMinusOne()
	}
	length, err := s.argument(1)
	if err != nil {
		return err
	}
	if length > 1<<20 {
		return s.returnMinusOne()
	}
	data := s.adiFiles[s.adiPath]
	if length <= uint64(len(data)) {
		data = data[:length]
	} else {
		data = append(data, make([]byte, int(length)-len(data))...)
	}
	s.adiFiles[s.adiPath] = data
	if s.adiOffset > len(data) {
		s.adiOffset = len(data)
	}
	return s.setResult(0)
}

func (s *shims) pthreadOnce() error {
	control, err := s.argument(0)
	if err != nil {
		return err
	}
	initializer, err := s.argument(1)
	if err != nil {
		return err
	}
	value, err := s.readUint64(control)
	if err != nil {
		return err
	}
	if value == 0 || value == 0x4f4e4345 {
		return s.setResult(0)
	}
	if err := s.writeUint64(control, 0x4f4e4345); err != nil {
		return err
	}
	return s.invokeCallback(initializer)
}

func (s *shims) procPIDPath() error {
	buffer, err := s.argument(1)
	if err != nil {
		return err
	}
	size, err := s.argument(2)
	if err != nil {
		return err
	}
	path := []byte(pins.CommerceVirtualPath + "\x00")
	if buffer == 0 || size < uint64(len(path)) {
		return s.returnMinusOne()
	}
	if err := s.engine.MemWrite(buffer, path); err != nil {
		return fmt.Errorf("write guest process path: %w", err)
	}
	return s.setResult(uint64(len(path) - 1))
}

func (s *shims) dispatchOnce() error {
	predicate, err := s.argument(0)
	if err != nil {
		return err
	}
	block, err := s.argument(1)
	if err != nil {
		return err
	}
	value, err := s.readUint64(predicate)
	if err != nil {
		return err
	}
	if value == math.MaxUint64 {
		return s.setResult(0)
	}
	if err := s.writeUint64(predicate, math.MaxUint64); err != nil {
		return err
	}
	initializer, err := s.readUint64(block + 16)
	if err != nil {
		return err
	}
	if err := s.engine.RegWrite(unicorn.RegX0, block); err != nil {
		return fmt.Errorf("write dispatch block argument: %w", err)
	}
	return s.invokeCallback(initializer)
}

func (s *shims) invokeCallback(initializer uint64) error {
	returnAddress, err := s.engine.RegRead(unicorn.RegLR)
	if err != nil {
		return fmt.Errorf("read guest return register: %w", err)
	}
	s.callbackReturns = append(s.callbackReturns, returnAddress)
	completion := s.symbols["callback.complete"]
	if err := s.engine.RegWrite(unicorn.RegLR, completion); err != nil {
		return fmt.Errorf("write callback return register: %w", err)
	}
	if err := s.engine.RegWrite(unicorn.RegPC, initializer); err != nil {
		return fmt.Errorf("write callback instruction register: %w", err)
	}
	return nil
}

func (s *shims) callbackComplete() error {
	if len(s.callbackReturns) == 0 {
		return errors.New("guest callback completion has no return address")
	}
	last := len(s.callbackReturns) - 1
	returnAddress := s.callbackReturns[last]
	s.callbackReturns = s.callbackReturns[:last]
	if err := s.engine.RegWrite(unicorn.RegLR, returnAddress); err != nil {
		return fmt.Errorf("restore guest return register: %w", err)
	}
	return s.setResult(0)
}

func (s *shims) read() error {
	descriptor, err := s.argument(0)
	if err != nil {
		return err
	}
	buffer, err := s.argument(1)
	if err != nil {
		return err
	}
	requested, err := s.argument(2)
	if err != nil {
		return err
	}
	if descriptor == adiFile {
		size, sizeErr := checkedSize(requested)
		if sizeErr != nil {
			return sizeErr
		}
		data := s.adiFiles[s.adiPath]
		remaining := len(data) - s.adiOffset
		if size > remaining {
			size = remaining
		}
		if size != 0 {
			if err := s.engine.MemWrite(buffer, data[s.adiOffset:s.adiOffset+size]); err != nil {
				return fmt.Errorf("write ADI state to guest: %w", err)
			}
			s.adiOffset += size
		}
		return s.setResult(uint64(size))
	}
	if descriptor != coreFPFile {
		return s.returnMinusOne()
	}
	size, err := checkedSize(requested)
	if err != nil {
		return err
	}
	remaining := len(s.icxs) - s.icxsOffset
	if size > remaining {
		size = remaining
	}
	if size != 0 {
		if err := s.engine.MemWrite(buffer, s.icxs[s.icxsOffset:s.icxsOffset+size]); err != nil {
			return fmt.Errorf("write guest ICXS data: %w", err)
		}
		s.icxsOffset += size
	}
	return s.setResult(uint64(size))
}

func (s *shims) write() error {
	descriptor, err := s.argument(0)
	if err != nil {
		return err
	}
	if descriptor != adiFile {
		return s.returnMinusOne()
	}
	buffer, err := s.argument(1)
	if err != nil {
		return err
	}
	requested, err := s.argument(2)
	if err != nil {
		return err
	}
	size, err := checkedSize(requested)
	if err != nil {
		return err
	}
	data, err := s.engine.MemRead(buffer, uint64(size))
	if err != nil {
		return fmt.Errorf("read ADI state from guest: %w", err)
	}
	state := s.adiFiles[s.adiPath]
	end := s.adiOffset + size
	if end > len(state) {
		state = append(state, make([]byte, end-len(state))...)
	}
	copy(state[s.adiOffset:end], data)
	s.adiFiles[s.adiPath] = state
	s.adiOffset = end
	return s.setResult(uint64(size))
}

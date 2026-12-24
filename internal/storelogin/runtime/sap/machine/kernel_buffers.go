package machine

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (s *shims) newKernelBufferDescriptor() error {
	capacity, err := s.argument(2)
	if err != nil {
		return err
	}
	if capacity == 0 || capacity > maxGuestTransfer {
		return s.setResult(0)
	}
	buffer, err := s.allocateAligned(capacity, 16)
	if err != nil {
		return err
	}
	if err := s.engine.MemWrite(buffer, make([]byte, capacity)); err != nil {
		return fmt.Errorf("initialize kernel buffer: %w", err)
	}
	return s.createKernelBufferDescriptor(buffer, capacity)
}

func (s *shims) newKernelBufferDescriptorAt() error {
	buffer, err := s.argument(0)
	if err != nil {
		return err
	}
	capacity, err := s.argument(1)
	if err != nil {
		return err
	}
	if buffer == 0 || capacity == 0 || capacity > maxGuestTransfer {
		return s.setResult(0)
	}
	return s.createKernelBufferDescriptor(buffer, capacity)
}

func (s *shims) createKernelBufferDescriptor(buffer, capacity uint64) error {
	if s.bufferVtable == 0 {
		stubs, err := s.kernelBufferStubs()
		if err != nil {
			return err
		}
		vtable := make([]byte, 0x1000)
		for offset := 0; offset < len(vtable); offset += 8 {
			binary.LittleEndian.PutUint64(vtable[offset:offset+8], stubs[0])
		}
		for offset, index := range map[int]int{0x28: 6, 0xc8: 4, 0xd0: 5, 0xd8: 1, 0xe0: 2, 0x148: 3, 0x218: 1, 0x220: 2, 0x308: 3} {
			binary.LittleEndian.PutUint64(vtable[offset:offset+8], stubs[index])
		}
		s.bufferVtable, err = s.addData("kernel.iobuffer.vtable", vtable)
		if err != nil {
			return err
		}
	}
	descriptor, err := s.allocate(24)
	if err != nil {
		return err
	}
	if err := s.writeUint64(descriptor, s.bufferVtable); err != nil {
		return err
	}
	if err := s.writeUint64(descriptor+8, buffer); err != nil {
		return err
	}
	if err := s.writeUint64(descriptor+16, capacity); err != nil {
		return err
	}
	return s.setResult(descriptor)
}

func (s *shims) kernelBufferStubs() ([7]uint64, error) {
	functions := []struct {
		name    string
		handler shimHandler
	}{{"$IOBufferMemoryDescriptor.unhandled", s.unsupportedKernelBufferMethod}, {"$IOBufferMemoryDescriptor.prepare", s.kernelBufferPrepare}, {"$IOBufferMemoryDescriptor.complete", s.returnZero}, {"$IOBufferMemoryDescriptor.getVirtualAddress", s.kernelBufferAddress}, {"$IOMemoryDescriptor.readBytes", s.kernelBufferRead}, {"$IOMemoryDescriptor.writeBytes", s.kernelBufferWrite}, {"$IOBufferMemoryDescriptor.release", s.returnZero}}
	var stubs [7]uint64
	for index, function := range functions {
		address, err := s.addFunction(function.name, function.handler)
		if err != nil {
			return stubs, err
		}
		stubs[index] = address
	}
	return stubs, nil
}

func (s *shims) unsupportedKernelBufferMethod() error {
	caller, _ := s.engine.RegRead(unicorn.RegLR)
	return fmt.Errorf("unsupported IOMemoryDescriptor virtual method from %#x", caller)
}

func (s *shims) kernelBufferPrepare() error {
	descriptor, err := s.argument(0)
	if err != nil {
		return err
	}
	buffer, err := s.readUint64(descriptor + 8)
	if err != nil {
		return err
	}
	capacity, err := s.readUint64(descriptor + 16)
	if err != nil {
		return err
	}
	if buffer == 0 || capacity == 0 || capacity > maxGuestTransfer {
		return s.setResult(3)
	}
	return s.setResult(0)
}

func (s *shims) kernelBufferAddress() error {
	descriptor, err := s.argument(0)
	if err != nil {
		return err
	}
	address, err := s.readUint64(descriptor + 8)
	if err != nil {
		return err
	}
	return s.setResult(address)
}

func (s *shims) kernelBufferRead() error {
	return s.transferKernelBuffer(false)
}

func (s *shims) kernelBufferWrite() error {
	return s.transferKernelBuffer(true)
}

func (s *shims) transferKernelBuffer(write bool) error {
	descriptor, err := s.argument(0)
	if err != nil {
		return err
	}
	offset, err := s.argument(1)
	if err != nil {
		return err
	}
	address, err := s.argument(2)
	if err != nil {
		return err
	}
	length, err := s.argument(3)
	if err != nil {
		return err
	}
	buffer, err := s.readUint64(descriptor + 8)
	if err != nil {
		return err
	}
	capacity, err := s.readUint64(descriptor + 16)
	if err != nil {
		return err
	}
	if offset > capacity || length > capacity-offset || length > maxGuestTransfer {
		return s.setResult(0)
	}
	source, destination := buffer+offset, address
	if write {
		source, destination = address, buffer+offset
	}
	data, err := s.engine.MemRead(source, length)
	if err != nil {
		return fmt.Errorf("read kernel buffer transfer: %w", err)
	}
	if err := s.engine.MemWrite(destination, data); err != nil {
		return fmt.Errorf("write kernel buffer transfer: %w", err)
	}
	return s.setResult(length)
}

func (s *shims) ioAESPerform() error {
	arguments, err := s.ioAESArguments()
	if err != nil {
		return err
	}
	length := arguments[3]
	if length == 0 || length > maxGuestTransfer || length%16 != 0 {
		return s.setResult(3)
	}
	sourceBase, sourceCapacity, err := s.kernelBuffer(arguments[1])
	if err != nil {
		return err
	}
	destinationBase, destinationCapacity, err := s.kernelBuffer(arguments[2])
	if err != nil {
		return err
	}
	destinationOffset := arguments[8]
	if !validIOAESRange(arguments[7], sourceCapacity, destinationOffset, destinationCapacity, length) {
		return s.setResult(3)
	}
	source, iv, key, err := s.readIOAESData(sourceBase+arguments[7], arguments[4], arguments[6], length)
	if err != nil {
		return fmt.Errorf("read IOAES key data: %w", err)
	}
	destination, outputIV, err := emulateIOAES(source, iv, uint32(arguments[5]), key)
	if err != nil {
		return err
	}
	if len(destination) != len(source) || len(outputIV) != 16 {
		return errors.New("emulated IOAES returned invalid output")
	}
	if err := s.writeIOAESData(destinationBase+destinationOffset, arguments[4], destination, outputIV); err != nil {
		return err
	}
	return s.setResult(0)
}

func validIOAESRange(sourceOffset, sourceCapacity, destinationOffset, destinationCapacity, length uint64) bool {
	return sourceOffset <= sourceCapacity && length <= sourceCapacity-sourceOffset && destinationOffset <= destinationCapacity && length <= destinationCapacity-destinationOffset
}

func (s *shims) readIOAESData(sourceAddress, ivAddress, keyAddress, length uint64) ([]byte, []byte, []byte, error) {
	source, err := s.engine.MemRead(sourceAddress, length)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read IOAES input: %w", err)
	}
	iv, err := s.engine.MemRead(ivAddress, 16)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read IOAES initialization vector: %w", err)
	}
	key, err := s.engine.MemRead(keyAddress, 40)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read IOAES key data: %w", err)
	}
	return source, iv, key, nil
}

func (s *shims) writeIOAESData(destinationAddress, ivAddress uint64, destination, outputIV []byte) error {
	if err := s.engine.MemWrite(destinationAddress, destination); err != nil {
		return fmt.Errorf("write IOAES output: %w", err)
	}
	if err := s.engine.MemWrite(ivAddress, outputIV); err != nil {
		return fmt.Errorf("write IOAES initialization vector: %w", err)
	}
	return nil
}

func (s *shims) ioAESArguments() ([9]uint64, error) {
	var arguments [9]uint64
	for index := range arguments {
		value, err := s.argument(index)
		if err != nil {
			return arguments, err
		}
		arguments[index] = value
	}
	return arguments, nil
}

func (s *shims) kernelBuffer(descriptor uint64) (uint64, uint64, error) {
	base, err := s.readUint64(descriptor + 8)
	if err != nil {
		return 0, 0, err
	}
	capacity, err := s.readUint64(descriptor + 16)
	return base, capacity, err
}

func (s *shims) ioServiceOpen() error {
	connection, err := s.argument(3)
	if err != nil {
		return err
	}
	if connection != 0 {
		if err := s.writeUint32(connection, 7); err != nil {
			return err
		}
	}
	return s.setResult(0)
}

func (s *shims) ioRegistryEntryGetParentEntry() error {
	parent, err := s.argument(2)
	if err != nil {
		return err
	}
	if parent == 0 {
		return errors.New("parent registry entry output is null")
	}
	if err := s.writeUint32(parent, math.MaxUint32); err != nil {
		return err
	}
	return s.setResult(0)
}

func (s *shims) ioServiceGetMatchingServices() error {
	iterator, err := s.argument(2)
	if err != nil {
		return err
	}
	if iterator == 0 {
		return errors.New("matching services iterator output is null")
	}
	s.iterator = 0
	if err := s.writeUint32(iterator, math.MaxUint32); err != nil {
		return err
	}
	return s.setResult(0)
}

func (s *shims) compareAndSwap32() error {
	oldValue, err := s.argument(0)
	if err != nil {
		return err
	}
	newValue, err := s.argument(1)
	if err != nil {
		return err
	}
	address, err := s.argument(2)
	if err != nil {
		return err
	}
	current, err := s.readUint32(address)
	if err != nil {
		return err
	}
	if current != uint32(oldValue) {
		return s.setResult(0)
	}
	if err := s.writeUint32(address, uint32(newValue)); err != nil {
		return err
	}
	return s.setResult(1)
}

func (s *shims) errorPointer() error {
	return s.setResult(s.errno)
}

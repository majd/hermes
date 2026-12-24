package fairplayiokit

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"
)

func (r *emulatedRuntime) aesDecryptCBC(arguments [8]uint64) (uint64, error) {
	context, err := r.engine.MemRead(arguments[4], 36)
	if err != nil {
		return ^uint64(0), fmt.Errorf("read AES context: %w", err)
	}
	keyLength := binary.LittleEndian.Uint32(context)
	if keyLength != 16 && keyLength != 24 && keyLength != 32 {
		return ^uint64(0), errors.New("invalid AES context")
	}
	block, err := aes.NewCipher(context[4 : 4+keyLength])
	if err != nil {
		return ^uint64(0), fmt.Errorf("create AES cipher: %w", err)
	}
	length := arguments[2] * aes.BlockSize
	if length > maximumShimTransfer {
		return ^uint64(0), errors.New("AES input is too large")
	}
	input, err := r.engine.MemRead(arguments[0], length)
	if err != nil {
		return ^uint64(0), fmt.Errorf("read AES input: %w", err)
	}
	iv, err := r.engine.MemRead(arguments[1], aes.BlockSize)
	if err != nil {
		return ^uint64(0), fmt.Errorf("read AES IV: %w", err)
	}
	output := make([]byte, length)
	mode := cipher.NewCBCDecrypter(block, iv)
	mode.CryptBlocks(output, input)
	if err := r.engine.MemWrite(arguments[3], output); err != nil {
		return ^uint64(0), fmt.Errorf("write AES output: %w", err)
	}
	return 0, nil
}

func (r *emulatedRuntime) waitForService(nameAddress uint64) (uint64, error) {
	name, err := r.readCString(nameAddress, 1024)
	if err != nil {
		return 0, err
	}
	if name != "IOAESAccelerator" {
		return 0, nil
	}
	retain, err := r.stub("$OSObject.retain")
	if err != nil {
		return 0, err
	}
	performAES, err := r.stub("$IOAESAccelerator.performAES")
	if err != nil {
		return 0, err
	}
	if r.aesVtable == 0 {
		vtable := make([]byte, 0x900)
		binary.LittleEndian.PutUint64(vtable[4*8:5*8], retain)
		binary.LittleEndian.PutUint64(vtable[0x550:0x558], performAES)
		binary.LittleEndian.PutUint64(vtable[0x890:0x898], performAES)
		r.aesVtable, err = r.copyShimData(vtable)
		if err != nil {
			return 0, err
		}
	}
	object := make([]byte, 16)
	binary.LittleEndian.PutUint64(object, r.aesVtable)
	return r.copy(object)
}

func (r *emulatedRuntime) newBufferDescriptor(capacity uint64) (uint64, error) {
	bufferAddress, err := r.allocate(capacity, 16)
	if err != nil {
		return 0, err
	}
	return r.newBufferDescriptorAt(bufferAddress, capacity)
}

func (r *emulatedRuntime) newBufferDescriptorAt(bufferAddress, capacity uint64) (uint64, error) {
	if bufferAddress == 0 || capacity == 0 || capacity > maximumShimTransfer {
		return 0, errors.New("invalid IOMemoryDescriptor address range")
	}
	stubs, err := r.bufferDescriptorStubs()
	if err != nil {
		return 0, err
	}
	if r.bufferVtable == 0 {
		vtable := make([]byte, 0x1000)
		for offset := 0; offset < len(vtable); offset += 8 {
			binary.LittleEndian.PutUint64(vtable[offset:offset+8], stubs[0])
		}
		for offset, index := range map[int]int{0x218: 1, 0x220: 2, 0x308: 3, 0x28: 6, 0xc8: 4, 0xd0: 5, 0xd8: 1, 0xe0: 2, 0x148: 3} {
			binary.LittleEndian.PutUint64(vtable[offset:offset+8], stubs[index])
		}
		r.bufferVtable, err = r.copyShimData(vtable)
		if err != nil {
			return 0, err
		}
	}
	descriptor := make([]byte, 24)
	binary.LittleEndian.PutUint64(descriptor[0:8], r.bufferVtable)
	binary.LittleEndian.PutUint64(descriptor[8:16], bufferAddress)
	binary.LittleEndian.PutUint64(descriptor[16:24], capacity)
	return r.copy(descriptor)
}

func (r *emulatedRuntime) bufferDescriptorStubs() ([7]uint64, error) {
	names := [...]string{"$IOBufferMemoryDescriptor.unhandled", "$IOBufferMemoryDescriptor.prepare", "$IOBufferMemoryDescriptor.complete", "$IOBufferMemoryDescriptor.getVirtualAddress", "$IOMemoryDescriptor.readBytes", "$IOMemoryDescriptor.writeBytes", "$OSObject.release"}
	values := [len(names)]uint64{}
	for index, name := range names {
		value, err := r.stub(name)
		if err != nil {
			return values, err
		}
		values[index] = value
	}
	return values, nil
}

func (r *emulatedRuntime) prepareBufferDescriptor(address uint64) (uint64, error) {
	descriptor, err := r.engine.MemRead(address, 24)
	if err != nil {
		return uint64(uint32(3)), fmt.Errorf("read buffer descriptor: %w", err)
	}
	buffer := binary.LittleEndian.Uint64(descriptor[8:16])
	capacity := binary.LittleEndian.Uint64(descriptor[16:24])
	if buffer == 0 || capacity == 0 || capacity > maximumShimTransfer {
		return uint64(uint32(3)), errors.New("invalid IOMemoryDescriptor")
	}
	return 0, nil
}

func (r *emulatedRuntime) memoryDescriptorRead(descriptorAddress, offset, destination, length uint64) (uint64, error) {
	buffer, err := r.memoryDescriptorRange(descriptorAddress, offset, length)
	if err != nil {
		return 0, err
	}
	source := buffer + offset
	data, err := r.engine.MemRead(source, length)
	if err != nil {
		data, err = r.host.readTaskMemory(source, length)
	}
	if err != nil {
		return 0, fmt.Errorf("read descriptor %#x buffer %#x offset %#x length %#x: %w", descriptorAddress, buffer, offset, length, err)
	}
	if err := r.engine.MemWrite(destination, data); err != nil {
		return 0, fmt.Errorf("write descriptor destination %#x: %w", destination, err)
	}
	return length, nil
}

func (r *emulatedRuntime) memoryDescriptorWrite(descriptorAddress, offset, source, length uint64) (uint64, error) {
	buffer, err := r.memoryDescriptorRange(descriptorAddress, offset, length)
	if err != nil {
		return 0, err
	}
	data, err := r.engine.MemRead(source, length)
	if err != nil {
		return 0, fmt.Errorf("read descriptor source %#x: %w", source, err)
	}
	destination := buffer + offset
	if err := r.engine.MemWrite(destination, data); err != nil {
		if err := r.host.writeTaskMemory(destination, data); err != nil {
			return 0, fmt.Errorf("write descriptor %#x buffer %#x offset %#x length %#x: %w", descriptorAddress, buffer, offset, length, err)
		}
	}
	return length, nil
}

func (r *emulatedRuntime) memoryDescriptorRange(descriptorAddress, offset, length uint64) (uint64, error) {
	descriptor, err := r.engine.MemRead(descriptorAddress, 24)
	if err != nil {
		return 0, fmt.Errorf("read IOMemoryDescriptor: %w", err)
	}
	buffer := binary.LittleEndian.Uint64(descriptor[8:16])
	capacity := binary.LittleEndian.Uint64(descriptor[16:24])
	if buffer == 0 || offset > capacity || length > capacity-offset || length > maximumShimTransfer {
		return 0, errors.New("IOMemoryDescriptor access is outside its range")
	}
	return buffer, nil
}

func (r *emulatedRuntime) bufferDescriptorAddress(address uint64) (uint64, error) {
	descriptor, err := r.engine.MemRead(address, 16)
	if err != nil {
		return 0, fmt.Errorf("read buffer descriptor: %w", err)
	}
	return binary.LittleEndian.Uint64(descriptor[8:16]), nil
}

func bytesRepeat(value byte, count int) []byte {
	data := make([]byte, count)
	for index := range data {
		data[index] = value
	}
	return data
}

func bytesIndexByte(data []byte, value byte) int {
	for index, item := range data {
		if item == value {
			return index
		}
	}
	return -1
}

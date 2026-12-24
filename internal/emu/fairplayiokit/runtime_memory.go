package fairplayiokit

import (
	"crypto/aes"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *emulatedRuntime) performAES(arguments [8]uint64) (uint64, error) {
	length := arguments[3]
	if length == 0 || length > maximumShimTransfer {
		return uint64(uint32(3)), errors.New("invalid IOAES input size")
	}
	sourceAddress, err := r.bufferDescriptorAddress(arguments[1])
	if err != nil {
		return uint64(uint32(3)), fmt.Errorf("read IOAES source descriptor: %w", err)
	}
	destinationAddress, err := r.bufferDescriptorAddress(arguments[2])
	if err != nil {
		return uint64(uint32(3)), fmt.Errorf("read IOAES destination descriptor: %w", err)
	}
	stackPointer, err := r.engine.RegRead(unicorn.RegARM64SP)
	if err != nil {
		return uint64(uint32(3)), fmt.Errorf("read IOAES stack pointer: %w", err)
	}
	stack, err := r.engine.MemRead(stackPointer, 8)
	if err != nil {
		return uint64(uint32(3)), fmt.Errorf("read IOAES destination offset: %w", err)
	}
	destinationOffset := binary.LittleEndian.Uint64(stack)
	source, err := r.engine.MemRead(sourceAddress+arguments[7], length)
	if err != nil {
		return uint64(uint32(3)), fmt.Errorf("read IOAES input: %w", err)
	}
	iv, err := r.engine.MemRead(arguments[4], aes.BlockSize)
	if err != nil {
		return uint64(uint32(3)), fmt.Errorf("read IOAES IV: %w", err)
	}
	keyData, err := r.engine.MemRead(arguments[6], 40)
	if err != nil {
		return uint64(uint32(3)), fmt.Errorf("read IOAES key descriptor: %w", err)
	}
	destination, outputIV, err := r.host.performAES(source, iv, uint32(arguments[5]), keyData)
	if err != nil {
		return uint64(uint32(3)), err
	}
	if uint64(len(destination)) != length {
		return uint64(uint32(3)), errors.New("IOAES returned an invalid output size")
	}
	if len(outputIV) != aes.BlockSize {
		return uint64(uint32(3)), errors.New("IOAES returned an invalid IV size")
	}
	if err := r.engine.MemWrite(destinationAddress+destinationOffset, destination); err != nil {
		return uint64(uint32(3)), fmt.Errorf("write IOAES output: %w", err)
	}
	if err := r.engine.MemWrite(arguments[4], outputIV); err != nil {
		return uint64(uint32(3)), fmt.Errorf("write IOAES IV: %w", err)
	}
	return 0, nil
}

func (r *emulatedRuntime) memoryCopy(destination, source, size uint64) (uint64, error) {
	if size > maximumShimTransfer {
		return 0, errors.New("copy is too large")
	}
	data, err := r.engine.MemRead(source, size)
	if err != nil {
		return 0, fmt.Errorf("read source: %w", err)
	}
	if err := r.engine.MemWrite(destination, data); err != nil {
		return 0, fmt.Errorf("write destination: %w", err)
	}
	return destination, nil
}

func (r *emulatedRuntime) typedAllocationSize(view uint64) (uint64, error) {
	const sizeOffset = uint64(44)
	data, err := r.engine.MemRead(view+sizeOffset, 4)
	if err != nil {
		return 0, fmt.Errorf("read typed allocation size: %w", err)
	}
	return uint64(binary.LittleEndian.Uint32(data) & 0x00ff_ffff), nil
}

func (r *emulatedRuntime) memorySet(destination uint64, value byte, size uint64) (uint64, error) {
	if size > maximumShimTransfer {
		return 0, errors.New("memory fill is too large")
	}
	data := bytesRepeat(value, int(size))
	if err := r.engine.MemWrite(destination, data); err != nil {
		return 0, fmt.Errorf("write destination: %w", err)
	}
	return destination, nil
}

func (r *emulatedRuntime) readCString(address, limit uint64) (string, error) {
	var output strings.Builder
	for position := uint64(0); position < limit; position += 256 {
		length := min(uint64(256), limit-position)
		data, err := r.engine.MemRead(address+position, length)
		if err != nil {
			return "", fmt.Errorf("read string: %w", err)
		}
		if index := bytesIndexByte(data, 0); index >= 0 {
			output.Write(data[:index])
			return output.String(), nil
		}
		output.Write(data)
	}
	return "", errors.New("unterminated string")
}

func (r *emulatedRuntime) random(address, size uint64) error {
	if size > maximumShimTransfer {
		return errors.New("random buffer is too large")
	}
	data := make([]byte, size)
	caller, _ := r.engine.RegRead(unicorn.RegARM64LR)
	tableAddress, _ := r.engine.RegRead(unicorn.RegARM64X0 + 22)
	r.randomCalls = append(r.randomCalls, runtimeRandomCall{address: address, size: size, startCounter: r.randomCounter, caller: caller, tableAddress: tableAddress})
	if size == 4 && r.randomCounter == 128 && r.randomWordOverride != nil {
		binary.LittleEndian.PutUint32(data, *r.randomWordOverride)
		r.randomCounter++
	} else if r.deterministicEntropy {
		for offset := 0; offset < len(data); {
			var counter [8]byte
			binary.LittleEndian.PutUint64(counter[:], r.randomCounter)
			digest := sha256.New()
			_, _ = digest.Write(r.randomSeed[:])
			_, _ = digest.Write(counter[:])
			block := digest.Sum(nil)
			offset += copy(data[offset:], block)
			r.randomCounter++
		}
	} else if _, err := cryptorand.Read(data); err != nil {
		return fmt.Errorf("generate random data: %w", err)
	}
	if err := r.engine.MemWrite(address, data); err != nil {
		return fmt.Errorf("write random data: %w", err)
	}
	return nil
}

func (r *emulatedRuntime) sysctl(arguments [8]uint64) (uint64, error) {
	name, err := r.readCString(arguments[0], 1024)
	if err != nil {
		return 0, err
	}
	if arguments[3] != 0 || arguments[4] != 0 {
		return ^uint64(0), errors.New("writing sysctl values is unsupported")
	}
	data, err := r.host.sysctl(name)
	if err != nil {
		return ^uint64(0), err
	}
	if arguments[2] == 0 {
		return ^uint64(0), errors.New("sysctl size pointer is nil")
	}
	sizeData, err := r.engine.MemRead(arguments[2], 8)
	if err != nil {
		return ^uint64(0), fmt.Errorf("read sysctl capacity: %w", err)
	}
	capacity := binary.LittleEndian.Uint64(sizeData)
	if arguments[1] != 0 {
		if capacity < uint64(len(data)) {
			return ^uint64(0), fmt.Errorf(
				"sysctl %s output buffer is too small: capacity %d, need %d",
				name,
				capacity,
				len(data),
			)
		}
		if err := r.engine.MemWrite(arguments[1], data); err != nil {
			return ^uint64(0), fmt.Errorf("write sysctl value: %w", err)
		}
	}
	binary.LittleEndian.PutUint64(sizeData, uint64(len(data)))
	if err := r.engine.MemWrite(arguments[2], sizeData); err != nil {
		return ^uint64(0), fmt.Errorf("write sysctl size: %w", err)
	}
	return 0, nil
}

func (r *emulatedRuntime) writeClock(secondsAddress, microsecondsAddress uint64) error {
	seconds := uint32(time.Now().Unix())
	microseconds := uint32(time.Now().Nanosecond() / 1000)
	if r.deterministicEntropy {
		const deterministicUnixTime = uint64(1791660000)
		seconds = uint32(deterministicUnixTime + r.clockCounter/1_000_000)
		microseconds = uint32(r.clockCounter % 1_000_000)
		r.clockCounter += 1000
	}
	data := make([]byte, 4)
	binary.LittleEndian.PutUint32(data, seconds)
	if err := r.engine.MemWrite(secondsAddress, data); err != nil {
		return fmt.Errorf("write clock seconds: %w", err)
	}
	binary.LittleEndian.PutUint32(data, microseconds)
	if err := r.engine.MemWrite(microsecondsAddress, data); err != nil {
		return fmt.Errorf("write clock microseconds: %w", err)
	}
	return nil
}

func (r *emulatedRuntime) hostGetSpecialPort(arguments [8]uint64) (uint64, error) {
	port, err := r.host.fairPlayPort(uint32(arguments[0]), int32(arguments[1]), int32(arguments[2]))
	if err != nil {
		return uint64(uint32(5)), err
	}
	data := make([]byte, 4)
	binary.LittleEndian.PutUint32(data, port)
	if err := r.engine.MemWrite(arguments[3], data); err != nil {
		return uint64(uint32(5)), fmt.Errorf("write FairPlay port: %w", err)
	}
	return 0, nil
}

func (r *emulatedRuntime) kmemAllocate(output, size uint64) (uint64, error) {
	address, err := r.allocate(size, 16)
	if err != nil {
		return uint64(uint32(3)), err
	}
	data := make([]byte, 8)
	binary.LittleEndian.PutUint64(data, address)
	if err := r.engine.MemWrite(output, data); err != nil {
		return uint64(uint32(3)), fmt.Errorf("write allocation address: %w", err)
	}
	return 0, nil
}

func (r *emulatedRuntime) vmMapCopyin(arguments [8]uint64) (uint64, error) {
	if arguments[2] > maximumShimTransfer {
		return uint64(uint32(3)), errors.New("vm_map_copyin is too large")
	}
	data, err := r.engine.MemRead(arguments[1], arguments[2])
	if err != nil {
		return uint64(uint32(3)), fmt.Errorf("read vm_map_copyin data: %w", err)
	}
	address, err := r.copy(data)
	if err != nil {
		return uint64(uint32(3)), err
	}
	output := make([]byte, 8)
	binary.LittleEndian.PutUint64(output, address)
	if err := r.engine.MemWrite(arguments[4], output); err != nil {
		return uint64(uint32(3)), fmt.Errorf("write vm_map_copyin address: %w", err)
	}
	return 0, nil
}

func (r *emulatedRuntime) vmMapCopyout(arguments [8]uint64) (uint64, error) {
	output := make([]byte, 8)
	binary.LittleEndian.PutUint64(output, arguments[2])
	if err := r.engine.MemWrite(arguments[1], output); err != nil {
		return uint64(uint32(3)), fmt.Errorf("write vm_map_copyout address: %w", err)
	}
	return 0, nil
}

func (r *emulatedRuntime) aesDecryptKey(keyAddress, keyLength, contextAddress uint64) (uint64, error) {
	if keyLength != 16 && keyLength != 24 && keyLength != 32 {
		return ^uint64(0), errors.New("invalid AES key length")
	}
	key, err := r.engine.MemRead(keyAddress, keyLength)
	if err != nil {
		return ^uint64(0), fmt.Errorf("read AES key: %w", err)
	}
	context := make([]byte, 36)
	binary.LittleEndian.PutUint32(context, uint32(keyLength))
	copy(context[4:], key)
	if err := r.engine.MemWrite(contextAddress, context); err != nil {
		return ^uint64(0), fmt.Errorf("write AES context: %w", err)
	}
	return 0, nil
}

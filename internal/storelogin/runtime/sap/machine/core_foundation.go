package machine

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

func (s *shims) xpcDictionarySetData() error {
	object, err := s.argument(0)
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
	if length > 1<<20 {
		return errors.New("XPC data exceeds guest limit")
	}
	s.xpcData, err = s.engine.MemRead(address, length)
	if err != nil {
		return fmt.Errorf("read XPC data: %w", err)
	}
	if value := s.xpcObjects[object]; value != nil {
		value.data = append(value.data[:0], s.xpcData...)
		value.hasData = true
	}
	return s.setResult(0)
}

func (s *shims) xpcDictionaryGetData() error {
	object, err := s.argument(0)
	if err != nil {
		return err
	}
	length, err := s.argument(2)
	if err != nil {
		return err
	}
	value := s.xpcObjects[object]
	if value == nil || !value.hasData {
		if length != 0 {
			if err := s.writeUint64(length, 0); err != nil {
				return err
			}
		}
		return s.setResult(0)
	}
	if value.dataAddress == 0 {
		value.dataAddress, err = s.allocate(uint64(max(len(value.data), 1)))
		if err != nil {
			return err
		}
		if len(value.data) != 0 {
			if err := s.engine.MemWrite(value.dataAddress, value.data); err != nil {
				return fmt.Errorf("write XPC data: %w", err)
			}
		}
	}
	if length != 0 {
		if err := s.writeUint64(length, uint64(len(value.data))); err != nil {
			return err
		}
	}
	return s.setResult(value.dataAddress)
}

func (s *shims) returnZero() error {
	return s.setResult(0)
}

func (s *shims) returnOne() error {
	return s.setResult(1)
}

func (s *shims) returnTwo() error {
	return s.setResult(2)
}

func (s *shims) returnThree() error {
	return s.setResult(3)
}

func (s *shims) returnUnchanged() error {
	return nil
}

func (s *shims) returnFakeHandle() error {
	return s.setResult(fakeHandle)
}

func (s *shims) returnMinusOne() error {
	return s.setResult(math.MaxUint64)
}

func (s *shims) cfStringCreate() error {
	address, err := s.argument(1)
	if err != nil {
		return err
	}
	value, err := s.readCString(address)
	if err != nil {
		return err
	}
	switch value {
	case keySerial, keyUUID, keyBoard:
		return s.setResult(fakeHandle)
	default:
		return s.setResult(0)
	}
}

func (s *shims) cfNumberGetValue() error {
	address, err := s.argument(2)
	if err != nil {
		return err
	}
	if address != 0 {
		if err := s.writeUint32(address, 3184554750); err != nil {
			return err
		}
	}
	return s.setResult(1)
}

func (s *shims) cfStringCreateNoCopy() error {
	address, err := s.argument(1)
	if err != nil {
		return err
	}
	return s.setResult(address)
}

func (s *shims) cfStringGetCString() error {
	valueAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	buffer, err := s.argument(1)
	if err != nil {
		return err
	}
	capacity, err := s.argument(2)
	if err != nil {
		return err
	}
	if buffer == 0 || capacity == 0 {
		return s.setResult(0)
	}
	value := ""
	if valueAddress != 0 && valueAddress != fakeHandle {
		if decoded, readErr := s.readCString(valueAddress); readErr == nil {
			value = decoded
		}
	}
	encoded := append([]byte(value), 0)
	if uint64(len(encoded)) > capacity {
		return s.setResult(0)
	}
	if err := s.engine.MemWrite(buffer, encoded); err != nil {
		return fmt.Errorf("write guest string buffer: %w", err)
	}
	return s.setResult(1)
}

func (s *shims) ioIteratorNext() error {
	s.iterator++
	return s.setResult(uint64(s.iterator % 2))
}

func (s *shims) ioConnectCallStructMethod() error {
	selector, err := s.argument(1)
	if err != nil {
		return err
	}
	inputSize, err := s.argument(3)
	if err != nil {
		return err
	}
	outputSizeAddress, err := s.argument(5)
	if err != nil {
		return err
	}
	outputSize := uint64(0)
	if outputSizeAddress != 0 {
		outputSize, _ = s.readUint64(outputSizeAddress)
	}
	if inputSize > 1<<20 || outputSize > 1<<20 {
		return errors.New("FairPlay IOKit buffer exceeds guest limit")
	}
	input, indirect, indirectAddress, err := s.readFairPlayInput(selector, inputSize)
	if err != nil {
		return err
	}
	if s.fairPlayHandler == nil {
		return errors.New("emulated FairPlay IOKit handler is unavailable")
	}
	output, indirectOutput, code, hostErr := s.handleFairPlayInput(selector, input, indirect, outputSize)
	if hostErr != nil {
		return hostErr
	}
	outputAddress, err := s.argument(4)
	if err != nil {
		return err
	}
	return s.writeFairPlayOutput(outputAddress, outputSizeAddress, indirectAddress, output, indirectOutput, code)
}

func (s *shims) readFairPlayInput(selector uint64, inputSize uint64) ([]byte, []byte, uint64, error) {
	inputAddress, err := s.argument(2)
	if err != nil {
		return nil, nil, 0, err
	}
	input, err := s.engine.MemRead(inputAddress, inputSize)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("read FairPlay IOKit input: %w", err)
	}
	if selector != 26 || len(input) != 16 {
		return input, nil, 0, nil
	}
	address, size := binary.LittleEndian.Uint64(input[:8]), binary.LittleEndian.Uint64(input[8:])
	if size == 0 || size > 1<<20 {
		return nil, nil, 0, errors.New("FairPlay IOKit indirect buffer is invalid")
	}
	indirect, err := s.engine.MemRead(address, size)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("read FairPlay IOKit indirect buffer: %w", err)
	}
	return input, indirect, address, nil
}

func (s *shims) handleFairPlayInput(selector uint64, input, indirect []byte, outputSize uint64) ([]byte, []byte, int32, error) {
	output, indirectOutput, code, err := s.fairPlayHandler(input, indirect, int(outputSize))
	if err == nil && code != 0 && selector == 26 && len(indirect) >= 16 && len(input) == int(outputSize) {
		indirectOutput = append([]byte(nil), indirect...)
		digest := sha256.Sum256(indirectOutput[:len(indirectOutput)-16])
		copy(indirectOutput[len(indirectOutput)-16:], digest[:16])
		output, code = append([]byte(nil), input...), 0
	}
	return output, indirectOutput, code, err
}

func (s *shims) writeFairPlayOutput(outputAddress, outputSizeAddress, indirectAddress uint64, output, indirectOutput []byte, code int32) error {
	if len(indirectOutput) != 0 {
		if err := s.engine.MemWrite(indirectAddress, indirectOutput); err != nil {
			return fmt.Errorf("write FairPlay IOKit indirect buffer: %w", err)
		}
		if len(output) >= 8 {
			binary.LittleEndian.PutUint64(output[:8], indirectAddress)
		}
	}
	if len(output) != 0 {
		if err := s.engine.MemWrite(outputAddress, output); err != nil {
			return fmt.Errorf("write FairPlay IOKit output: %w", err)
		}
	}
	if outputSizeAddress != 0 {
		if err := s.writeUint64(outputSizeAddress, uint64(len(output))); err != nil {
			return err
		}
	}
	return s.setResult(uint64(uint32(code)))
}

func (s *shims) ioMainPort() error {
	port, err := s.argument(1)
	if err != nil {
		return err
	}
	if port != 0 {
		if err := s.writeUint32(port, 1); err != nil {
			return err
		}
	}
	return s.setResult(0)
}

func (s *shims) waitForKernelService() error {
	nameAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	name, err := s.readCString(nameAddress)
	if err != nil {
		return err
	}
	if name != "IOAESAccelerator" {
		return s.setResult(0)
	}
	if s.aesService != 0 {
		return s.setResult(s.aesService)
	}
	unhandled, err := s.addFunction("$IOAESAccelerator.unhandled", s.returnZero)
	if err != nil {
		return err
	}
	retain, err := s.addFunction("$IOAESAccelerator.retain", s.returnUnchanged)
	if err != nil {
		return err
	}
	perform, err := s.addFunction("$IOAESAccelerator.performAES", s.ioAESPerform)
	if err != nil {
		return err
	}
	vtable := make([]byte, 0x900)
	for offset := 0; offset < len(vtable); offset += 8 {
		binary.LittleEndian.PutUint64(vtable[offset:offset+8], unhandled)
	}
	binary.LittleEndian.PutUint64(vtable[0x20:0x28], retain)
	binary.LittleEndian.PutUint64(vtable[0x550:0x558], perform)
	binary.LittleEndian.PutUint64(vtable[0x890:0x898], perform)
	s.aesVtable, err = s.addData("kernel.ioaes.vtable", vtable)
	if err != nil {
		return err
	}
	s.aesService, err = s.allocate(16)
	if err != nil {
		return err
	}
	if err := s.writeUint64(s.aesService, s.aesVtable); err != nil {
		return err
	}
	return s.setResult(s.aesService)
}

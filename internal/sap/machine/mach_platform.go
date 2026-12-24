package machine

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/unicorn"
)

func (s *shims) machMsg() error {
	if s.machTransport == nil {
		return errors.New("guest Mach transport is unavailable")
	}
	message, receiveSize, request, outOfLine, err := s.readMachRequest()
	if errors.Is(err, errInvalidMachMessage) {
		return s.setResult(4)
	}
	if err != nil {
		return err
	}
	response, err := s.machTransport(request, outOfLine)
	clear(outOfLine)
	if err != nil {
		return err
	}
	defer clear(response.Message)
	defer clear(response.OOL1)
	defer clear(response.OOL2)
	return s.writeMachResponse(message, receiveSize, response)
}

var errInvalidMachMessage = errors.New("invalid guest Mach message")

func (s *shims) readMachRequest() (uint64, uint64, []byte, []byte, error) {
	message, err := s.argument(0)
	if err != nil {
		return 0, 0, nil, nil, err
	}
	sendSize, err := s.argument(2)
	if err != nil {
		return 0, 0, nil, nil, err
	}
	receiveSize, err := s.argument(3)
	if err != nil {
		return 0, 0, nil, nil, err
	}
	if message == 0 || sendSize < 24 || sendSize > 0x1000 || receiveSize > 0x1000 {
		return 0, 0, nil, nil, errInvalidMachMessage
	}
	request, err := s.engine.MemRead(message, sendSize)
	if err != nil {
		return 0, 0, nil, nil, err
	}
	s.translateMachRequestPort(request)
	outOfLine, err := s.readMachRequestOOL(request)
	return message, receiveSize, request, outOfLine, err
}

func (s *shims) translateMachRequestPort(request []byte) {
	messageID := binary.LittleEndian.Uint32(request[20:24])
	if messageID != 1201 && messageID != 1202 {
		return
	}
	translated := binary.LittleEndian.Uint32(request[8:12])
	for source, local := range s.machPorts {
		if local == translated {
			binary.LittleEndian.PutUint32(request[8:12], source)
			return
		}
	}
}

func (s *shims) readMachRequestOOL(request []byte) ([]byte, error) {
	if binary.LittleEndian.Uint32(request[0:4])&0x80000000 == 0 || len(request) < 44 || binary.LittleEndian.Uint32(request[24:28]) == 0 {
		return nil, nil
	}
	if request[39] != 1 && request[39] != 3 {
		return nil, nil
	}
	address := binary.LittleEndian.Uint64(request[28:36])
	size := uint64(binary.LittleEndian.Uint32(request[40:44]))
	if address == 0 || size == 0 || size > 1<<20 {
		return nil, errors.New("guest Mach request has invalid out-of-line data")
	}
	return s.engine.MemRead(address, size)
}

func (s *shims) writeMachResponse(message, receiveSize uint64, response MachResponse) error {
	data := append([]byte(nil), response.Message...)
	if uint64(len(data)) > receiveSize || len(data) < 24 {
		return errors.New("guest Mach response has invalid size")
	}
	translate := machResponseNeedsReceiveTranslation(data)
	if translate {
		translateMachHeaderForReceive(data)
	}
	if err := s.patchMachDescriptors(data, translate, [][]byte{response.OOL1, response.OOL2}); err != nil {
		return err
	}
	if err := s.engine.MemWrite(message, data); err != nil {
		return err
	}
	return s.setResult(0)
}

func (s *shims) patchMachDescriptors(data []byte, translate bool, tools [][]byte) error {
	if binary.LittleEndian.Uint32(data[0:4])&0x80000000 == 0 || len(data) < 28 {
		return nil
	}
	count := binary.LittleEndian.Uint32(data[24:28])
	offset, toolIndex := 28, 0
	for range count {
		if offset+12 > len(data) {
			return errors.New("guest Mach response descriptor is truncated")
		}
		width, usedTool, err := s.patchMachDescriptor(data[offset:], translate, tools, toolIndex)
		if err != nil {
			return err
		}
		offset += width
		if usedTool {
			toolIndex++
		}
	}
	return nil
}

func (s *shims) patchMachDescriptor(data []byte, translate bool, tools [][]byte, toolIndex int) (int, bool, error) {
	switch data[11] {
	case 0:
		if translate {
			s.translateMachPortDescriptor(data)
		}
		return 12, false, nil
	case 1, 3:
		if len(data) < 16 || toolIndex >= len(tools) {
			return 0, false, errors.New("guest Mach out-of-line response is invalid")
		}
		return 16, true, s.writeMachOOLDescriptor(data, tools[toolIndex])
	default:
		return 0, false, errors.New("unsupported guest Mach response descriptor")
	}
}

func (s *shims) translateMachPortDescriptor(data []byte) {
	source := binary.LittleEndian.Uint32(data[:4])
	local, ok := s.machPorts[source]
	if !ok && source != 0 {
		local = s.nextMachPort
		s.nextMachPort++
		s.machPorts[source] = local
	}
	binary.LittleEndian.PutUint32(data[:4], local)
	data[10] = byte(receivedMachDisposition(uint32(data[10])))
}

func (s *shims) writeMachOOLDescriptor(data, tool []byte) error {
	address := uint64(0)
	if len(tool) != 0 {
		allocated, err := s.allocate(uint64(len(tool)))
		if err != nil {
			return err
		}
		if err := s.engine.MemWrite(allocated, tool); err != nil {
			return err
		}
		address = allocated
	}
	binary.LittleEndian.PutUint64(data[:8], address)
	binary.LittleEndian.PutUint32(data[12:16], uint32(len(tool)))
	return nil
}

func machResponseNeedsReceiveTranslation(message []byte) bool {
	bits := binary.LittleEndian.Uint32(message[0:4])
	return bits&0x1f != 0 && bits&0x1f00 == 0
}

func translateMachHeaderForReceive(message []byte) {
	bits := binary.LittleEndian.Uint32(message[0:4])
	remote, local := receivedMachDisposition(bits&0x1f), receivedMachDisposition((bits>>8)&0x1f)
	bits = bits&^0x1f1f | local | remote<<8
	binary.LittleEndian.PutUint32(message[0:4], bits)
	remotePort, localPort := binary.LittleEndian.Uint32(message[8:12]), binary.LittleEndian.Uint32(message[12:16])
	binary.LittleEndian.PutUint32(message[8:12], localPort)
	binary.LittleEndian.PutUint32(message[12:16], remotePort)
}

func receivedMachDisposition(disposition uint32) uint32 {
	switch disposition {
	case 17, 19, 20:
		return 17
	case 18, 21:
		return 18
	default:
		return disposition
	}
}

func (s *shims) dlopen() error {
	pathAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	path, err := s.readCString(pathAddress)
	if err != nil {
		return err
	}
	if path == pins.CoreFPVirtualPath {
		return s.setResult(fakeHandle)
	}
	return s.setResult(0)
}

func (s *shims) dlsym() error {
	nameAddress, err := s.argument(1)
	if err != nil {
		return err
	}
	name, err := s.readCString(nameAddress)
	if err != nil {
		return err
	}
	address := s.coreExports["_"+name]
	return s.setResult(address)
}

func (s *shims) gettimeofday() error {
	timeAddress, err := s.argument(0)
	if err != nil {
		return err
	}
	zoneAddress, err := s.argument(1)
	if err != nil {
		return err
	}
	now := time.Now()
	if timeAddress != 0 {
		var value [16]byte
		binary.LittleEndian.PutUint64(value[0:8], uint64(now.Unix()))
		binary.LittleEndian.PutUint32(value[8:12], uint32(now.Nanosecond()/1000))
		if err := s.engine.MemWrite(timeAddress, value[:]); err != nil {
			return fmt.Errorf("write guest time value: %w", err)
		}
	}
	if zoneAddress != 0 {
		if err := s.engine.MemWrite(zoneAddress, make([]byte, 8)); err != nil {
			return fmt.Errorf("clear guest time zone: %w", err)
		}
	}
	return s.setResult(0)
}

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
	if path == icxsPath {
		s.icxsOffset = 0
		return s.setResult(coreFPFile)
	}
	return s.returnMinusOne()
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

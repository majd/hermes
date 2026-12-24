package fairplayd

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/unicorn"
)

func (d *Daemon) mapFile(arguments [6]uint64) (uint64, error) {
	length := arguments[1]
	d.recordDiagnostic("mmap request(address=%#x,length=%#x,prot=%#x,flags=%#x,fd=%d,offset=%#x)", arguments[0], length, arguments[2], arguments[3], arguments[4], arguments[5])
	if length == 0 || length > maximumFileMapping {
		return math.MaxUint64, nil
	}
	systemPageSize := d.systemPageSize()
	d.nextHeap = align(d.nextHeap, systemPageSize)
	mappedLength := align(length, systemPageSize)
	address, err := d.allocate(mappedLength)
	if err != nil {
		return math.MaxUint64, err
	}
	descriptor := arguments[4]
	if isAnonymousMapDescriptor(descriptor) {
		return address, nil
	}
	file, ok := d.files[descriptor]
	if !ok {
		return math.MaxUint64, nil
	}
	info, statErr := file.Stat()
	if statErr != nil || info.Size() < 0 || arguments[5] > uint64(info.Size()) {
		return math.MaxUint64, nil
	}
	readLength := min(mappedLength, uint64(info.Size())-arguments[5])
	data := make([]byte, readLength)
	read, readErr := file.ReadAt(data, int64(arguments[5]))
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return math.MaxUint64, nil
	}
	if err := d.writeMemory(address, data[:read]); err != nil {
		return math.MaxUint64, fmt.Errorf("write emulated mmap data: %w", err)
	}
	d.mu.Lock()
	d.recent = append(d.recent, fmt.Sprintf("mmap(fd=%d,length=%#x,offset=%#x,read=%#x)", descriptor, length, arguments[5], read))
	d.mu.Unlock()
	return address, nil
}

func (d *Daemon) systemPageSize() uint64 {
	return 0x4000
}

func isAnonymousMapDescriptor(descriptor uint64) bool {
	return descriptor == math.MaxUint64 || descriptor == uint64(math.MaxUint32)
}

func (d *Daemon) closeFile(descriptor uint64) uint64 {
	file, ok := d.files[descriptor]
	if !ok {
		return math.MaxUint64
	}
	delete(d.files, descriptor)
	if err := file.Close(); err != nil {
		return math.MaxUint64
	}
	return 0
}

func (d *Daemon) readCString(address, limit uint64) (string, error) {
	if address == 0 {
		return "", errors.New("string address is nil")
	}
	var output strings.Builder
	for offset := uint64(0); offset < limit; offset += 256 {
		data, err := d.engine.MemRead(address+offset, min(uint64(256), limit-offset))
		if err != nil {
			return "", fmt.Errorf("read string: %w", err)
		}
		if index := byteIndex(data, 0); index >= 0 {
			output.Write(data[:index])
			return output.String(), nil
		}
		output.Write(data)
	}
	return "", errors.New("unterminated string")
}

func (d *Daemon) writeUint32(address uint64, value uint32) error {
	var data [4]byte
	if address == stackBase+stackSize-0x4c00 {
		if link, err := d.engine.RegRead(unicorn.RegARM64LR); err == nil {
			d.recordDiagnostic("service CoreFP verifier source write value=%#x lr=%#x", value, link-daemonBase)
		}
	}
	binary.LittleEndian.PutUint32(data[:], value)
	if err := d.writeMemory(address, data[:]); err != nil {
		return fmt.Errorf("write fairplayd uint32: %w", err)
	}
	return nil
}

func (d *Daemon) writeMemory(address uint64, data []byte) error {
	return d.engine.MemWrite(address, data)
}

func (d *Daemon) writeUint64(address, value uint64) error {
	if address <= stackBase+stackSize-0x4c00+3 && address+8 > stackBase+stackSize-0x4c00 {
		if link, err := d.engine.RegRead(unicorn.RegARM64LR); err == nil {
			d.recordDiagnostic("service CoreFP verifier source write64 value=%#x lr=%#x", value, link-daemonBase)
		}
	}
	data := make([]byte, 8)
	binary.LittleEndian.PutUint64(data, value)
	return d.writeMemory(address, data)
}

func (d *Daemon) machMessage(arguments [6]uint64) (uint64, error) {
	messageAddress := arguments[0]
	sendSize := arguments[2]
	if messageAddress == 0 || sendSize < 24 || sendSize > maximumCopy {
		return 4, nil
	}
	header, err := d.engine.MemRead(messageAddress, 24)
	if err != nil {
		return 4, fmt.Errorf("read Mach message header: %w", err)
	}
	messageID := binary.LittleEndian.Uint32(header[20:24])
	if !fairPlayMessageID(messageID) {
		return 0, nil
	}
	message, err := d.engine.MemRead(messageAddress, sendSize)
	if err != nil {
		return 4, fmt.Errorf("read Mach reply: %w", err)
	}
	d.recordMachReply(messageAddress, sendSize, messageID, message)
	response := &Response{Message: message}
	if len(message) >= 28 && binary.LittleEndian.Uint32(message[0:4])&0x80000000 != 0 {
		var outOfLine [][]byte
		outOfLine, err = d.readMachDescriptors(message)
		if err != nil {
			return 4, err
		}
		if len(outOfLine) >= 1 {
			response.OOL1 = outOfLine[0]
		}
		if len(outOfLine) >= 2 {
			response.OOL2 = outOfLine[1]
		}
	}
	d.mu.Lock()
	d.response = response
	d.responseAddress = messageAddress
	d.mu.Unlock()
	if err := d.engine.Stop(); err != nil {
		return 4, fmt.Errorf("stop fairplayd after Mach reply: %w", err)
	}
	return 0, nil
}

func fairPlayMessageID(messageID uint32) bool {
	legacy := messageID >= pins.FairPlayMIGLegacyMinimum && messageID <= pins.FairPlayMIGLegacyMaximum
	modern := messageID >= pins.FairPlayMIGModernMinimum && messageID <= pins.FairPlayMIGModernMaximum
	account := messageID >= pins.FairPlayMIGAccountMinimum && messageID <= pins.FairPlayMIGAccountMaximum
	return legacy || modern || account || messageID == pins.FairPlayMIGStandalone
}

func (d *Daemon) recordMachReply(address, size uint64, messageID uint32, message []byte) {
	link, _ := d.engine.RegRead(unicorn.RegARM64LR)
	retcode := uint32(0)
	if len(message) >= 36 {
		retcode = binary.LittleEndian.Uint32(message[32:36])
	}
	d.recordDiagnostic("mach_msg reply address=%#x size=%#x id=%d retcode=%#x lr=%#x", address, size, messageID, retcode, link)
	if len(message) < 28 || binary.LittleEndian.Uint32(message[0:4])&0x80000000 == 0 {
		return
	}
	for index := uint32(0); index < min(binary.LittleEndian.Uint32(message[24:28]), uint32(2)); index++ {
		offset := 28 + int(index)*16
		if offset+16 <= len(message) {
			d.recordDiagnostic("mach_msg reply OOL index=%d address=%#x size=%#x", index, binary.LittleEndian.Uint64(message[offset:offset+8]), binary.LittleEndian.Uint32(message[offset+12:offset+16]))
		}
	}
}

func (d *Daemon) readMachDescriptors(message []byte) ([][]byte, error) {
	const (
		machMsgPortDescriptor        = byte(0)
		machMsgOOLDescriptor         = byte(1)
		machMsgOOLPortsDescriptor    = byte(2)
		machMsgOOLVolatileDescriptor = byte(3)
	)
	descriptorCount := binary.LittleEndian.Uint32(message[24:28])
	if descriptorCount > 16 {
		return nil, fmt.Errorf("invalid Mach reply descriptor count %d", descriptorCount)
	}
	offset := 28
	var result [][]byte
	for range descriptorCount {
		if offset+12 > len(message) {
			return nil, errors.New("truncated Mach reply descriptor")
		}
		descriptorType := message[offset+11]
		switch descriptorType {
		case machMsgPortDescriptor:
			offset += 12
		case machMsgOOLDescriptor, machMsgOOLPortsDescriptor, machMsgOOLVolatileDescriptor:
			if offset+16 > len(message) {
				return nil, errors.New("truncated Mach out-of-line reply descriptor")
			}
			if descriptorType != machMsgOOLPortsDescriptor {
				data, readErr := d.readOOL(message[offset : offset+16])
				if readErr != nil {
					return nil, readErr
				}
				result = append(result, data)
			}
			offset += 16
		default:
			return nil, fmt.Errorf("unsupported Mach reply descriptor type %d", descriptorType)
		}
	}
	return result, nil
}

func (d *Daemon) beginPthreadOnce(control, initializer uint64) error {
	if control == 0 || initializer == 0 {
		return errors.New("pthread_once has a null argument")
	}
	if _, ok := d.once[control]; ok {
		return nil
	}
	d.once[control] = struct{}{}
	caller, err := d.engine.RegRead(unicorn.RegARM64LR)
	if err != nil {
		return fmt.Errorf("read pthread_once return address: %w", err)
	}
	if d.onceReturn == 0 {
		d.onceReturn, err = d.makeStub("$pthread_once_return")
		if err != nil {
			return fmt.Errorf("create pthread_once return trampoline: %w", err)
		}
	}
	d.onceCallers = append(d.onceCallers, caller)
	if err := d.engine.RegWrite(unicorn.RegARM64LR, d.onceReturn); err != nil {
		return fmt.Errorf("set pthread_once return trampoline: %w", err)
	}
	if err := d.engine.RegWrite(unicorn.RegARM64PC, initializer); err != nil {
		return fmt.Errorf("enter pthread_once initializer: %w", err)
	}
	return nil
}

func (d *Daemon) finishPthreadOnce() error {
	if len(d.onceCallers) == 0 {
		return errors.New("pthread_once return stack is empty")
	}
	last := len(d.onceCallers) - 1
	caller := d.onceCallers[last]
	d.onceCallers = d.onceCallers[:last]
	if err := d.engine.RegWrite(unicorn.RegARM64LR, caller); err != nil {
		return fmt.Errorf("restore pthread_once return address: %w", err)
	}
	return nil
}

func (d *Daemon) readOOL(descriptor []byte) ([]byte, error) {
	address := binary.LittleEndian.Uint64(descriptor[0:8])
	size := uint64(binary.LittleEndian.Uint32(descriptor[12:16]))
	if size > maximumCopy {
		return nil, errors.New("fairplayd out-of-line reply is too large")
	}
	if size == 0 {
		return nil, nil
	}
	if address == 0 {
		return nil, errors.New("fairplayd out-of-line reply has a null address")
	}
	data, err := d.engine.MemRead(address, size)
	if err != nil {
		return nil, fmt.Errorf("read fairplayd out-of-line reply: %w", err)
	}
	return data, nil
}

func byteIndex(data []byte, value byte) int {
	for index, item := range data {
		if item == value {
			return index
		}
	}
	return -1
}

func align(value, alignment uint64) uint64 {
	return (value + alignment - 1) &^ (alignment - 1)
}

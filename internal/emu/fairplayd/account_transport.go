package fairplayd

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/unicorn"
)

// RequestMessage invokes the FairPlay MIG operation selected by the matching
// FairPlayIOKit image without translating it to a different daemon protocol.
func (d *Daemon) RequestAccountMessage(ctx context.Context, request, ool []byte) (*Response, error) {
	if d == nil || d.engine == nil {
		return nil, errors.New("fairplayd emulator is unavailable")
	}
	if ctx == nil {
		return nil, errors.New("fairplayd request context is nil")
	}
	if len(request) < 24 || len(request) > 0x1000 || len(ool) > 1<<20 {
		return nil, errors.New("macOS CoreFP account request is invalid")
	}
	messageID := binary.LittleEndian.Uint32(request[20:24])
	if messageID < pins.CoreFPAccountMessageMinimum || messageID > pins.CoreFPAccountMessageMaximum {
		return nil, fmt.Errorf("unsupported macOS CoreFP message %d", messageID)
	}
	callback, err := d.beginAccountRequest(messageID, binary.LittleEndian.Uint32(request[8:12]))
	if err != nil {
		return nil, err
	}
	defer func() {
		d.mu.Lock()
		if d.activeMessageID == messageID {
			d.activeMessageID = 0
		}
		d.mu.Unlock()
	}()
	envelope, requestSize, err := d.accountEnvelope(request, ool, callback.port)
	if err != nil {
		return nil, err
	}
	message, err := d.copyHeap(envelope)
	if err != nil {
		return nil, err
	}
	if err := d.invoke(ctx, callback.function, callback.reference, message, uint64(requestSize), callback.context); err != nil {
		return nil, fmt.Errorf("run fairplayd account callback: %w", err)
	}
	return d.accountResponse()
}

func (d *Daemon) beginAccountRequest(messageID, port uint32) (registeredCallback, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.ready || len(d.callbacks) == 0 {
		return registeredCallback{}, errors.New("fairplayd has not registered its account service")
	}
	callback := callbackForRequest(d.callbacks, "com.apple.fairplayd.versioned", port)
	d.fault, d.response, d.responseAddress, d.activeMessageID = nil, nil, 0, messageID
	d.entitlements = map[string]string{"fairplay-client": "1445028844", "application-identifier": "com.apple.appstoreagent"}
	return callback, nil
}

func (d *Daemon) accountEnvelope(request, ool []byte, port uint32) ([]byte, uint32, error) {
	size := uint32(len(request))
	envelope := make([]byte, int(size)+0x34)
	copy(envelope, request)
	translateMachHeaderForReceive(envelope[:size])
	binary.LittleEndian.PutUint32(envelope[4:8], size)
	binary.LittleEndian.PutUint32(envelope[8:12], 0x1503)
	binary.LittleEndian.PutUint32(envelope[12:16], port)
	populateAuditTrailer(envelope[size:])
	if len(ool) != 0 {
		if size < 44 || binary.LittleEndian.Uint32(envelope[24:28]) == 0 {
			return nil, 0, errors.New("macOS CoreFP request has no out-of-line descriptor")
		}
		address, err := d.copyHeap(ool)
		if err != nil {
			return nil, 0, err
		}
		binary.LittleEndian.PutUint64(envelope[28:36], address)
		binary.LittleEndian.PutUint32(envelope[40:44], uint32(len(ool)))
	}
	return envelope, size, nil
}

func (d *Daemon) accountResponse() (*Response, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.fault != nil {
		return nil, d.fault
	}
	if d.response == nil {
		return nil, errors.New("fairplayd account callback returned no Mach reply")
	}
	return &Response{Message: append([]byte(nil), d.response.Message...), OOL1: append([]byte(nil), d.response.OOL1...), OOL2: append([]byte(nil), d.response.OOL2...)}, nil
}

func translateMachHeaderForReceive(message []byte) {
	if len(message) < 24 {
		return
	}
	bits := binary.LittleEndian.Uint32(message[0:4])
	remote := receivedMachDisposition(bits & 0x1f)
	local := receivedMachDisposition((bits >> 8) & 0x1f)
	bits &^= 0x1f1f
	bits |= local | remote<<8
	binary.LittleEndian.PutUint32(message[0:4], bits)
	remotePort := binary.LittleEndian.Uint32(message[8:12])
	localPort := binary.LittleEndian.Uint32(message[12:16])
	binary.LittleEndian.PutUint32(message[8:12], localPort)
	binary.LittleEndian.PutUint32(message[12:16], remotePort)
}

func receivedMachDisposition(disposition uint32) uint32 {
	switch disposition {
	case 17, 19, 20:
		return 17
	case 18, 21:
		return 18
	case 16:
		return 16
	default:
		return disposition
	}
}

func callbackForRequest(callbacks []registeredCallback, desiredName string, desiredPort uint32) registeredCallback {
	if desiredPort != 0 {
		for _, callback := range slices.Backward(callbacks) {
			if callback.port == desiredPort {
				return callback
			}
		}
	}
	for _, callback := range callbacks {
		if callback.name == desiredName {
			return callback
		}
	}
	for _, callback := range slices.Backward(callbacks) {
		if callback.name != "" {
			return callback
		}
	}
	return callbacks[len(callbacks)-1]
}

func populateAuditTrailer(trailer []byte) {
	const (
		auditTrailerSize = uint32(52)
		mobileUID        = uint32(501)
		mobileGID        = uint32(501)
	)
	if len(trailer) < int(auditTrailerSize) {
		return
	}
	binary.LittleEndian.PutUint32(trailer[4:8], auditTrailerSize)
	binary.LittleEndian.PutUint32(trailer[12:16], mobileUID)
	binary.LittleEndian.PutUint32(trailer[16:20], mobileGID)
	audit := [...]uint32{
		math.MaxUint32,
		mobileUID,
		mobileGID,
		mobileUID,
		mobileGID,
		507,
		0,
		1409,
	}
	for index, value := range audit {
		binary.LittleEndian.PutUint32(trailer[20+index*4:24+index*4], value)
	}
}

func (d *Daemon) Close() error {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	d.mu.Unlock()
	var errs []error
	if d.hook != nil {
		errs = append(errs, d.hook.Close())
		d.hook = nil
	}
	for _, hook := range d.hooks {
		errs = append(errs, hook.Close())
	}
	d.hooks = nil
	if d.engine != nil {
		errs = append(errs, d.engine.Close())
		d.engine = nil
	}
	for descriptor, file := range d.files {
		errs = append(errs, file.Close())
		delete(d.files, descriptor)
	}
	if d.overlayPath != "" {
		errs = append(errs, os.RemoveAll(d.overlayPath))
		d.overlayPath = ""
	}
	if closer, ok := d.iokitBridge.(io.Closer); ok {
		errs = append(errs, closer.Close())
		d.iokitBridge = nil
	}
	return errors.Join(errs...)
}

func (d *Daemon) installInstructionShims(instructions map[uint64]uint32) error {
	if len(instructions) == 0 {
		return nil
	}
	addresses := make([]uint64, 0, len(instructions))
	for address := range instructions {
		addresses = append(addresses, address)
	}
	hooks, err := d.engine.AddCodeHooks(addresses, func(address uint64, _ uint32) {
		instruction, ok := instructions[address]
		if !ok {
			return
		}
		if err := d.emulateInstruction(instruction); err != nil {
			d.fail(err)
		}
	})
	if err != nil {
		return fmt.Errorf("install fairplayd ARM64 compatibility hook: %w", err)
	}
	d.hooks = append(d.hooks, hooks...)
	return nil
}

func (d *Daemon) emulateInstruction(instruction uint32) error {
	const (
		eor3Mask   = uint32(0xffe08000)
		eor3Opcode = uint32(0xce000000)
		swpMask    = uint32(0x3f208c00)
		swpOpcode  = uint32(0x38208000)
	)
	if instruction&swpMask == swpOpcode {
		return d.emulateAtomicSwap(instruction)
	}
	if instruction&eor3Mask != eor3Opcode {
		return fmt.Errorf("unsupported fairplayd ARM64 instruction %#08x", instruction)
	}
	destination := int(instruction & 0x1f)
	left := int((instruction >> 5) & 0x1f)
	right := int((instruction >> 16) & 0x1f)
	addend := int((instruction >> 10) & 0x1f)
	leftValue, err := d.engine.RegRead128(unicorn.RegARM64Q0 + left)
	if err != nil {
		return fmt.Errorf("read EOR3 left operand: %w", err)
	}
	rightValue, err := d.engine.RegRead128(unicorn.RegARM64Q0 + right)
	if err != nil {
		return fmt.Errorf("read EOR3 right operand: %w", err)
	}
	addendValue, err := d.engine.RegRead128(unicorn.RegARM64Q0 + addend)
	if err != nil {
		return fmt.Errorf("read EOR3 addend: %w", err)
	}
	for index := range leftValue {
		leftValue[index] ^= rightValue[index] ^ addendValue[index]
	}
	if err := d.engine.RegWrite128(unicorn.RegARM64Q0+destination, leftValue); err != nil {
		return fmt.Errorf("write EOR3 result: %w", err)
	}
	return nil
}

func (d *Daemon) emulateAtomicSwap(instruction uint32) error {
	size := 1 << (instruction >> 30)
	sourceRegister := int((instruction >> 16) & 0x1f)
	addressRegister := int((instruction >> 5) & 0x1f)
	destinationRegister := int(instruction & 0x1f)
	source, err := d.engine.RegRead(unicorn.RegARM64X0 + sourceRegister)
	if err != nil {
		return fmt.Errorf("read atomic swap source: %w", err)
	}
	address, err := d.engine.RegRead(unicorn.RegARM64X0 + addressRegister)
	if err != nil {
		return fmt.Errorf("read atomic swap address: %w", err)
	}
	previous, err := d.engine.MemRead(address, uint64(size))
	if err != nil {
		return fmt.Errorf("read atomic swap destination: %w", err)
	}
	value := make([]byte, size)
	for index := range value {
		value[index] = byte(source >> (index * 8))
	}
	if err := d.writeMemory(address, value); err != nil {
		return fmt.Errorf("write atomic swap destination: %w", err)
	}
	var result uint64
	for _, value := range slices.Backward(previous) {
		result = result<<8 | uint64(value)
	}
	if err := d.engine.RegWrite(unicorn.RegARM64X0+destinationRegister, result); err != nil {
		return fmt.Errorf("write atomic swap result: %w", err)
	}
	return nil
}

package fairplayiokit

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/majd/hermes/internal/emu/fairplayd"
)

const (
	emulatedHostPort     = uint32(0x484f)
	emulatedTaskPort     = uint32(0x5441)
	emulatedReplyPort    = uint32(0x5250)
	emulatedFairPlayPort = uint32(0x4650)
)

type emulatedHost struct {
	context  context.Context
	daemon   *fairplayd.Daemon
	hardware hardwareAES
	build    string
	model    string
	machine  string
	entropy  []byte
}

func mobileRuntimeEntropy(options MobileHostOptions) []byte {
	hash := sha256.New()
	_, _ = hash.Write([]byte("hermes-account-iokit-runtime-v1"))
	_, _ = hash.Write(options.MachineID)
	_, _ = hash.Write(options.DeviceProductID)
	_, _ = hash.Write([]byte(options.Build))
	_, _ = hash.Write([]byte(options.Model))
	_, _ = hash.Write([]byte(options.Machine))
	return hash.Sum(nil)
}

func (h *emulatedHost) runtimeEntropySeed() []byte {
	if h == nil {
		return nil
	}
	return append([]byte(nil), h.entropy...)
}

func (h *emulatedHost) close() error {
	if h == nil {
		return nil
	}
	var result error
	if h.daemon != nil {
		result = errors.Join(result, h.daemon.Close())
		h.daemon = nil
	}
	if h.hardware != nil {
		result = errors.Join(result, h.hardware.close())
		h.hardware = nil
	}
	if result != nil {
		return fmt.Errorf("close emulated FairPlay host: %w", result)
	}
	return nil
}

func (*emulatedHost) hostSelf() uint32  { return emulatedHostPort }
func (*emulatedHost) taskSelf() uint32  { return emulatedTaskPort }
func (*emulatedHost) replyPort() uint32 { return emulatedReplyPort }

func (*emulatedHost) fairPlayPort(uint32, int32, int32) (uint32, error) {
	return emulatedFairPlayPort, nil
}

func (h *emulatedHost) readTaskMemory(address, size uint64) ([]byte, error) {
	if h == nil || h.daemon == nil {
		return nil, errors.New("fairplayd emulator is unavailable")
	}
	return h.daemon.ReadTaskMemory(address, size)
}

func (h *emulatedHost) writeTaskMemory(address uint64, data []byte) error {
	if h == nil || h.daemon == nil {
		return errors.New("fairplayd emulator is unavailable")
	}
	return h.daemon.WriteTaskMemory(address, data)
}

func (h *emulatedHost) sysctl(name string) ([]byte, error) {
	switch name {
	case "hw.model":
		return append([]byte(h.model), 0), nil
	case "hw.machine":
		return append([]byte(h.machine), 0), nil
	case "kern.osversion":
		return append([]byte(h.build), 0), nil
	case "hw.memsize":
		value := make([]byte, 8)
		binary.LittleEndian.PutUint64(value, 8<<30)
		return value, nil
	case "hw.ncpu", "hw.logicalcpu", "hw.physicalcpu", "hw.optional.arm64", "kern.monotonicclock":
		value := make([]byte, 4)
		binary.LittleEndian.PutUint32(value, 1)
		return value, nil
	default:
		return nil, fmt.Errorf("unsupported emulated sysctl %s", name)
	}
}

func (h *emulatedHost) performAES(source, iv []byte, operation uint32, keyData []byte) ([]byte, []byte, error) {
	if h == nil || h.hardware == nil {
		return nil, nil, fmt.Errorf("host IOAESAccelerator is unavailable: %w", unsupportedIOAESKey(keyData))
	}
	return h.hardware.performAES(source, iv, operation, keyData)
}

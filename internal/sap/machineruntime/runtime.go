package machineruntime

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/majd/hermes/internal/sap/unicorn"
)

const (
	ReturnAddress = uint64(0x0000000100000000)
	ScratchBase   = uint64(0x0000300000000000)
	ScratchSize   = uint64(32 << 20)
	HeapBase      = uint64(0x0000400000000000)
	HeapSize      = uint64(64 << 20)
	StackBase     = uint64(0x0000500000000000)
	StackSize     = uint64(8 << 20)
	PageSize      = uint64(0x1000)
)

func ValidateContext(ctx context.Context) error {
	if ctx == nil {
		return errors.New("SAP runtime context is nil")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("open SAP runtime: %w", err)
	}
	return nil
}

func MapMemory(engine *unicorn.Engine) error {
	regions := [...][2]uint64{{ReturnAddress, PageSize}, {ScratchBase, ScratchSize}, {HeapBase, HeapSize}, {StackBase, StackSize}}
	for _, region := range regions {
		if err := engine.MemMap(region[0], region[1]); err != nil {
			return fmt.Errorf("map SAP guest memory at %#x: %w", region[0], err)
		}
	}
	if err := engine.MemWrite(ReturnAddress, []byte{0x00, 0x00, 0x20, 0xd4}); err != nil {
		return fmt.Errorf("write SAP guest return instruction: %w", err)
	}
	return nil
}

func LoadPrelinkedFunctions(engine *unicorn.Engine, functions map[uint64]string, resolve func(string) (uint64, error)) error {
	pages := make(map[uint64]struct{})
	for address := range functions {
		pages[address-address%PageSize] = struct{}{}
		end := address + 15
		pages[end-end%PageSize] = struct{}{}
	}
	for address := range pages {
		if err := engine.MemMap(address, PageSize); err != nil {
			return fmt.Errorf("map function page at %#x: %w", address, err)
		}
	}
	for address, name := range functions {
		if err := writeTrampoline(engine, address, name, resolve); err != nil {
			return err
		}
	}
	return nil
}

func writeTrampoline(engine *unicorn.Engine, address uint64, name string, resolve func(string) (uint64, error)) error {
	target, err := resolve(name)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", name, err)
	}
	var trampoline [16]byte
	binary.LittleEndian.PutUint32(trampoline[0:4], 0x58000050)
	binary.LittleEndian.PutUint32(trampoline[4:8], 0xd61f0200)
	binary.LittleEndian.PutUint64(trampoline[8:16], target)
	if err := engine.MemWrite(address, trampoline[:]); err != nil {
		return fmt.Errorf("write %s trampoline at %#x: %w", name, address, err)
	}
	return nil
}

func LoadPrelinkedSlots(engine *unicorn.Engine, slots map[uint64]string, resolve func(string) (uint64, error)) error {
	pages := make(map[uint64]struct{})
	for address := range slots {
		pages[address-address%PageSize] = struct{}{}
	}
	for address := range pages {
		if err := engine.MemMap(address, PageSize); err != nil {
			return fmt.Errorf("map slot page at %#x: %w", address, err)
		}
	}
	for address, name := range slots {
		value, err := resolve(name)
		if err != nil {
			return fmt.Errorf("resolve %s: %w", name, err)
		}
		var data [8]byte
		binary.LittleEndian.PutUint64(data[:], value)
		if err := engine.MemWrite(address, data[:]); err != nil {
			return fmt.Errorf("write %s slot at %#x: %w", name, address, err)
		}
	}
	return nil
}

func HardwareBlock(hardwareID []byte) ([]byte, error) {
	if len(hardwareID) == 0 || len(hardwareID) > 20 {
		return nil, errors.New("hardware ID must contain between 1 and 20 bytes")
	}
	result := make([]byte, 24)
	binary.LittleEndian.PutUint32(result[0:4], uint32(len(hardwareID)))
	copy(result[4:], hardwareID)
	return result, nil
}

func Align(value, alignment uint64) uint64 {
	return (value + alignment - 1) &^ (alignment - 1)
}

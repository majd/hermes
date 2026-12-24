package machineruntime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/majd/hermes/internal/sap/unicorn"
)

type Config struct {
	ReturnAddress             uint64
	ScratchBase, ScratchSize  uint64
	StackEnd, MaximumOutput   uint64
	Timeout                   time.Duration
	ResetFault                func()
	Fault                     func() error
	CloseServices             func() error
	EmulateInvalidInstruction func() (bool, error)
	Dispose                   func(uint64) error
}

type Guest struct {
	engine        *unicorn.Engine
	config        Config
	scratchCursor uint64
	closed        bool
}

func NewGuest(engine *unicorn.Engine, config Config) *Guest {
	return &Guest{engine: engine, config: config}
}

func (g *Guest) Invoke(function uint64, arguments ...uint64) (uint64, error) {
	if g == nil || g.closed {
		return 0, errors.New("SAP guest machine is closed")
	}
	if function == 0 {
		return 0, errors.New("SAP guest entry point is unavailable")
	}
	if err := g.prepareCall(arguments); err != nil {
		return 0, err
	}
	g.config.ResetFault()
	if err := g.execute(function); err != nil {
		return 0, err
	}
	if err := g.config.Fault(); err != nil {
		return 0, err
	}
	return g.result()
}

func (g *Guest) result() (uint64, error) {
	instruction, err := g.engine.RegRead(unicorn.RegPC)
	if err != nil {
		return 0, fmt.Errorf("read SAP guest instruction register: %w", err)
	}
	if instruction != g.config.ReturnAddress {
		return 0, fmt.Errorf("SAP guest stopped unexpectedly at %#x", instruction)
	}
	result, err := g.engine.RegRead(unicorn.RegX0)
	if err != nil {
		return 0, fmt.Errorf("read SAP guest result register: %w", err)
	}
	return result, nil
}

func (g *Guest) prepareCall(arguments []uint64) error {
	registers := [...]int{unicorn.RegX0, unicorn.RegX1, unicorn.RegX2, unicorn.RegX3, unicorn.RegX4, unicorn.RegX5, unicorn.RegX6, unicorn.RegX7}
	for index, register := range registers {
		var value uint64
		if index < len(arguments) {
			value = arguments[index]
		}
		if err := g.engine.RegWrite(register, value); err != nil {
			return fmt.Errorf("write SAP guest argument register: %w", err)
		}
	}
	extra := max(len(arguments)-len(registers), 0)
	stackPointer := g.config.StackEnd - uint64(extra)*8
	stackPointer -= stackPointer % 16
	for index := range extra {
		if err := g.WriteUint64(stackPointer+uint64(index)*8, arguments[len(registers)+index]); err != nil {
			return err
		}
	}
	if err := g.engine.RegWrite(unicorn.RegSP, stackPointer); err != nil {
		return fmt.Errorf("write SAP guest stack register: %w", err)
	}
	if err := g.engine.RegWrite(unicorn.RegLR, g.config.ReturnAddress); err != nil {
		return fmt.Errorf("write SAP guest return register: %w", err)
	}
	return nil
}

func (g *Guest) execute(function uint64) error {
	next := function
	for {
		executionErr := g.engine.StartBounded(next, g.config.ReturnAddress, g.config.Timeout, 0)
		if executionErr == nil {
			return nil
		}
		if err := g.config.Fault(); err != nil {
			return err
		}
		if g.config.EmulateInvalidInstruction != nil {
			handled, err := g.config.EmulateInvalidInstruction()
			if err != nil {
				return err
			}
			if handled {
				next, err = g.engine.RegRead(unicorn.RegPC)
				if err != nil {
					return fmt.Errorf("resume SAP guest function: %w", err)
				}
				continue
			}
		}
		return g.executionError(executionErr)
	}
}

func (g *Guest) executionError(executionErr error) error {
	instruction, err := g.engine.RegRead(unicorn.RegPC)
	if err != nil {
		return fmt.Errorf("execute SAP guest function: %w", executionErr)
	}
	link, err := g.engine.RegRead(unicorn.RegLR)
	if err != nil {
		return fmt.Errorf("execute SAP guest function at %#x: %w", instruction, executionErr)
	}
	return fmt.Errorf("execute SAP guest function at %#x from %#x: %w", instruction, link, executionErr)
}

func (g *Guest) BeginCall() {
	g.scratchCursor = 0
}

func (g *Guest) Scratch(data []byte, size uint64) (uint64, error) {
	reserved := Align(max(size, 1), 16)
	if g.scratchCursor > g.config.ScratchSize || reserved > g.config.ScratchSize-g.scratchCursor {
		return 0, errors.New("SAP guest scratch space exhausted")
	}
	address := g.config.ScratchBase + g.scratchCursor
	g.scratchCursor += reserved
	if uint64(len(data)) > size {
		return 0, errors.New("scratch data exceeds reservation")
	}
	if len(data) != 0 {
		return address, g.writeScratch(address, data, "write")
	}
	if size != 0 {
		return address, g.writeScratch(address, make([]byte, size), "clear")
	}
	return address, nil
}

func (g *Guest) writeScratch(address uint64, data []byte, operation string) error {
	if err := g.engine.MemWrite(address, data); err != nil {
		return fmt.Errorf("%s SAP guest scratch data: %w", operation, err)
	}
	return nil
}

func (g *Guest) ClearScratch() {
	if g != nil && g.scratchCursor != 0 && g.engine != nil && !g.closed {
		_ = g.engine.MemWrite(g.config.ScratchBase, make([]byte, g.scratchCursor))
	}
	g.scratchCursor = 0
}

func (g *Guest) ConsumeOutput(pointerField, lengthField uint64) ([]byte, error) {
	pointer, err := g.ReadUint64(pointerField)
	if err != nil {
		return nil, err
	}
	length, err := g.ReadUint64(lengthField)
	if err != nil {
		return nil, err
	}
	output, outputErr := g.readOutput(pointer, length)
	var disposeErr error
	if pointer != 0 && g.config.Dispose != nil {
		disposeErr = g.config.Dispose(pointer)
	}
	return output, errors.Join(outputErr, disposeErr)
}

func (g *Guest) readOutput(pointer, length uint64) ([]byte, error) {
	switch {
	case length > g.config.MaximumOutput:
		return nil, fmt.Errorf("SAP output is %d bytes, maximum is %d", length, g.config.MaximumOutput)
	case length == 0:
		return nil, nil
	case pointer == 0:
		return nil, errors.New("SAP returned a null output pointer")
	default:
		return g.engine.MemRead(pointer, length)
	}
}

func (g *Guest) ReadUint32(address uint64) (uint32, error) {
	data, err := g.engine.MemRead(address, 4)
	if err != nil {
		return 0, fmt.Errorf("read SAP guest uint32: %w", err)
	}
	return binary.LittleEndian.Uint32(data), nil
}

func (g *Guest) ReadUint64(address uint64) (uint64, error) {
	data, err := g.engine.MemRead(address, 8)
	if err != nil {
		return 0, fmt.Errorf("read SAP guest uint64: %w", err)
	}
	return binary.LittleEndian.Uint64(data), nil
}

func (g *Guest) WriteUint64(address, value uint64) error {
	var data [8]byte
	binary.LittleEndian.PutUint64(data[:], value)
	if err := g.engine.MemWrite(address, data[:]); err != nil {
		return fmt.Errorf("write SAP guest uint64: %w", err)
	}
	return nil
}

func (g *Guest) Close() error {
	if g == nil || g.closed {
		return nil
	}
	g.closed = true
	var serviceErr error
	if g.config.CloseServices != nil {
		serviceErr = g.config.CloseServices()
	}
	return errors.Join(serviceErr, g.engine.Close())
}

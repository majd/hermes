package fairplayd

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/majd/hermes/internal/sap/unicorn"
)

// ReadOverlayFile copies a file produced inside the daemon's private runtime
// filesystem. The overlay is removed by Close and is never the host fpsd tree.
func (d *Daemon) ReadOverlayFile(path string) ([]byte, error) {
	if d == nil || d.overlayPath == "" {
		return nil, errors.New("fairplayd filesystem overlay is unavailable")
	}
	data, err := os.ReadFile(d.overlayFilePath(path))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > 1<<20 {
		clear(data)
		return nil, errors.New("fairplayd overlay file has an invalid size")
	}
	return data, nil
}

// ReadTaskMemory models a kernel copy from the emulated fairplayd task. It is
// used by FairPlayIOKit memory descriptors whose address range belongs to the
// caller rather than to the kernel emulator.
func (d *Daemon) ReadTaskMemory(address, size uint64) ([]byte, error) {
	if d == nil || d.engine == nil {
		return nil, errors.New("fairplayd emulator is unavailable")
	}
	if address == 0 || size > maximumCopy {
		return nil, errors.New("fairplayd task-memory read is invalid")
	}
	data, err := d.engine.MemRead(address, size)
	if err != nil {
		return nil, fmt.Errorf("read fairplayd task memory at %#x: %w", address, err)
	}
	return data, nil
}

// WriteTaskMemory models a kernel copy back into the emulated fairplayd task.
func (d *Daemon) WriteTaskMemory(address uint64, data []byte) error {
	if d == nil || d.engine == nil {
		return errors.New("fairplayd emulator is unavailable")
	}
	if address == 0 || uint64(len(data)) > maximumCopy {
		return errors.New("fairplayd task-memory write is invalid")
	}
	if err := d.engine.MemWrite(address, data); err != nil {
		return fmt.Errorf("write fairplayd task memory at %#x: %w", address, err)
	}
	return nil
}

func (d *Daemon) resolve(name string) (uint64, error) {
	if address, ok := d.bound[name]; ok {
		return address, nil
	}
	if isDataImport(name) {
		data := make([]byte, 16)
		switch name {
		case "___stack_chk_guard":
			binary.LittleEndian.PutUint64(data, 0x4c4f4f54494e4753)
		case "_NDR_record":
			copy(data, []byte{0, 0, 0, 0, 1, 0, 0, 0})
		}
		address, err := d.copyData(data)
		if err != nil {
			return 0, err
		}
		d.bound[name] = address
		return address, nil
	}
	return d.makeStub(name)
}

func isDataImport(name string) bool {
	return name == "___stack_chk_guard" ||
		name == "_NDR_record" ||
		name == "_bootstrap_port" ||
		name == "_mach_task_self_" ||
		name == "__dispatch_main_q" ||
		name == "__dispatch_source_type_mach_recv" ||
		name == "__dispatch_source_type_read" ||
		name == "__xpc_type_dictionary" ||
		strings.HasPrefix(name, "_OBJC_") ||
		strings.HasPrefix(name, "__NSConcrete") ||
		strings.HasPrefix(name, "_kCF") ||
		strings.HasPrefix(name, "_NS")
}

func (d *Daemon) makeStub(name string) (uint64, error) {
	if address, ok := d.bound[name]; ok {
		return address, nil
	}
	if d.nextStub > stubBase+stubSize-stubStride {
		return 0, errors.New("fairplayd service area is full")
	}
	address := d.nextStub
	d.nextStub += stubStride
	if err := d.writeMemory(address, arm64Return); err != nil {
		return 0, fmt.Errorf("write fairplayd service %s: %w", name, err)
	}
	d.stubs[address] = name
	d.bound[name] = address
	return address, nil
}

func (d *Daemon) copyData(data []byte) (uint64, error) {
	size := max(uint64(len(data)), uint64(1))
	address := align(d.nextData, 8)
	if address < dataBase || size > dataBase+dataSize-address {
		return 0, errors.New("fairplayd service data area is full")
	}
	d.nextData = address + size
	if err := d.writeMemory(address, data); err != nil {
		return 0, fmt.Errorf("write fairplayd service data: %w", err)
	}
	return address, nil
}

func (d *Daemon) allocate(size uint64) (uint64, error) {
	if size == 0 {
		size = 1
	}
	address := align(d.nextHeap, 16)
	if address < heapBase || size > heapBase+heapSize-address {
		return 0, fmt.Errorf("fairplayd heap is exhausted allocating %#x bytes after %#x of %#x bytes", size, address-heapBase, heapSize)
	}
	d.nextHeap = address + size
	return address, nil
}

func (d *Daemon) copyHeap(data []byte) (uint64, error) {
	address, err := d.allocate(uint64(len(data)))
	if err != nil {
		return 0, err
	}
	if err := d.writeMemory(address, data); err != nil {
		return 0, fmt.Errorf("write fairplayd heap: %w", err)
	}
	return address, nil
}

func (d *Daemon) invoke(ctx context.Context, address uint64, arguments ...uint64) error {
	if len(arguments) > 8 {
		return errors.New("fairplayd call has too many register arguments")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("invoke fairplayd: %w", err)
	}
	registers := [...]int{
		unicorn.RegARM64X0,
		unicorn.RegARM64X1,
		unicorn.RegARM64X2,
		unicorn.RegARM64X3,
		unicorn.RegARM64X4,
		unicorn.RegARM64X5,
		unicorn.RegARM64X6,
		unicorn.RegARM64X7,
	}
	for index, register := range registers {
		value := uint64(0)
		if index < len(arguments) {
			value = arguments[index]
		}
		if err := d.engine.RegWrite(register, value); err != nil {
			return fmt.Errorf("set fairplayd argument %d: %w", index, err)
		}
	}
	if _, err := d.memorySet(stackBase, 0, stackSize); err != nil {
		return fmt.Errorf("clear fairplayd callback stack: %w", err)
	}
	stack := stackBase + stackSize - 16
	if err := d.engine.RegWrite(unicorn.RegARM64SP, stack); err != nil {
		return fmt.Errorf("set fairplayd stack: %w", err)
	}
	if err := d.engine.RegWrite(unicorn.RegARM64LR, stopBase); err != nil {
		return fmt.Errorf("set fairplayd return address: %w", err)
	}
	if err := d.engine.StartCounted(address, stopBase, emulationInstructionLimit); err != nil {
		pc, readErr := d.engine.RegRead(unicorn.RegARM64PC)
		if readErr == nil {
			x0, _ := d.engine.RegRead(unicorn.RegARM64X0)
			x8, _ := d.engine.RegRead(unicorn.RegARM64X8)
			x9, _ := d.engine.RegRead(unicorn.RegARM64X9)
			x10, _ := d.engine.RegRead(unicorn.RegARM64X0 + 10)
			x24, _ := d.engine.RegRead(unicorn.RegARM64X24)
			link, _ := d.engine.RegRead(unicorn.RegARM64LR)
			stack, _ := d.engine.RegRead(unicorn.RegARM64SP)
			return fmt.Errorf("execute at PC %#x with x0=%#x x8=%#x x9=%#x x10=%#x x24=%#x lr=%#x sp=%#x: %w", pc, x0, x8, x9, x10, x24, link, stack, err)
		}
		return fmt.Errorf("execute fairplayd: %w", err)
	}
	return nil
}

func (d *Daemon) handleStub(address uint64, _ uint32) {
	name, ok := d.stubs[address]
	if !ok {
		d.fail(fmt.Errorf("unknown fairplayd service at %#x", address))
		return
	}
	d.mu.Lock()
	d.recent = append(d.recent, name)
	if len(d.recent) > 128 {
		d.recent = d.recent[len(d.recent)-128:]
	}
	d.mu.Unlock()
	if err := d.dispatch(name); err != nil {
		d.fail(fmt.Errorf("fairplayd import %s: %w", name, err))
	}
}

func (d *Daemon) recordDiagnostic(format string, arguments ...any) {
	message := fmt.Sprintf(format, arguments...)
	d.mu.Lock()
	d.recent = append(d.recent, message)
	if len(d.recent) > 128 {
		d.recent = d.recent[len(d.recent)-128:]
	}
	d.mu.Unlock()
}

func (d *Daemon) recordFileDiagnostic(format string, arguments ...any) {
	d.recordDiagnostic(format, arguments...)
}

func (d *Daemon) fail(err error) {
	d.mu.Lock()
	if d.fault == nil {
		d.fault = err
	}
	d.mu.Unlock()
	_ = d.engine.Stop()
}

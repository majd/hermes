package fairplayiokit

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *emulatedRuntime) allocate(size, alignment uint64) (uint64, error) {
	if size == 0 {
		size = 1
	}
	if alignment == 0 || alignment&(alignment-1) != 0 {
		return 0, errors.New("invalid FairPlayIOKit allocation alignment")
	}
	for index, reusable := range r.freeRanges {
		address, overflow := align(reusable.address, alignment)
		if overflow || address < reusable.address || address-reusable.address > reusable.size || size > reusable.size-(address-reusable.address) {
			continue
		}
		end := address + size
		r.freeRanges = append(r.freeRanges[:index], r.freeRanges[index+1:]...)
		if address > reusable.address {
			r.freeRanges = append(r.freeRanges, memoryRange{address: reusable.address, size: address - reusable.address})
		}
		if reusableEnd := reusable.address + reusable.size; end < reusableEnd {
			r.freeRanges = append(r.freeRanges, memoryRange{address: end, size: reusableEnd - end})
		}
		r.allocations[address] = size
		return address, nil
	}
	address, overflow := align(r.nextHeap, alignment)
	if overflow || address < heapBase || size > heapBase+heapSize-address {
		return 0, errors.New("FairPlayIOKit emulated heap is exhausted")
	}
	r.nextHeap = address + size
	r.allocations[address] = size
	return address, nil
}

func (r *emulatedRuntime) release(address uint64) {
	size, ok := r.allocations[address]
	if !ok {
		return
	}
	delete(r.allocations, address)
	r.freeRanges = append(r.freeRanges, memoryRange{address: address, size: size})
	sort.Slice(r.freeRanges, func(left, right int) bool {
		return r.freeRanges[left].address < r.freeRanges[right].address
	})
	merged := r.freeRanges[:0]
	for _, current := range r.freeRanges {
		if len(merged) == 0 {
			merged = append(merged, current)
			continue
		}
		previous := &merged[len(merged)-1]
		if previous.address+previous.size == current.address {
			previous.size += current.size
			continue
		}
		merged = append(merged, current)
	}
	r.freeRanges = merged
}

func (r *emulatedRuntime) copy(data []byte) (uint64, error) {
	address, err := r.allocate(uint64(len(data)), 8)
	if err != nil {
		return 0, err
	}
	if err := r.engine.MemWrite(address, data); err != nil {
		return 0, fmt.Errorf("write FairPlayIOKit heap: %w", err)
	}
	return address, nil
}

func (r *emulatedRuntime) call(ctx context.Context, address uint64, arguments ...uint64) (uint64, error) {
	if len(arguments) > 8 {
		return 0, errors.New("FairPlayIOKit call has more than eight register arguments")
	}
	if err := ctx.Err(); err != nil {
		return 0, fmt.Errorf("execute FairPlayIOKit: %w", err)
	}
	r.mu.Lock()
	r.emulationErr = nil
	r.recentImports = nil
	r.mu.Unlock()
	for index := range 8 {
		value := uint64(0)
		if index < len(arguments) {
			value = arguments[index]
		}
		if err := r.engine.RegWrite(unicorn.RegARM64X0+index, value); err != nil {
			return 0, fmt.Errorf("set FairPlayIOKit argument %d: %w", index, err)
		}
	}
	if err := r.engine.RegWrite(unicorn.RegARM64SP, stackBase+stackSize-16); err != nil {
		return 0, fmt.Errorf("set FairPlayIOKit stack: %w", err)
	}
	if err := r.engine.RegWrite(unicorn.RegARM64LR, stopBase); err != nil {
		return 0, fmt.Errorf("set FairPlayIOKit return address: %w", err)
	}
	if err := r.engine.StartCounted(address, stopBase, 1_000_000_000); err != nil {
		return 0, r.executionError(err)
	}
	r.mu.Lock()
	emulationErr := r.emulationErr
	r.mu.Unlock()
	if emulationErr != nil {
		return 0, emulationErr
	}
	result, err := r.engine.RegRead(unicorn.RegARM64X0)
	if err != nil {
		return 0, fmt.Errorf("read FairPlayIOKit result: %w", err)
	}
	return result, nil
}

func (r *emulatedRuntime) executionError(executionErr error) error {
	pc, readErr := r.engine.RegRead(unicorn.RegARM64PC)
	if readErr == nil {
		registers := make([]uint64, 31)
		registersOK := true
		for index := range registers {
			registers[index], readErr = r.engine.RegRead(unicorn.RegARM64X0 + index)
			registersOK = registersOK && readErr == nil
		}
		stack, stackErr := r.engine.RegRead(unicorn.RegARM64SP)
		if registersOK && stackErr == nil {
			r.mu.Lock()
			imports := strings.Join(r.recentImports, ", ")
			r.mu.Unlock()
			return fmt.Errorf(
				"%w at PC %#x (lr=%#x, sp=%#x, x0=%#x, x8=%#x, x19=%#x, x23=%#x, x24=%#x, x25=%#x, x26=%#x, imports=[%s])",
				executionErr, pc, registers[30], stack, registers[0], registers[8], registers[19], registers[23], registers[24], registers[25], registers[26], imports,
			)
		}
		return fmt.Errorf("%w at PC %#x", executionErr, pc)
	}
	return fmt.Errorf("execute FairPlayIOKit: %w", executionErr)
}

func (r *emulatedRuntime) handleStub(address uint64, _ uint32) {
	name, ok := r.stubNames[address]
	if !ok {
		r.fail(fmt.Errorf("unknown FairPlayIOKit import stub at %#x", address))
		return
	}
	caller, _ := r.engine.RegRead(unicorn.RegARM64LR)
	r.mu.Lock()
	r.recentImports = append(r.recentImports, fmt.Sprintf("%s@%#x", name, caller))
	if len(r.recentImports) > 16 {
		r.recentImports = r.recentImports[len(r.recentImports)-16:]
	}
	r.mu.Unlock()
	if err := r.dispatch(name); err != nil {
		caller, readErr := r.engine.RegRead(unicorn.RegARM64LR)
		if readErr == nil {
			r.fail(fmt.Errorf("FairPlayIOKit import %s called from %#x: %w", name, caller, err))
			return
		}
		r.fail(fmt.Errorf("FairPlayIOKit import %s: %w", name, err))
	}
}

func (r *emulatedRuntime) fail(err error) {
	r.mu.Lock()
	if r.emulationErr == nil {
		r.emulationErr = err
	}
	r.mu.Unlock()
	_ = r.engine.Stop()
}

func (r *emulatedRuntime) dispatch(name string) error {
	arguments := [8]uint64{}
	for index := range arguments {
		value, err := r.engine.RegRead(unicorn.RegARM64X0 + index)
		if err != nil {
			return fmt.Errorf("read argument %d: %w", index, err)
		}
		arguments[index] = value
	}
	result, err := r.dispatchImport(name, arguments)
	if err != nil {
		return err
	}
	if err := r.engine.RegWrite(unicorn.RegARM64X0, result); err != nil {
		return fmt.Errorf("write result: %w", err)
	}
	return nil
}

type importHandler func(string, [8]uint64) (uint64, bool, error)

func (r *emulatedRuntime) dispatchImport(name string, arguments [8]uint64) (uint64, error) {
	handlers := [...]importHandler{
		r.dispatchMemoryImport,
		r.dispatchKernelImport,
		r.dispatchAllocationImport,
		r.dispatchIOKitImport,
		r.dispatchNoopImport,
	}
	for _, handler := range handlers {
		result, handled, err := handler(name, arguments)
		if handled {
			return result, err
		}
	}
	return 0, errors.New("unsupported kernel symbol")
}

func (r *emulatedRuntime) dispatchMemoryImport(name string, arguments [8]uint64) (uint64, bool, error) {
	switch name {
	case "_memcpy", "_memmove":
		result, err := r.memoryCopy(arguments[0], arguments[1], arguments[2])
		return result, true, err
	case "_memset", "_bzero":
		value := byte(arguments[1])
		length := arguments[2]
		if name == "_bzero" {
			value = 0
			length = arguments[1]
		}
		result, err := r.memorySet(arguments[0], value, length)
		return result, true, err
	case "_strlen":
		value, err := r.readCString(arguments[0], 1<<20)
		return uint64(len(value)), true, err
	case "_read_random":
		return 0, true, r.random(arguments[0], arguments[1])
	case "_sysctlbyname":
		result, err := r.sysctl(arguments)
		return result, true, err
	case "_clock_get_calendar_microtime":
		return 0, true, r.writeClock(arguments[0], arguments[1])
	default:
		return 0, false, nil
	}
}

func (r *emulatedRuntime) dispatchKernelImport(name string, arguments [8]uint64) (uint64, bool, error) {
	switch name {
	case "_host_priv_self":
		return uint64(r.host.hostSelf()), true, nil
	case "_host_get_special_port":
		result, err := r.hostGetSpecialPort(arguments)
		return result, true, err
	case "_mig_get_reply_port":
		return uint64(r.host.replyPort()), true, nil
	case "_kmem_alloc", "_kmem_alloc_external":
		result, err := r.kmemAllocate(arguments[1], arguments[2])
		return result, true, err
	case "_vm_map_copyin":
		result, err := r.vmMapCopyin(arguments)
		return result, true, err
	case "_vm_map_copyout":
		result, err := r.vmMapCopyout(arguments)
		return result, true, err
	case "_aes_decrypt_key":
		result, err := r.aesDecryptKey(arguments[0], arguments[1], arguments[2])
		return result, true, err
	case "_aes_decrypt_cbc":
		result, err := r.aesDecryptCBC(arguments)
		return result, true, err
	default:
		return 0, false, nil
	}
}

func (r *emulatedRuntime) dispatchAllocationImport(name string, arguments [8]uint64) (uint64, bool, error) {
	switch name {
	case "_IOMalloc", "_IOMalloc_external", "_IOMallocData", "_IOMallocData_external",
		"_IOMallocZero_external", "_IOMallocZeroData_external", "_IOLockAlloc", "_IORWLockAlloc", "__ZN8OSObjectnwEm":
		size := arguments[0]
		if name == "_IOLockAlloc" || name == "_IORWLockAlloc" {
			size = 8
		}
		result, err := r.allocate(size, 8)
		return result, true, err
	case "_IOMallocTypeImpl":
		size, err := r.typedAllocationSize(arguments[0])
		if err != nil {
			return 0, true, err
		}
		result, err := r.allocate(size, 8)
		return result, true, err
	case "_IOMallocTypeVarImpl", "_OSObject_typed_operator_new":
		result, err := r.allocate(arguments[1], 8)
		return result, true, err
	case "_IOMallocAligned", "_IOMallocAligned_external":
		result, err := r.allocate(arguments[0], max(arguments[1], uint64(8)))
		return result, true, err
	case "_kmem_free", "_kmem_free_external", "_vm_deallocate":
		r.release(arguments[1])
		return 0, true, nil
	case "_IOFree", "_IOFreeAligned", "_IOFreeData", "_IOLockFree", "_OSObject_typed_operator_delete":
		r.release(arguments[0])
		return 0, true, nil
	case "_IOFreeTypeImpl", "_IOFreeTypeVarImpl":
		r.release(arguments[1])
		return 0, true, nil
	default:
		return 0, false, nil
	}
}

func (r *emulatedRuntime) dispatchIOKitImport(name string, arguments [8]uint64) (uint64, bool, error) {
	switch name {
	case "__ZN9IOService15serviceMatchingEPKcP12OSDictionary":
		return arguments[0], true, nil
	case "__ZN9IOService14waitForServiceEP12OSDictionaryP13mach_timespec":
		result, err := r.waitForService(arguments[0])
		return result, true, err
	case "__ZN24IOBufferMemoryDescriptor17inTaskWithOptionsEP4taskjmm":
		result, err := r.newBufferDescriptor(arguments[2])
		return result, true, err
	case "__ZN18IOMemoryDescriptor16withAddressRangeEyyjP4task":
		result, err := r.newBufferDescriptorAt(arguments[0], arguments[1])
		return result, true, err
	case "$IOBufferMemoryDescriptor.prepare":
		result, err := r.prepareBufferDescriptor(arguments[0])
		return result, true, err
	case "$IOBufferMemoryDescriptor.complete":
		return 0, true, nil
	case "$IOBufferMemoryDescriptor.getVirtualAddress":
		result, err := r.bufferDescriptorAddress(arguments[0])
		return result, true, err
	case "$IOMemoryDescriptor.readBytes":
		result, err := r.memoryDescriptorRead(arguments[0], arguments[1], arguments[2], arguments[3])
		return result, true, err
	case "$IOMemoryDescriptor.writeBytes":
		result, err := r.memoryDescriptorWrite(arguments[0], arguments[1], arguments[2], arguments[3])
		return result, true, err
	case "$OSObject.retain":
		return arguments[0], true, nil
	case "$OSObject.release":
		return 0, true, nil
	case "$IOAESAccelerator.performAES":
		result, err := r.performAES(arguments)
		return result, true, err
	default:
		return 0, false, nil
	}
}

func (r *emulatedRuntime) dispatchNoopImport(name string, _ [8]uint64) (uint64, bool, error) {
	switch name {
	case "_lck_rw_done":
		return 2, true, nil
	case "_mach_msg_destroy_from_kernel_proper", "_ipc_port_release_send",
		"_vm_map_copy_discard", "_vm_map_wire", "_vm_map_wire_external", "_vm_map_unwire", "_vm_map_unwire_external",
		"_IOLog", "_IOLogv",
		"_IOLockLock", "_IOLockUnlock", "_IOLockWakeup", "_IORWLockFree",
		"_IORWLockRead", "_IORWLockWrite", "_IORWLockUnlock",
		"_lck_mtx_lock", "_lck_mtx_unlock", "_lck_rw_lock_exclusive", "_lck_rw_unlock_exclusive",
		"__ZN8OSObjectdlEPvm":
		return 0, true, nil
	case "_IOLockSleep":
		return 0, true, nil
	default:
		return 0, false, nil
	}
}

func unsupportedIOAESKey(data []byte) error {
	if len(data) < 40 {
		return errors.New("invalid IOAES key descriptor")
	}
	handle := binary.LittleEndian.Uint32(data[36:40])
	if handle != 0 {
		return fmt.Errorf("hardware-backed IOAES key handle %#x is unavailable in software emulation", handle)
	}
	return errors.New("IOAES software-key operation is not implemented")
}

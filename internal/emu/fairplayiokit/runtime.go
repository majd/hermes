package fairplayiokit

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"github.com/majd/hermes/internal/sap/unicorn"
)

const (
	maximumShimTransfer = uint64(64 << 20)
	stubStride          = uint64(16)
)

type hostRuntime interface {
	close() error
	hostSelf() uint32
	taskSelf() uint32
	fairPlayPort(host uint32, node, which int32) (uint32, error)
	replyPort() uint32
	readTaskMemory(address, size uint64) ([]byte, error)
	writeTaskMemory(address uint64, data []byte) error
	performAES(source, iv []byte, operation uint32, keyData []byte) ([]byte, []byte, error)
	sysctl(name string) ([]byte, error)
}

type emulatedRuntime struct {
	engine *unicorn.Engine
	host   hostRuntime
	hooks  []*unicorn.Hook

	mu                   sync.Mutex
	nextHeap             uint64
	nextStub             uint64
	nextShimData         uint64
	stubNames            map[uint64]string
	bound                map[string]uint64
	kernelPages          map[uint64]struct{}
	allocations          map[uint64]uint64
	freeRanges           []memoryRange
	emulationErr         error
	recentImports        []string
	pageShiftData        uint64
	kernelTask           uint64
	ndrRecord            uint64
	aesVtable            uint64
	bufferVtable         uint64
	deterministicEntropy bool
	randomSeed           [sha256.Size]byte
	randomCounter        uint64
	randomCalls          []runtimeRandomCall
	randomWordOverride   *uint32
	clockCounter         uint64
}

type runtimeRandomCall struct {
	address      uint64
	size         uint64
	startCounter uint64
	caller       uint64
	tableAddress uint64
}

type memoryRange struct {
	address uint64
	size    uint64
}

func newRuntime(engine *unicorn.Engine, host hostRuntime) (*emulatedRuntime, error) {
	runtime := &emulatedRuntime{
		engine:       engine,
		host:         host,
		nextHeap:     heapBase,
		nextStub:     stubBase,
		nextShimData: shimDataBase,
		stubNames:    make(map[uint64]string),
		bound:        make(map[string]uint64),
		kernelPages:  make(map[uint64]struct{}),
		allocations:  make(map[uint64]uint64),
	}
	if seeded, ok := host.(interface{ runtimeEntropySeed() []byte }); ok {
		seed := seeded.runtimeEntropySeed()
		if len(seed) != 0 {
			runtime.deterministicEntropy = true
			runtime.randomSeed = sha256.Sum256(append([]byte("\x69\x70\x61\x74\x6f\x6f\x6c\x2d\x66\x61\x69\x72\x70\x6c\x61\x79\x69\x6f\x6b\x69\x74\x2d\x72\x61\x6e\x64\x6f\x6d\x2d\x76\x31"), seed...))
		}
	}
	for _, region := range []struct {
		address uint64
		size    uint64
	}{
		{heapBase, heapSize},
		{stubBase, stubSize},
		{stackBase, stackSize},
		{stopBase, driverPageSize},
	} {
		if err := engine.MemMap(region.address, region.size); err != nil {
			return nil, fmt.Errorf("map runtime region at %#x: %w", region.address, err)
		}
	}
	if err := engine.MemWrite(stopBase, returnInstruction); err != nil {
		return nil, fmt.Errorf("write runtime stop instruction: %w", err)
	}
	hook, err := engine.AddCodeHook(stubBase, stubBase+stubSize-1, runtime.handleStub)
	if err != nil {
		return nil, fmt.Errorf("install runtime import hook: %w", err)
	}
	runtime.hooks = append(runtime.hooks, hook)
	return runtime, nil
}

func (r *emulatedRuntime) close() error {
	if r == nil {
		return nil
	}
	var errs []error
	for _, hook := range r.hooks {
		if err := hook.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	r.hooks = nil
	return errors.Join(errs...)
}

func (r *emulatedRuntime) installInstructionShims(instructions map[uint64]uint32) error {
	if len(instructions) == 0 {
		return nil
	}
	addresses := make([]uint64, 0, len(instructions))
	for address := range instructions {
		addresses = append(addresses, address)
	}
	hooks, err := r.engine.AddCodeHooks(addresses, func(address uint64, _ uint32) {
		instruction, ok := instructions[address]
		if !ok {
			return
		}
		if err := r.emulateInstruction(instruction); err != nil {
			r.fail(err)
		}
	})
	if err != nil {
		return fmt.Errorf("install ARM64 compatibility hook: %w", err)
	}
	r.hooks = append(r.hooks, hooks...)
	return nil
}

func (r *emulatedRuntime) emulateInstruction(instruction uint32) error {
	const (
		eor3Mask   = uint32(0xffe0_8000)
		eor3Opcode = uint32(0xce00_0000)
	)
	if instruction&eor3Mask != eor3Opcode {
		return fmt.Errorf("unsupported emulated ARM64 instruction %#08x", instruction)
	}
	destination := int(instruction & 0x1f)
	left := int((instruction >> 5) & 0x1f)
	right := int((instruction >> 16) & 0x1f)
	addend := int((instruction >> 10) & 0x1f)
	leftValue, err := r.engine.RegRead128(unicorn.RegARM64Q0 + left)
	if err != nil {
		return fmt.Errorf("read EOR3 left operand: %w", err)
	}
	rightValue, err := r.engine.RegRead128(unicorn.RegARM64Q0 + right)
	if err != nil {
		return fmt.Errorf("read EOR3 right operand: %w", err)
	}
	addendValue, err := r.engine.RegRead128(unicorn.RegARM64Q0 + addend)
	if err != nil {
		return fmt.Errorf("read EOR3 addend: %w", err)
	}
	for index := range leftValue {
		leftValue[index] ^= rightValue[index] ^ addendValue[index]
	}
	if err := r.engine.RegWrite128(unicorn.RegARM64Q0+destination, leftValue); err != nil {
		return fmt.Errorf("write EOR3 result: %w", err)
	}
	return nil
}

func (r *emulatedRuntime) bind(name string) (uint64, error) {
	if address, ok := r.bound[name]; ok {
		return address, nil
	}
	var (
		address uint64
		err     error
	)
	switch name {
	case "_kernel_task":
		if r.kernelTask == 0 {
			data := make([]byte, 8)
			binary.LittleEndian.PutUint32(data, r.host.taskSelf())
			r.kernelTask, err = r.copy(data)
		}
		address = r.kernelTask
	case "_PAGE_SHIFT_CONST":
		if r.pageShiftData == 0 {
			data := make([]byte, 4)
			binary.LittleEndian.PutUint32(data, 14)
			r.pageShiftData, err = r.copy(data)
		}
		address = r.pageShiftData
	case "_NDR_record":
		if r.ndrRecord == 0 {
			r.ndrRecord, err = r.copy([]byte{0, 0, 0, 0, 1, 0, 0, 0})
		}
		address = r.ndrRecord
	default:
		address, err = r.stub(name)
	}
	if err != nil {
		return 0, err
	}
	r.bound[name] = address
	return address, nil
}

// bindAt preserves the original address of the handful of imported kernel
// data objects which prelinked KEXT code may access with direct ADRP/ADD
// sequences as well as through its GOT. Function imports still use host
// dispatch stubs.
func (r *emulatedRuntime) bindAt(name string, address uint64) (uint64, error) {
	data, ok := emulatedKernelData(name, r.host)
	if !ok {
		return r.bind(name)
	}
	if existing, ok := r.bound[name]; ok {
		return existing, nil
	}
	page := address &^ (driverPageSize - 1)
	if _, ok := r.kernelPages[page]; !ok {
		if err := r.engine.MemMap(page, driverPageSize); err != nil {
			return 0, fmt.Errorf("map emulated kernel data page at %#x: %w", page, err)
		}
		r.kernelPages[page] = struct{}{}
	}
	if address < page || uint64(len(data)) > driverPageSize-(address-page) {
		return 0, fmt.Errorf("emulated kernel data %s crosses a page", name)
	}
	if err := r.engine.MemWrite(address, data); err != nil {
		return 0, fmt.Errorf("write emulated kernel data %s: %w", name, err)
	}
	r.bound[name] = address
	switch name {
	case "_kernel_task":
		r.kernelTask = address
	case "_PAGE_SHIFT_CONST":
		r.pageShiftData = address
	case "_NDR_record":
		r.ndrRecord = address
	}
	return address, nil
}

func emulatedKernelData(name string, host hostRuntime) ([]byte, bool) {
	switch name {
	case "_kernel_task":
		data := make([]byte, 8)
		binary.LittleEndian.PutUint32(data, host.taskSelf())
		return data, true
	case "_PAGE_SHIFT_CONST":
		data := make([]byte, 4)
		binary.LittleEndian.PutUint32(data, 14)
		return data, true
	case "_NDR_record":
		return []byte{0, 0, 0, 0, 1, 0, 0, 0}, true
	case "_ipc_kernel_map":
		data := make([]byte, 8)
		binary.LittleEndian.PutUint64(data, uint64(host.taskSelf()))
		return data, true
	default:
		return nil, false
	}
}

func (r *emulatedRuntime) stub(name string) (uint64, error) {
	if address, ok := r.bound[name]; ok {
		return address, nil
	}
	if r.nextStub > shimDataBase-stubStride {
		return 0, errors.New("FairPlayIOKit import stub region is full")
	}
	address := r.nextStub
	r.nextStub += stubStride
	if err := r.engine.MemWrite(address, returnInstruction); err != nil {
		return 0, fmt.Errorf("write import stub %s: %w", name, err)
	}
	r.stubNames[address] = name
	r.bound[name] = address
	return address, nil
}

func (r *emulatedRuntime) copyShimData(data []byte) (uint64, error) {
	address, overflow := align(r.nextShimData, 8)
	if overflow || address < shimDataBase || uint64(len(data)) > shimDataBase+shimDataSize-address {
		return 0, errors.New("FairPlayIOKit shim data region is full")
	}
	if err := r.engine.MemWrite(address, data); err != nil {
		return 0, fmt.Errorf("write FairPlayIOKit shim data: %w", err)
	}
	r.nextShimData = address + uint64(len(data))
	return address, nil
}

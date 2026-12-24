package fairplayiokit

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"github.com/majd/hermes/internal/pins"
)

const (
	fairPlayUserClientObjectSize = pins.FairPlayUserClientObjectSize
	fairPlayProviderVtableSize   = pins.FairPlayProviderVtableSize
	fairPlayProviderOffset       = pins.FairPlayProviderOffset
	fairPlayConnectionOffset     = pins.FairPlayConnectionOffset
	fairPlaySendMethodOffset     = pins.FairPlaySendMethodOffset
	fairPlaySelector22Offset     = pins.FairPlaySelector22Offset
	fairPlaySelector23Offset     = pins.FairPlaySelector23Offset
)

type userClientBridge struct {
	context    context.Context
	runtime    *emulatedRuntime
	userClient uint64
	methods    map[uint32]uint64
	mu         sync.Mutex
}

type userClientSymbols struct {
	send, selector22, selector23                         uint64
	providerSend, providerSelector22, providerSelector23 uint64
}

func resolveUserClientSymbols(image *loadedImage) (userClientSymbols, error) {
	names := [...]string{"$hermes.ucSendFPMessage", "$hermes.ucSelector22", "$hermes.ucSelector23", "$hermes.providerSendFPMessage", "$hermes.providerSelector22", "$hermes.providerSelector23"}
	values := [len(names)]uint64{}
	for index, name := range names {
		value, err := image.symbol(name)
		if err != nil {
			return userClientSymbols{}, err
		}
		values[index] = value
	}
	return userClientSymbols{values[0], values[1], values[2], values[3], values[4], values[5]}, nil
}

func newUserClientBridge(ctx context.Context, runtime *emulatedRuntime, image *loadedImage) (*userClientBridge, error) {
	if ctx == nil {
		return nil, errors.New("FairPlayIOKit user-client context is nil")
	}
	if runtime == nil || image == nil {
		return nil, errors.New("FairPlayIOKit user-client runtime is unavailable")
	}
	symbols, err := resolveUserClientSymbols(image)
	if err != nil {
		return nil, err
	}
	vtable := make([]byte, fairPlayProviderVtableSize)
	binary.LittleEndian.PutUint64(vtable[fairPlaySendMethodOffset:], symbols.providerSend)
	binary.LittleEndian.PutUint64(vtable[fairPlaySelector22Offset:], symbols.providerSelector22)
	binary.LittleEndian.PutUint64(vtable[fairPlaySelector23Offset:], symbols.providerSelector23)
	vtableAddress, err := runtime.copyShimData(vtable)
	if err != nil {
		return nil, fmt.Errorf("create FairPlayIOKit provider vtable: %w", err)
	}
	provider := make([]byte, 0x88)
	binary.LittleEndian.PutUint64(provider, vtableAddress)
	providerAddress, err := runtime.copy(provider)
	if err != nil {
		return nil, fmt.Errorf("create FairPlayIOKit provider: %w", err)
	}
	userClient := make([]byte, fairPlayUserClientObjectSize)
	binary.LittleEndian.PutUint64(userClient[fairPlayProviderOffset:], providerAddress)
	binary.LittleEndian.PutUint64(userClient[fairPlayConnectionOffset:], uint64(runtime.host.taskSelf()))
	userClientAddress, err := runtime.copy(userClient)
	if err != nil {
		return nil, fmt.Errorf("create FairPlayIOKit user client: %w", err)
	}
	return &userClientBridge{
		context:    ctx,
		runtime:    runtime,
		userClient: userClientAddress,
		methods: map[uint32]uint64{
			pins.FairPlayUserClientSendSelector: symbols.send,
			pins.FairPlayUserClientSelector22:   symbols.selector22,
			pins.FairPlayUserClientSelector23:   symbols.selector23,
		},
	}, nil
}

func (b *userClientBridge) method(selector uint32, inputSize, outputCapacity uint64) (uint64, uint64, error) {
	method, ok := b.methods[selector]
	if !ok {
		return 0, 0, fmt.Errorf("unsupported FairPlayIOKit user-client selector %d", selector)
	}
	expectedInput, expectedOutput := uint64(0), uint64(4)
	if selector == pins.FairPlayUserClientSendSelector {
		expectedInput, expectedOutput = pins.FairPlayMessageSize, pins.FairPlayMessageSize
	}
	if inputSize != expectedInput {
		return 0, 0, fmt.Errorf("FairPlayIOKit selector %d input has size %#x, expected %#x", selector, inputSize, expectedInput)
	}
	if outputCapacity < expectedOutput {
		return 0, 0, fmt.Errorf("FairPlayIOKit selector %d output capacity %#x is smaller than %#x", selector, outputCapacity, expectedOutput)
	}
	return method, expectedOutput, nil
}

func (b *userClientBridge) Call(ctx context.Context, selector uint32, input []byte, outputCapacity uint64) (uint32, []byte, error) {
	if b == nil || b.runtime == nil {
		return 0, nil, errors.New("FairPlayIOKit user-client bridge is unavailable")
	}
	if ctx == nil {
		return 0, nil, errors.New("FairPlayIOKit user-client context is nil")
	}
	if err := ctx.Err(); err != nil {
		return 0, nil, err
	}
	method, expectedOutput, err := b.method(selector, uint64(len(input)), outputCapacity)
	if err != nil {
		return 0, nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	inputAddress, err := b.runtime.copy(input)
	if err != nil {
		return 0, nil, fmt.Errorf("copy FairPlayIOKit selector %d input: %w", selector, err)
	}
	defer b.runtime.release(inputAddress)
	outputAddress, err := b.runtime.allocate(expectedOutput, 8)
	if err != nil {
		return 0, nil, fmt.Errorf("allocate FairPlayIOKit selector %d output: %w", selector, err)
	}
	defer b.runtime.release(outputAddress)
	if _, err := b.runtime.memorySet(outputAddress, 0, expectedOutput); err != nil {
		return 0, nil, err
	}
	arguments := []uint64{b.userClient, outputAddress}
	if selector == pins.FairPlayUserClientSendSelector {
		arguments = []uint64{b.userClient, inputAddress, outputAddress}
	}
	status, err := b.runtime.call(ctx, method, arguments...)
	if err != nil {
		return 0, nil, fmt.Errorf("execute FairPlayIOKit selector %d: %w", selector, err)
	}
	output, err := b.runtime.engine.MemRead(outputAddress, expectedOutput)
	if err != nil {
		return 0, nil, fmt.Errorf("read FairPlayIOKit selector %d output: %w", selector, err)
	}
	return uint32(status), output, nil
}

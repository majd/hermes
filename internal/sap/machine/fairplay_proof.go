package machine

import (
	"context"
	"errors"
	"fmt"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/machineruntime"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
)

type MachResponse struct {
	Message []byte
	OOL1    []byte
	OOL2    []byte
}

type MachTransport func(request, outOfLine []byte) (MachResponse, error)

// OpenFairPlayRuntime connects the current macOS CoreFP client to an emulated
// fairplayd Mach transport.
func OpenFairPlayRuntime(ctx context.Context, bundle assets.Bundle, transport MachTransport) (*Machine, error) {
	if transport == nil {
		return nil, errors.New("FairPlay Mach transport is unavailable")
	}
	machine, exports, err := openRuntime(ctx, bundle, runtimeOptions{shims: shimOptions{machTransport: transport}})
	if err != nil {
		return nil, err
	}
	machine.entry = entryPoints{
		dispose:            exports[pins.AMSDispose],
		fairPlayInitialize: exports[pins.AMSFairPlayInitialize],
		fairPlayKBSync:     exports[pins.AMSFairPlayKBSync],
		fairPlayImport:     exports[pins.AMSFairPlayImport],
	}
	return machine, nil
}

func (m *Machine) FairPlayProofInitialize(hardwareID []byte) (uint64, error) {
	if len(hardwareID) != 6 {
		return 0, errors.New("FairPlay proof machine identity must contain six bytes")
	}
	hardware, err := machineruntime.HardwareBlock(hardwareID)
	if err != nil {
		return 0, err
	}
	m.BeginCall()
	defer m.ClearScratch()
	hardwareAddress, err := m.Scratch(hardware, uint64(len(hardware)))
	if err != nil {
		return 0, err
	}
	path := append([]byte("/Users/Shared/SC Info"), 0)
	pathAddress, err := m.Scratch(path, uint64(len(path)))
	clear(path)
	if err != nil {
		return 0, err
	}
	contextField, err := m.Scratch(nil, 8)
	if err != nil {
		return 0, err
	}
	status, err := m.Invoke(m.entry.fairPlayInitialize, 0, hardwareAddress, pathAddress, contextField)
	if err != nil {
		return 0, err
	}
	if int32(status) != 0 {
		return 0, fmt.Errorf("FairPlay proof initialization returned %d", int32(status))
	}
	value, err := m.ReadUint64(contextField)
	if err != nil {
		return 0, err
	}
	if value == 0 {
		return 0, errors.New("FairPlay proof initialization returned a null context")
	}
	return value, nil
}

func (m *Machine) FairPlayProofKBSync(contextValue, dsid uint64) ([]byte, error) {
	if contextValue == 0 || dsid == 0 {
		return nil, errors.New("FairPlay proof requires a context and DSID")
	}
	m.BeginCall()
	defer m.ClearScratch()
	outputField, err := m.Scratch(nil, 8)
	if err != nil {
		return nil, err
	}
	lengthField, err := m.Scratch(nil, 4)
	if err != nil {
		return nil, err
	}
	status, err := m.Invoke(m.entry.fairPlayKBSync, contextValue, dsid, 0, 8, outputField, lengthField)
	if err != nil {
		return nil, err
	}
	if int32(status) != 0 {
		return nil, fmt.Errorf("FairPlay proof kbsync returned %d", int32(status))
	}
	pointer, err := m.ReadUint64(outputField)
	if err != nil {
		return nil, err
	}
	length, err := m.ReadUint32(lengthField)
	if err != nil {
		return nil, err
	}
	if length == 0 || uint64(length) > maxOutputSize || pointer == 0 {
		return nil, errors.New("FairPlay proof kbsync returned invalid output")
	}
	output, err := m.engine.MemRead(pointer, uint64(length))
	return output, errors.Join(err, m.dispose(pointer))
}

func (m *Machine) FairPlayImportKeybag(contextValue uint64, keybag []byte) error {
	if contextValue == 0 || len(keybag) == 0 || len(keybag) > 1<<20 {
		return errors.New("FairPlay keybag input is invalid")
	}
	m.BeginCall()
	defer m.ClearScratch()
	keybagAddress, err := m.Scratch(keybag, uint64(len(keybag)))
	if err != nil {
		return err
	}
	outputField, err := m.Scratch(nil, 8)
	if err != nil {
		return err
	}
	countField, err := m.Scratch(nil, 4)
	if err != nil {
		return err
	}
	status, err := m.Invoke(m.entry.fairPlayImport, contextValue, keybagAddress, uint64(len(keybag)), outputField, countField)
	if err != nil {
		return err
	}
	pointer, pointerErr := m.ReadUint64(outputField)
	if pointerErr == nil && pointer != 0 {
		pointerErr = m.dispose(pointer)
	}
	if int32(status) != 0 {
		return errors.Join(fmt.Errorf("FairPlay keybag import returned %d", int32(status)), pointerErr)
	}
	return pointerErr
}

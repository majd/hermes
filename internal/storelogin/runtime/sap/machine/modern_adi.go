package machine

import (
	"context"
	"errors"
	"fmt"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/machineruntime"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
	storeprofile "github.com/majd/hermes/internal/storelogin/runtime/store/profile"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

const (
	modernADIStatePath       = "/var/db/fpsd/adi/adi.pb"
	modernADIDBase           = uint64(0x0000200000000000)
	modernFairPlayDBase      = uint64(0x0000600000000000)
	modernFairPlayKextRegion = uint64(0x0000700000000000)
)

// ModernADI runs the ADI implementation embedded in the pinned macOS 27
// commerce image. Apple Store otp/1.5 provisioning requires this generation;
// the Sierra implementation cannot consume its settingInfo payload.
type ModernADI struct {
	runtime       *Machine
	daemon        *Machine
	fairplay      *Machine
	kernel        *Machine
	kernelContext uint64
	storeGlobal   uint32
	daemonHandler uint64
	entries       profileformat.RuntimeEntries
	kextBase      uint64
}

func OpenModernADI(ctx context.Context, bundle assets.Bundle, identifier, state []byte) (*ModernADI, error) {
	if len(identifier) != 16 {
		return nil, errors.New("modern ADI host UUID must be 16 bytes")
	}
	entries, err := storeprofile.RuntimeEntries(ctx)
	if err != nil {
		return nil, err
	}
	kextBase := modernFairPlayKextRegion + entries.FairPlayKextPageOffset
	runtime, daemon, fairplay, err := openModernADIProcesses(ctx, bundle)
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			closeMachines(runtime, daemon, fairplay)
		}
	}()
	configureModernADIProcesses(identifier, state, runtime, daemon, fairplay)
	kernel, err := openModernADIKernel(ctx, bundle, kextBase)
	if err != nil {
		return nil, err
	}
	defer func() {
		if !ready && kernel != nil {
			_ = kernel.Close()
		}
	}()
	if kernel != nil {
		copy(kernel.services.hostUUID[:], identifier)
	}
	adi := &ModernADI{runtime: runtime, daemon: daemon, fairplay: fairplay, kernel: kernel, entries: entries, kextBase: kextBase}
	if kernel != nil {
		kernel.services.machRPCHandler = adi.handleFairPlayMachRPC
		if err := adi.initializeFairPlayKernel(); err != nil {
			return nil, err
		}
	}
	fairplay.services.fairPlayHandler = adi.handleFairPlayMessage
	if _, err = fairplay.Invoke(modernFairPlayDBase+entries.FairPlayDMain, 0, 0, 0); err != nil {
		return nil, fmt.Errorf("initialize modern FairPlay daemon: %w", err)
	}
	daemon.services.fairPlayHandler = adi.handleFairPlayMessage
	runtime.services.fairPlayHandler = adi.handleFairPlayMessage
	if err := adi.initializeDaemon(); err != nil {
		return nil, err
	}
	ready = true
	return adi, nil
}

func configureModernADIProcesses(identifier, state []byte, machines ...*Machine) {
	for _, machine := range machines {
		copy(machine.services.hostUUID[:], identifier)
	}
	if len(state) != 0 && len(machines) > 1 {
		machines[1].services.adiFiles[modernADIStatePath] = append([]byte(nil), state...)
	}
}

func openModernADIProcesses(ctx context.Context, bundle assets.Bundle) (*Machine, *Machine, *Machine, error) {
	runtime, _, err := openRuntime(ctx, bundle, runtimeOptions{extraImages: []imageSpec{{name: "commerce", data: bundle.Commerce, base: storeAgentBase}}, shims: shimOptions{zeroReturnAliases: storeAgentZeroReturnAliases}})
	if err != nil {
		return nil, nil, nil, err
	}
	daemon, _, err := openRuntime(ctx, bundle, runtimeOptions{extraImages: []imageSpec{{name: "adid", data: bundle.ADID, base: modernADIDBase}}, shims: shimOptions{pauseRunLoop: true}})
	if err != nil {
		_ = runtime.Close()
		return nil, nil, nil, fmt.Errorf("open modern ADI daemon: %w", err)
	}
	fairplay, _, err := openRuntime(ctx, bundle, runtimeOptions{extraImages: []imageSpec{{name: "fairplayd", data: bundle.FairPlayD, base: modernFairPlayDBase}}, shims: shimOptions{pauseRunLoop: true}})
	if err != nil {
		closeMachines(runtime, daemon)
		return nil, nil, nil, fmt.Errorf("open modern FairPlay daemon: %w", err)
	}
	return runtime, daemon, fairplay, nil
}

func openModernADIKernel(ctx context.Context, bundle assets.Bundle, base uint64) (*Machine, error) {
	if len(bundle.FairPlayKext) == 0 {
		return nil, nil
	}
	kernel, _, err := openRuntime(ctx, bundle, runtimeOptions{extraImages: []imageSpec{{name: "FairPlayIOKit", data: bundle.FairPlayKext, base: base, kernelBase: pins.MacOSKernelCollectionBase}}})
	if err != nil {
		return nil, fmt.Errorf("open modern FairPlay kernel client: %w", err)
	}
	return kernel, nil
}

func closeMachines(machines ...*Machine) {
	for _, machine := range machines {
		if machine != nil {
			_ = machine.Close()
		}
	}
}

func (a *ModernADI) initializeFairPlayKernel() error {
	a.kernel.BeginCall()
	defer a.kernel.ClearScratch()
	if _, err := a.kernel.Invoke(a.kextBase + a.entries.FairPlayKext[profileformat.EntryKextStart]); err != nil {
		return fmt.Errorf("start modern FairPlay kernel: %w", err)
	}
	status, err := a.kernel.Invoke(a.kextBase + a.entries.FairPlayKext[profileformat.EntryKextSetup])
	if err != nil {
		return fmt.Errorf("set up modern FairPlay kernel: %w", err)
	}
	if int32(status) != 0 {
		return fmt.Errorf("set up modern FairPlay kernel: status %d", int32(status))
	}
	output, err := a.kernel.Scratch(nil, 8)
	if err != nil {
		return err
	}
	task, err := a.kernel.services.allocate(0x1000)
	if err != nil {
		return fmt.Errorf("allocate modern FairPlay kernel task: %w", err)
	}
	if err := a.kernel.engine.MemWrite(task, make([]byte, 0x1000)); err != nil {
		return fmt.Errorf("initialize modern FairPlay kernel task: %w", err)
	}
	status, err = a.kernel.Invoke(a.kextBase+a.entries.FairPlayKext[profileformat.EntryKextInit], 0, output, 0, task)
	if err != nil {
		return fmt.Errorf("initialize modern FairPlay kernel session: %w", err)
	}
	if int32(status) != 0 {
		return fmt.Errorf("initialize modern FairPlay kernel session: status %d", int32(status))
	}
	context, err := a.kernel.ReadUint64(output)
	if err != nil {
		return err
	}
	if context == 0 {
		return errors.New("modern FairPlay kernel returned no session context")
	}
	a.kernelContext = context
	return nil
}

func (a *ModernADI) ImportKeyBag(hardwareID, keyBag []byte) error {
	if a == nil || a.runtime == nil {
		return errors.New("modern ADI runtime is unavailable")
	}
	hardware, err := machineruntime.HardwareBlock(hardwareID)
	if err != nil {
		return err
	}
	a.runtime.BeginCall()
	defer a.runtime.ClearScratch()
	hardwareAddress, err := a.runtime.Scratch(hardware, uint64(len(hardware)))
	if err != nil {
		return err
	}
	path := append([]byte(storeAgentSCInfoPath), 0)
	pathAddress, err := a.runtime.Scratch(path, uint64(len(path)))
	if err != nil {
		return err
	}
	contextField, err := a.runtime.Scratch(nil, 4)
	if err != nil {
		return err
	}
	status, err := a.runtime.Invoke(storeAgentBase+a.entries.Commerce[profileformat.EntryStoreGlobalInit], 0, hardwareAddress, pathAddress, contextField)
	if err != nil {
		return fmt.Errorf("initialize FairPlay keybag context: %w", err)
	}
	if int32(status) != 0 {
		return fmt.Errorf("initialize FairPlay keybag context: status %d", int32(status))
	}
	global, err := a.runtime.ReadUint32(contextField)
	if err != nil {
		return err
	}
	if global == 0 {
		return errors.New("initialize FairPlay keybag context: null context")
	}
	keyBagAddress, err := a.runtime.Scratch(keyBag, uint64(len(keyBag)))
	if err != nil {
		return err
	}
	status, err = a.runtime.Invoke(storeAgentBase+a.entries.Commerce[profileformat.EntryKeyBagImport], uint64(global), keyBagAddress, uint64(len(keyBag)))
	if err != nil {
		return fmt.Errorf("import FairPlay keybag: %w", err)
	}
	if int32(status) != 0 {
		return fmt.Errorf("import FairPlay keybag: status %d", int32(status))
	}
	a.storeGlobal = global
	return nil
}

func (a *ModernADI) handleFairPlayMessage(input, indirect []byte, outputSize int) ([]byte, []byte, int32, error) {
	if a.kernel != nil {
		a.kernel.BeginCall()
		defer a.kernel.ClearScratch()
		message, err := a.kernel.Scratch(indirect, uint64(len(indirect)))
		if err != nil {
			return nil, nil, 0, err
		}
		status, err := a.kernel.Invoke(a.kextBase+a.entries.FairPlayKext[profileformat.EntryKextMessage], message, uint64(len(indirect)), a.kernelContext)
		if err != nil {
			return nil, nil, 0, fmt.Errorf("run modern FairPlay kernel message: %w", err)
		}
		updated, err := a.kernel.engine.MemRead(message, uint64(len(indirect)))
		if err != nil {
			return nil, nil, 0, fmt.Errorf("read modern FairPlay kernel message: %w", err)
		}
		output := append([]byte(nil), input...)
		if len(output) > outputSize {
			output = output[:outputSize]
		}
		return output, updated, int32(status), nil
	}
	if a.fairplay.services.machPortCallback == 0 {
		return nil, nil, 0, errors.New("modern FairPlay daemon installed no message callback")
	}
	a.fairplay.BeginCall()
	defer a.fairplay.ClearScratch()
	message, err := a.fairplay.Scratch(indirect, uint64(len(indirect)))
	if err != nil {
		return nil, nil, 0, err
	}
	_, err = a.fairplay.Invoke(
		a.fairplay.services.machPortCallback,
		fakeHandle,
		message,
		uint64(len(indirect)),
		a.fairplay.services.machPortInfo,
	)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("run modern FairPlay message callback: %w", err)
	}
	updated, err := a.fairplay.engine.MemRead(message, uint64(len(indirect)))
	if err != nil {
		return nil, nil, 0, fmt.Errorf("read modern FairPlay daemon message: %w", err)
	}
	output := append([]byte(nil), input...)
	if len(output) > outputSize {
		output = output[:outputSize]
	}
	return output, updated, 0, nil
}

package machine

import (
	"context"
	"fmt"
	"maps"
	"time"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/machineruntime"
	"github.com/majd/hermes/internal/sap/unicorn"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/machimage"
	storeprofile "github.com/majd/hermes/internal/storelogin/runtime/store/profile"
)

// The macOS keybag-import path synchronously executes the obfuscated
// fairplayd handler through the Unicorn Mach transport and can take several
// minutes on a single core. The bound still prevents an unbounded guest loop.
const sapGuestTimeout = 10 * time.Minute

const (
	returnAddress = uint64(0x0000000100000000)
	coreFPBase    = uint64(0x0000100000000000)
	scratchBase   = uint64(0x0000300000000000)
	scratchSize   = uint64(32 << 20)
	heapBase      = uint64(0x0000400000000000)
	heapSize      = uint64(64 << 20)
	stackBase     = uint64(0x0000500000000000)
	stackSize     = uint64(8 << 20)
	stackEnd      = stackBase + stackSize
	pageSize      = uint64(0x1000)
	maxOutputSize = uint64(16 << 20)
)

var coreExportNames = pins.CoreFPExports()

type entryPoints struct {
	initialize         uint64
	exchange           uint64
	sign               uint64
	teardown           uint64
	dispose            uint64
	fairPlayInitialize uint64
	fairPlayKBSync     uint64
	fairPlayImport     uint64
}

type Machine struct {
	*machineruntime.Guest
	engine   *unicorn.Engine
	arm64    *machineruntime.ARM64Compatibility
	hooks    []*unicorn.Hook
	services *shims
	entry    entryPoints
}

type imageSpec struct {
	name      string
	data      []byte
	base      uint64
	prelinked map[uint64]string
	slots     map[uint64]string
	functions map[uint64]string
}

type runtimeOptions struct {
	extraImages []imageSpec
	shims       shimOptions
}

func Open(ctx context.Context, bundle assets.Bundle) (*Machine, error) {
	machine, exports, err := openRuntime(ctx, bundle, runtimeOptions{})
	if err != nil {
		return nil, err
	}
	machine.entry = entryPoints{
		initialize: exports[pins.AMSInitialize],
		exchange:   exports[pins.AMSExchange],
		sign:       exports[pins.AMSSign],
		teardown:   exports[pins.AMSTeardown],
		dispose:    exports[pins.AMSDispose],
	}
	return machine, nil
}

func openRuntime(ctx context.Context, bundle assets.Bundle, options runtimeOptions) (*Machine, map[string]uint64, error) {
	if err := machineruntime.ValidateContext(ctx); err != nil {
		return nil, nil, err
	}
	imageSpecs, options, err := runtimeSpecs(ctx, bundle, options)
	if err != nil {
		return nil, nil, err
	}
	images, instructionShims, err := openRuntimeImages(imageSpecs)
	if err != nil {
		return nil, nil, err
	}
	exports, coreExports, err := runtimeExports(images)
	if err != nil {
		return nil, nil, err
	}
	machine, err := startRuntime(ctx, bundle, options, imageSpecs, images, instructionShims, exports, coreExports)
	return machine, exports, err
}

func runtimeSpecs(ctx context.Context, bundle assets.Bundle, options runtimeOptions) ([]imageSpec, runtimeOptions, error) {
	functions, slots, err := storeprofile.SharedCacheBindings(ctx)
	if err != nil {
		return nil, options, fmt.Errorf("load shared-cache bindings: %w", err)
	}
	prelinked := maps.Clone(functions)
	maps.Copy(prelinked, slots)
	productVersion, _, err := storeprofile.StoreIdentity(ctx)
	if err != nil {
		return nil, options, fmt.Errorf("load Store identity: %w", err)
	}
	options.shims.productVersion = productVersion
	imageSpecs := make([]imageSpec, 0, 2+len(options.extraImages))
	imageSpecs = append(imageSpecs,
		imageSpec{name: "CoreFP", data: bundle.CoreFP, base: coreFPBase},
		imageSpec{
			name:      "AppleMediaServices",
			data:      bundle.AppleMediaServices,
			prelinked: prelinked,
			slots:     slots,
			functions: functions,
		},
	)
	imageSpecs = append(imageSpecs, options.extraImages...)
	return imageSpecs, options, nil
}

func startRuntime(ctx context.Context, bundle assets.Bundle, options runtimeOptions, specs []imageSpec, images map[string]*machimage.Image, instructionShims map[uint64]uint32, exports, coreExports map[string]uint64) (*Machine, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("open SAP runtime: %w", err)
	}
	engine, err := unicorn.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create Unicorn engine: %w", err)
	}
	machine := &Machine{engine: engine, arm64: machineruntime.NewARM64Compatibility(engine)}
	machine.Guest = machineruntime.NewGuest(engine, guestConfig(machine))
	ready := false
	defer func() {
		if !ready {
			_ = machine.Close()
		}
	}()
	if err := machineruntime.MapMemory(engine); err != nil {
		return nil, err
	}
	machine.services, err = newShimsWithOptions(engine, coreExports, bundle.CoreFPICXS, options.shims)
	if err != nil {
		return nil, err
	}
	resolver := func(name string) (uint64, error) {
		if address, ok := exports[name]; ok {
			return address, nil
		}
		return machine.services.resolve(name)
	}
	if err := machine.prepareImages(specs, images, resolver); err != nil {
		return nil, err
	}
	if err := machine.installInstructionShims(instructionShims); err != nil {
		return nil, err
	}
	if err := machine.loadImages(specs, images, resolver); err != nil {
		return nil, err
	}
	ready = true
	return machine, nil
}

func openRuntimeImages(specs []imageSpec) (map[string]*machimage.Image, map[uint64]uint32, error) {
	images := make(map[string]*machimage.Image, len(specs))
	shims := make(map[uint64]uint32)
	for _, spec := range specs {
		image, err := machimage.Open(spec.name, spec.data)
		if err != nil {
			return nil, nil, fmt.Errorf("open %s image: %w", spec.name, err)
		}
		images[spec.name] = image
		loadBase := spec.base
		if loadBase == 0 {
			loadBase = image.Base()
		}
		maps.Copy(shims, image.ARM64InstructionShims(loadBase))
	}
	return images, shims, nil
}

func runtimeExports(images map[string]*machimage.Image) (map[string]uint64, map[string]uint64, error) {
	exports, core := make(map[string]uint64), make(map[string]uint64, len(coreExportNames))
	groups := []struct {
		image *machimage.Image
		base  uint64
		names []string
		core  bool
	}{{images["CoreFP"], coreFPBase, coreExportNames, true}, {images["AppleMediaServices"], images["AppleMediaServices"].Base(), pins.AppleMediaServicesExports(true), false}}
	for _, group := range groups {
		for _, name := range group.names {
			address, err := group.image.Export(name, group.base)
			if err != nil {
				return nil, nil, fmt.Errorf("resolve export %s: %w", name, err)
			}
			exports[name] = address
			if group.core {
				core[name] = address
			}
		}
	}
	return exports, core, nil
}

func (m *Machine) prepareImages(specs []imageSpec, images map[string]*machimage.Image, resolve func(string) (uint64, error)) error {
	for _, spec := range specs {
		external, err := images[spec.name].PatchSlots(spec.slots, resolve)
		if err != nil {
			return fmt.Errorf("patch %s shared-cache slots: %w", spec.name, err)
		}
		if err := machineruntime.LoadPrelinkedSlots(m.engine, external, resolve); err != nil {
			return fmt.Errorf("load %s shared-cache slots: %w", spec.name, err)
		}
		if err := machineruntime.LoadPrelinkedFunctions(m.engine, spec.functions, resolve); err != nil {
			return fmt.Errorf("load %s shared-cache functions: %w", spec.name, err)
		}
	}
	return nil
}

func (m *Machine) installInstructionShims(shims map[uint64]uint32) error {
	if len(shims) == 0 {
		return nil
	}
	addresses := make([]uint64, 0, len(shims))
	for address := range shims {
		addresses = append(addresses, address)
	}
	hooks, err := m.engine.AddCodeHooks(addresses, func(address uint64, _ uint32) {
		if instruction, ok := shims[address]; ok {
			if shimErr := m.arm64.EmulatePatchedInstruction(instruction); shimErr != nil {
				m.services.fail(shimErr)
			}
		}
	})
	if err != nil {
		return fmt.Errorf("install SAP ARM64 compatibility hook: %w", err)
	}
	m.hooks = append(m.hooks, hooks...)
	return nil
}

func (m *Machine) loadImages(specs []imageSpec, images map[string]*machimage.Image, resolve func(string) (uint64, error)) error {
	for _, spec := range specs {
		image := images[spec.name]
		var err error
		if spec.prelinked != nil {
			image.NormalizeSharedCacheDataPointers()
			err = image.PreparePrelinked(spec.prelinked, resolve)
		} else {
			err = image.Relocate(spec.base, resolve)
		}
		if err != nil {
			return fmt.Errorf("relocate SAP guest image: %w", err)
		}
		if spec.prelinked != nil {
			err = image.LoadSparse(m.engine)
		} else {
			err = image.Load(m.engine)
		}
		if err != nil {
			return fmt.Errorf("load SAP guest image: %w", err)
		}
	}
	return nil
}

func guestConfig(machine *Machine) machineruntime.Config {
	return machineruntime.Config{
		ReturnAddress: returnAddress, ScratchBase: scratchBase, ScratchSize: scratchSize,
		StackEnd: stackEnd, MaximumOutput: maxOutputSize, Timeout: sapGuestTimeout,
		ResetFault: func() { machine.services.resetFault() },
		Fault:      func() error { return machine.services.fault },
		CloseServices: func() error {
			if machine.services != nil {
				return machine.services.close()
			}
			return nil
		},
		EmulateInvalidInstruction: machine.arm64.EmulateInvalidInstruction,
		Dispose:                   machine.dispose,
	}
}

func align(value, alignment uint64) uint64 {
	return machineruntime.Align(value, alignment)
}

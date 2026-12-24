package fairplayiokit

import (
	"context"
	"errors"
	"fmt"

	"github.com/majd/hermes/internal/emu/fairplayd"
	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/unicorn"
)

type MacOSAccountImporter func(context.Context, *fairplayd.Daemon) error

// ProvisionMacOSAccountStateData runs the current macOS fairplayd inside the
// existing Unicorn FairPlayIOKit host, imports an Apple authorization keybag,
// and returns the generated SC Info SIDB from the daemon's private overlay.
func ProvisionMacOSAccountStateData(
	ctx context.Context,
	macOSDaemonImage []byte,
	kextPath string,
	options MobileHostOptions,
	importer MacOSAccountImporter,
) (sidb []byte, resultErr error) {
	if ctx == nil || importer == nil {
		return nil, errors.New("macOS FairPlay account-state inputs are incomplete")
	}
	if len(macOSDaemonImage) == 0 || len(macOSDaemonImage) > int(maximumKextSize) {
		return nil, errors.New("macOS fairplayd image has an invalid size")
	}
	kext, err := readFile(kextPath, maximumKextSize)
	if err != nil {
		return nil, fmt.Errorf("read mobile FairPlayIOKit image: %w", err)
	}
	fixups, err := readFairPlayIOKitFixups(kextPath)
	if err != nil {
		return nil, err
	}
	metadata, err := readPrelinkedMetadata(kextPath, options.KernelSymbolsPath, options.KernelPath)
	if err != nil {
		return nil, err
	}
	daemon, err := fairplayd.New(ctx, macOSDaemonImage, fairplayd.Options{
		DeviceProductID: options.DeviceProductID,
		MachineID:       options.MachineID,
	})
	if err != nil {
		return nil, err
	}
	return provisionMacOSRuntime(ctx, daemon, kext, fixups, metadata, options, importer)
}

func provisionMacOSRuntime(ctx context.Context, daemon *fairplayd.Daemon, kext, fixups []byte, metadata *prelinkedMetadata, options MobileHostOptions, importer MacOSAccountImporter) (sidb []byte, resultErr error) {
	hardware := newZeroHardwareAES()
	host := &emulatedHost{
		context: ctx, daemon: daemon, hardware: hardware,
		build: options.Build, model: options.Model, machine: options.Machine,
	}
	host.entropy = mobileRuntimeEntropy(options)
	defer func() {
		resultErr = errors.Join(resultErr, host.close())
	}()
	engine, err := unicorn.New(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, engine.Close()) }()
	runtime, err := newRuntime(engine, host)
	if err != nil {
		return nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, runtime.close()) }()
	image, err := loadImage(engine, runtime, kext, fixups, metadata)
	if err != nil {
		return nil, err
	}
	if err := startMacOSKext(ctx, runtime, image); err != nil {
		return nil, err
	}
	return runMacOSDaemon(ctx, daemon, runtime, image, importer)
}

func startMacOSKext(ctx context.Context, runtime *emulatedRuntime, image *loadedImage) error {
	start, err := image.symbol(pins.KextStartSymbol)
	if err != nil {
		return err
	}
	initialize, err := image.symbol(pins.KextSetupSymbol)
	if err != nil {
		return err
	}
	if _, err := runtime.call(ctx, start); err != nil {
		return fmt.Errorf("start FairPlayIOKit for macOS state: %w", err)
	}
	status, err := runtime.call(ctx, initialize)
	if err != nil {
		return fmt.Errorf("initialize FairPlayIOKit for macOS state: %w", err)
	}
	if int32(status) != 0 {
		return fmt.Errorf("initialize FairPlayIOKit for macOS state: status %d", int32(status))
	}
	return nil
}

func runMacOSDaemon(ctx context.Context, daemon *fairplayd.Daemon, runtime *emulatedRuntime, image *loadedImage, importer MacOSAccountImporter) ([]byte, error) {
	bridge, err := newUserClientBridge(ctx, runtime, image)
	if err != nil {
		return nil, err
	}
	if err := daemon.AttachIOKitBridge(bridge); err != nil {
		return nil, err
	}
	if err := daemon.Start(ctx); err != nil {
		return nil, fmt.Errorf("start emulated macOS fairplayd: %w", err)
	}
	if err := importer(ctx, daemon); err != nil {
		return nil, err
	}
	return readMacOSRuntimeSIDB(daemon)
}

func readMacOSRuntimeSIDB(daemon *fairplayd.Daemon) ([]byte, error) {
	sidb, err := daemon.ReadOverlayFile("/var/db/fpsd/SC Info/SC Info.sidb")
	if err == nil {
		return sidb, nil
	}
	return nil, errors.New("emulated macOS fairplayd produced no SC Info SIDB")
}

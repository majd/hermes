package runtimefairplay

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/majd/hermes/internal/emu/fairplayd"
	"github.com/majd/hermes/internal/emu/fairplayiokit"
	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/profileassets"
	"github.com/majd/hermes/internal/sap/machine"
	"github.com/majd/hermes/internal/storeaccount"
	sapassets "github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
)

type Options struct {
	Session   *storeaccount.Session
	MachineID []byte
	Progress  io.Writer
}

// Provision derives a fresh macOS FairPlay SIDB through Apple's authenticated
// machine endpoint. The caller owns the returned bytes and must clear them.
// The host fairplayd and protected fpsd database are never contacted.
func Provision(ctx context.Context, options Options) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("runtime FairPlay context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(options.MachineID) != 6 {
		return nil, errors.New("runtime FairPlay machine identity must contain six bytes")
	}
	dsid := options.Session.DSID()
	if dsid == 0 {
		return nil, errors.New("runtime FairPlay requires an authenticated Apple Account session")
	}
	progress := options.Progress
	if progress == nil {
		progress = io.Discard
	}
	assets, err := profileassets.Load()
	if err != nil {
		assets, err = profileassets.Fetch(ctx)
		if err != nil {
			return nil, fmt.Errorf("load runtime FairPlay profile: %w", err)
		}
	}
	sapBundle, err := sapassets.Load(ctx)
	if err != nil {
		return nil, err
	}
	defer clear(sapBundle.AppleMediaServices)
	defer clear(sapBundle.CoreFP)
	defer clear(sapBundle.CoreFPICXS)
	defer clear(sapBundle.FairPlayD)
	sidb, err := provisionSIDB(ctx, options, dsid, assets, sapBundle, progress)
	if err != nil {
		return nil, err
	}
	return sidb, nil
}

func provisionSIDB(ctx context.Context, options Options, dsid uint64, assets profileassets.Paths, bundle sapassets.Bundle, progress io.Writer) ([]byte, error) {
	return fairplayiokit.ProvisionMacOSAccountStateData(
		ctx, bundle.FairPlayD, assets.FairPlayIOKit,
		fairplayiokit.MobileHostOptions{
			KernelPath:      assets.Kernelcache,
			DeviceProductID: assets.DeviceProductID,
			MachineID:       options.MachineID,
			Build:           assets.Build,
			Model:           assets.Model,
			Machine:         assets.Machine,
		},
		func(importContext context.Context, daemon *fairplayd.Daemon) error {
			return importAccountState(importContext, daemon, options, dsid, assets, bundle, progress)
		},
	)
}

func importAccountState(ctx context.Context, daemon *fairplayd.Daemon, options Options, dsid uint64, mobile profileassets.Paths, bundle sapassets.Bundle, progress io.Writer) error {
	client, err := machine.OpenFairPlayRuntime(ctx, bundle, accountTransport(ctx, daemon))
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	clientContext, err := client.FairPlayProofInitialize(options.MachineID)
	if err != nil {
		return err
	}
	kbsync, err := client.FairPlayProofKBSync(clientContext, dsid)
	if err != nil {
		return err
	}
	defer clear(kbsync)
	_, _ = fmt.Fprintln(progress, "authorizing machine")
	var token [4]byte
	keybag, err := storeaccount.Authorize(ctx, options.Session, options.MachineID, token[:], kbsync, mobile.Version, mobile.Build, mobile.Machine)
	if err != nil {
		return err
	}
	defer clear(keybag)
	return client.FairPlayImportKeybag(clientContext, keybag)
}

func accountTransport(ctx context.Context, daemon *fairplayd.Daemon) machine.MachTransport {
	return func(request, outOfLine []byte) (machine.MachResponse, error) {
		if len(request) >= 24 && binary.LittleEndian.Uint32(request[20:24]) == pins.CoreFPVersionMessage {
			return machine.MachResponse{Message: coreFPVersionReply()}, nil
		}
		response, err := daemon.RequestAccountMessage(ctx, request, outOfLine)
		if err != nil {
			return machine.MachResponse{}, err
		}
		return machine.MachResponse{
			Message: response.Message,
			OOL1:    response.OOL1,
			OOL2:    response.OOL2,
		}, nil
	}
}

func coreFPVersionReply() []byte {
	words := pins.CoreFPVersionReplyWords()
	result := make([]byte, len(words)*4)
	for index, value := range words {
		binary.LittleEndian.PutUint32(result[index*4:], value)
	}
	return result
}

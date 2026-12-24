package machine

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"

	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

func (a *ModernADI) handleFairPlayMachRPC(request []byte, receiveSize int) ([]byte, error) {
	if a.fairplay.services.machPortCallback == 0 {
		return nil, errors.New("modern FairPlay daemon installed no message callback")
	}
	a.fairplay.BeginCall()
	defer a.fairplay.ClearScratch()
	message, err := a.fairplay.Scratch(request, uint64(max(len(request), receiveSize)))
	if err != nil {
		return nil, err
	}
	a.fairplay.services.machMessageReply = nil
	_, err = a.fairplay.Invoke(
		a.fairplay.services.machPortCallback,
		fakeHandle,
		message,
		uint64(len(request)),
		a.fairplay.services.machPortInfo,
	)
	if err != nil {
		return nil, fmt.Errorf("run modern FairPlay Mach callback: %w", err)
	}
	if len(a.fairplay.services.machMessageReply) == 0 {
		return nil, errors.New("modern FairPlay daemon returned no Mach reply")
	}
	return append([]byte(nil), a.fairplay.services.machMessageReply...), nil
}

func (a *ModernADI) initializeDaemon() error {
	_, entryErr := a.daemon.Invoke(modernADIDBase+a.entries.ADIDMain, 0, 0, 0, 0)
	if a.daemon.services.xpcEventHandler == 0 {
		return fmt.Errorf("initialize modern ADI daemon: %w", entryErr)
	}
	listener := a.daemon.services.xpcEventHandler
	connection := a.daemon.services.newXPCObject(nil)
	if err := a.invokeDaemonBlock(listener, connection); err != nil {
		return fmt.Errorf("accept modern ADI daemon connection: %w", err)
	}
	if a.daemon.services.xpcEventHandler == listener {
		return errors.New("modern ADI daemon did not install a request handler")
	}
	a.daemonHandler = a.daemon.services.xpcEventHandler
	return nil
}

func (a *ModernADI) invokeDaemonBlock(block, argument uint64) error {
	handler, err := a.daemon.ReadUint64(block + 16)
	if err != nil {
		return err
	}
	_, err = a.daemon.Invoke(handler, block, argument)
	return err
}

func (a *ModernADI) invoke(function uint64, arguments ...uint64) (uint64, error) {
	a.runtime.services.xpcData = nil
	a.runtime.services.xpcSyncReply = nil
	_, firstErr := a.runtime.Invoke(function, arguments...)
	request := append([]byte(nil), a.runtime.services.xpcData...)
	if len(request) == 0 {
		return 0, fmt.Errorf("modern ADI client created no daemon request: %w", firstErr)
	}
	a.daemon.services.xpcReply = nil
	a.daemon.services.xpcReplied = false
	requestObject := a.daemon.services.newXPCObject(request)
	if err := a.invokeDaemonBlock(a.daemonHandler, requestObject); err != nil {
		return 0, fmt.Errorf("run modern ADI daemon request: %w", err)
	}
	if !a.daemon.services.xpcReplied || len(a.daemon.services.xpcReply) == 0 {
		return 0, errors.New("modern ADI daemon returned no reply")
	}
	a.runtime.services.xpcSyncReply = append([]byte(nil), a.daemon.services.xpcReply...)
	return a.runtime.Invoke(function, arguments...)
}

// ExchangeXPC sends the opaque data payload used by AppleMediaServices to the
// emulated com.apple.adid service and returns its opaque reply payload.
func (a *ModernADI) ExchangeXPC(request []byte) ([]byte, error) {
	if a == nil || a.daemon == nil || a.daemonHandler == 0 {
		return nil, errors.New("modern ADI daemon is unavailable")
	}
	if len(request) == 0 || len(request) > 1<<20 {
		return nil, errors.New("modern ADI XPC request is invalid")
	}
	a.daemon.services.xpcReply = nil
	a.daemon.services.xpcReplied = false
	requestObject := a.daemon.services.newXPCObject(request)
	if err := a.invokeDaemonBlock(a.daemonHandler, requestObject); err != nil {
		return nil, fmt.Errorf("run modern ADI XPC request: %w", err)
	}
	if !a.daemon.services.xpcReplied || len(a.daemon.services.xpcReply) == 0 {
		return nil, errors.New("modern ADI XPC service returned no reply")
	}
	return append([]byte(nil), a.daemon.services.xpcReply...), nil
}

func (a *ModernADI) StartProvisioning(dsid uint64, spim []byte) ([]byte, uint32, error) {
	if a == nil || a.runtime == nil {
		return nil, 0, errors.New("modern ADI runtime is unavailable")
	}
	a.runtime.BeginCall()
	defer a.runtime.ClearScratch()
	input, err := a.runtime.Scratch(spim, uint64(len(spim)))
	if err != nil {
		return nil, 0, err
	}
	pointerField, err := a.runtime.Scratch(nil, 8)
	if err != nil {
		return nil, 0, err
	}
	lengthField, err := a.runtime.Scratch(nil, 4)
	if err != nil {
		return nil, 0, err
	}
	sessionField, err := a.runtime.Scratch(nil, 4)
	if err != nil {
		return nil, 0, err
	}
	status, err := a.invoke(storeAgentBase+a.entries.Commerce[profileformat.EntryADIStart], dsid, input, uint64(len(spim)), pointerField, lengthField, sessionField)
	if err != nil {
		return nil, 0, err
	}
	if int32(status) != 0 {
		return nil, 0, fmt.Errorf("start modern ADI provisioning: status %d", int32(status))
	}
	output, err := a.readOutput(pointerField, lengthField)
	if err != nil {
		return nil, 0, err
	}
	session, err := a.runtime.engine.MemRead(sessionField, 4)
	if err != nil {
		return nil, 0, fmt.Errorf("read modern ADI provisioning session: %w", err)
	}
	return output, binary.LittleEndian.Uint32(session), nil
}

func (a *ModernADI) EndProvisioning(session uint32, settingInfo, transportKey []byte) error {
	if a == nil || a.runtime == nil {
		return errors.New("modern ADI runtime is unavailable")
	}
	a.runtime.BeginCall()
	defer a.runtime.ClearScratch()
	settingAddress, err := a.runtime.Scratch(settingInfo, uint64(len(settingInfo)))
	if err != nil {
		return err
	}
	keyAddress, err := a.runtime.Scratch(transportKey, uint64(len(transportKey)))
	if err != nil {
		return err
	}
	status, err := a.invoke(storeAgentBase+a.entries.Commerce[profileformat.EntryADIEnd], uint64(session), settingAddress, uint64(len(settingInfo)), keyAddress, uint64(len(transportKey)))
	if err != nil {
		return err
	}
	if int32(status) != 0 {
		return fmt.Errorf("finish modern ADI provisioning: status %d", int32(status))
	}
	return nil
}

func (a *ModernADI) RequestOTP(dsid uint64) ([]byte, []byte, error) {
	if a == nil || a.runtime == nil {
		return nil, nil, errors.New("modern ADI runtime is unavailable")
	}
	a.runtime.BeginCall()
	defer a.runtime.ClearScratch()
	midPointer, err := a.runtime.Scratch(nil, 8)
	if err != nil {
		return nil, nil, err
	}
	midLength, err := a.runtime.Scratch(nil, 4)
	if err != nil {
		return nil, nil, err
	}
	otpPointer, err := a.runtime.Scratch(nil, 8)
	if err != nil {
		return nil, nil, err
	}
	otpLength, err := a.runtime.Scratch(nil, 4)
	if err != nil {
		return nil, nil, err
	}
	status, err := a.invoke(storeAgentBase+a.entries.Commerce[profileformat.EntryADIOTP], dsid, midPointer, midLength, otpPointer, otpLength)
	if err != nil {
		return nil, nil, err
	}
	if int32(status) != 0 {
		return nil, nil, fmt.Errorf("request modern ADI OTP: status %d", int32(status))
	}
	mid, err := a.readOutput(midPointer, midLength)
	if err != nil {
		return nil, nil, err
	}
	otp, err := a.readOutput(otpPointer, otpLength)
	if err != nil {
		return nil, nil, err
	}
	return mid, otp, nil
}

func (a *ModernADI) readOutput(pointerField, lengthField uint64) ([]byte, error) {
	pointer, err := a.runtime.ReadUint64(pointerField)
	if err != nil {
		return nil, err
	}
	length, err := a.runtime.ReadUint32(lengthField)
	if err != nil {
		return nil, err
	}
	if pointer == 0 || length == 0 || length > 1<<20 {
		return nil, errors.New("modern ADI returned invalid output")
	}
	output, err := a.runtime.engine.MemRead(pointer, uint64(length))
	if err != nil {
		return nil, fmt.Errorf("read modern ADI output: %w", err)
	}
	return output, nil
}

func (a *ModernADI) State() ([]byte, error) {
	if a == nil || a.runtime == nil {
		return nil, errors.New("modern ADI runtime is unavailable")
	}
	if state := a.daemon.services.adiFiles[modernADIStatePath]; len(state) != 0 {
		return append([]byte(nil), state...), nil
	}
	for path, state := range a.daemon.services.adiFiles {
		if filepath.Base(path) == "adi.pb" && len(state) != 0 {
			return append([]byte(nil), state...), nil
		}
	}
	return nil, errors.New("modern ADI state was not created")
}

func (a *ModernADI) Close() error {
	if a == nil || a.runtime == nil {
		return nil
	}
	var err error
	if a.storeGlobal != 0 {
		if status, closeErr := a.runtime.Invoke(storeAgentBase+a.entries.Commerce[profileformat.EntryStoreGlobalClose], uint64(a.storeGlobal)); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close FairPlay keybag context: %w", closeErr))
		} else if int32(status) != 0 {
			err = errors.Join(err, fmt.Errorf("close FairPlay keybag context: status %d", int32(status)))
		}
	}
	err = errors.Join(err, a.runtime.Close())
	err = errors.Join(err, a.daemon.Close())
	err = errors.Join(err, a.fairplay.Close())
	if a.kernel != nil {
		err = errors.Join(err, a.kernel.Close())
	}
	a.runtime = nil
	a.daemon = nil
	a.fairplay = nil
	a.kernel = nil
	return err
}

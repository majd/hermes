package machine

import (
	"context"
	"errors"
	"fmt"

	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
)

// GenerateKBSync creates the account and hardware bound FairPlay data required
// by the bag's ent/download endpoint, without opening a decryption session.
func GenerateKBSync(ctx context.Context, bundle assets.Bundle, hardwareID []byte, dsid uint64) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("StoreAgent context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("generate kbsync: %w", err)
	}
	if dsid == 0 {
		return nil, errors.New("kbsync requires a nonzero account DSID")
	}
	agent, globalContext, err := openStoreAgentGlobal(ctx, bundle, hardwareID)
	if err != nil {
		return nil, err
	}
	defer agent.Close()
	return agent.guest.generateKBSync(agent.kbsyncEntry, globalContext, dsid)
}

func (m *Machine) generateKBSync(entry uint64, globalContext uint32, dsid uint64) ([]byte, error) {
	m.BeginCall()
	defer m.ClearScratch()
	pointerField, err := m.Scratch(nil, 8)
	if err != nil {
		return nil, err
	}
	lengthField, err := m.Scratch(nil, 8)
	if err != nil {
		return nil, err
	}
	status, err := m.Invoke(entry, uint64(globalContext), dsid, 0, 1, pointerField, lengthField)
	if err != nil {
		return nil, fmt.Errorf("generate StoreAgent kbsync: %w", err)
	}
	output, outputErr := m.ConsumeOutput(pointerField, lengthField)
	if int32(status) != 0 {
		return nil, errors.Join(fmt.Errorf("StoreAgent kbsync returned %d", int32(status)), outputErr)
	}
	if outputErr != nil {
		return nil, outputErr
	}
	if len(output) == 0 {
		return nil, errors.New("StoreAgent kbsync returned an empty buffer")
	}
	return output, nil
}

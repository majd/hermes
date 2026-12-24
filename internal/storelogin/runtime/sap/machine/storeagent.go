package machine

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/machineruntime"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
	storeprofile "github.com/majd/hermes/internal/storelogin/runtime/store/profile"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

const (
	storeAgentBase       = uint64(0x00001000c0000000)
	storeAgentSCInfoPath = "/Users/Shared/SC Info"
)

var storeAgentZeroReturnAliases = []string{
	"_pthread_rwlock_rdlock",
	"_pthread_rwlock_rdlock$UNIX2003",
	"_pthread_mutex_init",
	"_pthread_mutex_destroy",
	"_pthread_rwlock_destroy",
}

type StoreAgent struct {
	mu          sync.Mutex
	guest       *Machine
	global      uint32
	initEntry   uint64
	kbsyncEntry uint64
	closeEntry  uint64
	closed      bool
}

func openStoreAgentGlobal(ctx context.Context, bundle assets.Bundle, hardwareID []byte) (*StoreAgent, uint32, error) {
	if ctx == nil {
		return nil, 0, errors.New("StoreAgent context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, fmt.Errorf("open StoreAgent runtime: %w", err)
	}
	entries, err := storeprofile.RuntimeEntries(ctx)
	if err != nil {
		return nil, 0, err
	}
	hardware, err := machineruntime.HardwareBlock(hardwareID)
	if err != nil {
		return nil, 0, err
	}
	guest, exports, err := openRuntime(ctx, bundle, runtimeOptions{
		extraImages: []imageSpec{{name: "commerce", data: bundle.Commerce, base: storeAgentBase}},
		shims: shimOptions{
			zeroReturnAliases: storeAgentZeroReturnAliases,
		},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("start StoreAgent runtime: %w", err)
	}
	guest.entry.dispose = exports[pins.AMSDispose]
	agent := &StoreAgent{
		guest:       guest,
		initEntry:   storeAgentBase + entries.Commerce[profileformat.EntryStoreGlobalInit],
		kbsyncEntry: storeAgentBase + entries.Commerce[profileformat.EntryStoreKBSync],
		closeEntry:  storeAgentBase + entries.Commerce[profileformat.EntryStoreGlobalClose],
	}
	globalContext, err := agent.initializeGlobal(hardware)
	if err != nil {
		_ = agent.Close()
		return nil, 0, err
	}
	agent.global = globalContext
	return agent, globalContext, nil
}

func (s *StoreAgent) initializeGlobal(hardware []byte) (uint32, error) {
	s.guest.BeginCall()
	defer s.guest.ClearScratch()
	hardwareAddress, err := s.guest.Scratch(hardware, uint64(len(hardware)))
	if err != nil {
		return 0, err
	}
	path := append([]byte(storeAgentSCInfoPath), 0)
	pathAddress, err := s.guest.Scratch(path, uint64(len(path)))
	if err != nil {
		return 0, err
	}
	contextField, err := s.guest.Scratch(nil, 4)
	if err != nil {
		return 0, err
	}
	status, err := s.guest.Invoke(s.initEntry, 0, hardwareAddress, pathAddress, contextField)
	if err != nil {
		return 0, fmt.Errorf("initialize StoreAgent global context: %w", err)
	}
	if int32(status) != 0 {
		return 0, fmt.Errorf("StoreAgent global initialization returned %d", int32(status))
	}
	value, err := s.guest.ReadUint32(contextField)
	if err != nil {
		return 0, err
	}
	if value == 0 {
		return 0, errors.New("StoreAgent global initialization returned a null context")
	}
	return value, nil
}

func (s *StoreAgent) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	var errs []error
	if s.guest != nil && s.global != 0 {
		global := s.global
		s.global = 0
		status, err := s.guest.Invoke(s.closeEntry, uint64(global))
		if err != nil {
			errs = append(errs, fmt.Errorf("close StoreAgent global context: %w", err))
		} else if int32(status) != 0 {
			errs = append(errs, fmt.Errorf("StoreAgent global context close returned %d", int32(status)))
		}
	}
	if s.guest != nil {
		errs = append(errs, s.guest.Close())
		s.guest = nil
	}
	return errors.Join(errs...)
}

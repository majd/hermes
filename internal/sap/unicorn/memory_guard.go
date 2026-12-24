package unicorn

import (
	"errors"
	"sync"

	"github.com/ebitengine/purego"
)

const hookMemoryAccess = 1<<10 | 1<<11

type memoryGuard struct {
	check func(address, size uint64) error
	mu    sync.Mutex
	err   error
}

var memoryAccessTrampoline = purego.NewCallback(func(
	_ purego.CDecl, _ uintptr, _ int32, address uint64, size int32, _ int64, userData uintptr,
) uintptr {
	if callback, ok := memoryAccessHookCallbacks.Load(userData); ok {
		callback.(CodeHook)(address, uint32(size))
	}
	return 0
})

// GuardMemory validates guest and host memory accesses.
func (e *Engine) GuardMemory(check func(address, size uint64) error) error {
	if check == nil {
		return errors.New("unicorn memory validator is nil")
	}
	if e.memoryGuard != nil {
		return errors.New("unicorn memory validator is already installed")
	}
	guard := &memoryGuard{check: check}
	callback := CodeHook(func(address uint64, size uint32) {
		if err := check(address, uint64(size)); err != nil {
			guard.record(err)
			_ = e.Stop()
		}
	})
	dataHook, err := e.addHook(1, 0, callback, hookMemoryAccess, memoryAccessTrampoline, &memoryAccessHookCallbacks, memoryAccessHookKind)
	if err != nil {
		return err
	}
	if _, err = e.AddCodeHook(1, 0, callback); err != nil {
		_ = dataHook.Close()
		return err
	}
	e.memoryGuard = guard
	return nil
}

func (g *memoryGuard) record(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.err == nil {
		g.err = err
	}
}

func (e *Engine) checkMemory(address, size uint64) error {
	if e.memoryGuard != nil && size != 0 {
		return e.memoryGuard.check(address, size)
	}
	return nil
}

func (e *Engine) executionError(native error) error {
	if e.memoryGuard == nil {
		return native
	}
	e.memoryGuard.mu.Lock()
	defer e.memoryGuard.mu.Unlock()
	return errors.Join(e.memoryGuard.err, native)
}

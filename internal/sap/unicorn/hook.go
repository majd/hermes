package unicorn

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

const (
	hookCode           = 1 << 2
	hookUnmappedMemory = 1<<4 | 1<<5 | 1<<6
	hookMemRead        = 1 << 10
	hookMemWrite       = 1 << 11
)

type CodeHook func(address uint64, size uint32)
type MemoryFaultHook func(address uint64, size uint32) bool
type MemoryReadHook func(address uint64, size int32)
type MemoryWriteHook func(address uint64, size int32, value int64)

type hookKind uint8

const (
	codeHookKind hookKind = iota
	memoryFaultHookKind
	memoryAccessHookKind
	memoryReadHookKind
	memoryWriteHookKind
)

type hookState struct {
	mu  sync.Mutex
	ids map[uintptr]hookKind
}

type Hook struct {
	mu     sync.Mutex
	engine *Engine
	handle uintptr
	id     uintptr
	kind   hookKind
}

var (
	hookID             atomic.Uint64
	codeHookCallbacks  sync.Map
	codeHookTrampoline = purego.NewCallback(func(
		_ purego.CDecl,
		_ uintptr,
		address uint64,
		size uint32,
		userData uintptr,
	) uintptr {
		callback, ok := codeHookCallbacks.Load(userData)
		if ok {
			callback.(CodeHook)(address, size)
		}

		return 0
	})
	memoryFaultHookCallbacks  sync.Map
	memoryFaultHookTrampoline = purego.NewCallback(func(
		_ purego.CDecl, _ uintptr, _ int32, address uint64, size int32, _ int64, userData uintptr,
	) uintptr {
		callback, ok := memoryFaultHookCallbacks.Load(userData)
		if ok && callback.(MemoryFaultHook)(address, uint32(size)) {
			return 1
		}
		return 0
	})
	memoryAccessHookCallbacks sync.Map
	memoryWriteHookCallbacks  sync.Map
	memoryWriteHookTrampoline = purego.NewCallback(func(
		_ purego.CDecl,
		_ uintptr,
		_ int32,
		address uint64,
		size int32,
		value int64,
		userData uintptr,
	) uintptr {
		callback, ok := memoryWriteHookCallbacks.Load(userData)
		if ok {
			callback.(MemoryWriteHook)(address, size, value)
		}

		return 0
	})
	memoryReadHookCallbacks  sync.Map
	memoryReadHookTrampoline = purego.NewCallback(func(
		_ purego.CDecl,
		_ uintptr,
		_ int32,
		address uint64,
		size int32,
		_ int64,
		userData uintptr,
	) uintptr {
		callback, ok := memoryReadHookCallbacks.Load(userData)
		if ok {
			callback.(MemoryReadHook)(address, size)
		}

		return 0
	})
)

// AddCodeHook registers callback for instructions whose start address is in
// the inclusive range [begin, end]. The callback is retained until the Hook or
// Engine is closed; it runs through a C ABI trampoline and must not panic.
func (e *Engine) AddCodeHook(begin, end uint64, callback CodeHook) (*Hook, error) {
	if callback == nil {
		return nil, errors.New("unicorn code hook callback is nil")
	}
	return e.addHook(begin, end, callback, hookCode, codeHookTrampoline, &codeHookCallbacks, codeHookKind)
}

// AddCodeHooks installs callbacks only at the listed instruction addresses.
// This avoids invoking Go for the instructions between sparse compatibility shims.
func (e *Engine) AddCodeHooks(addresses []uint64, callback CodeHook) ([]*Hook, error) {
	hooks := make([]*Hook, 0, len(addresses))
	for _, address := range addresses {
		hook, err := e.AddCodeHook(address, address, callback)
		if err != nil {
			for _, installed := range hooks {
				_ = installed.Close()
			}
			return nil, fmt.Errorf("add Unicorn code hook at %#x: %w", address, err)
		}
		hooks = append(hooks, hook)
	}
	return hooks, nil
}

// AddMemoryFaultHook supports demand loading missing guest memory.
func (e *Engine) AddMemoryFaultHook(callback MemoryFaultHook) (*Hook, error) {
	if callback == nil {
		return nil, errors.New("unicorn memory hook callback is nil")
	}
	return e.addHook(1, 0, callback, hookUnmappedMemory, memoryFaultHookTrampoline, &memoryFaultHookCallbacks, memoryFaultHookKind)
}

// AddMemoryWriteHook registers callback for guest writes whose destination is
// in the inclusive range [begin, end].
func (e *Engine) AddMemoryWriteHook(begin, end uint64, callback MemoryWriteHook) (*Hook, error) {
	if callback == nil {
		return nil, errors.New("unicorn memory write hook callback is nil")
	}
	return e.addHook(begin, end, callback, hookMemWrite, memoryWriteHookTrampoline, &memoryWriteHookCallbacks, memoryWriteHookKind)
}

// AddMemoryReadHook registers callback for guest reads whose source overlaps
// the inclusive range [begin, end].
func (e *Engine) AddMemoryReadHook(begin, end uint64, callback MemoryReadHook) (*Hook, error) {
	if callback == nil {
		return nil, errors.New("unicorn memory read hook callback is nil")
	}
	return e.addHook(begin, end, callback, hookMemRead, memoryReadHookTrampoline, &memoryReadHookCallbacks, memoryReadHookKind)
}

func (e *Engine) addHook(begin, end uint64, callback any, hookType int32, trampoline uintptr, callbacks *sync.Map, kind hookKind) (*Hook, error) {
	handle, done, err := e.beginOperation()
	if err != nil {
		return nil, err
	}
	defer done()
	id := uintptr(hookID.Add(1))
	if id == 0 {
		id = uintptr(hookID.Add(1))
	}
	callbacks.Store(id, callback)
	var hookHandle uintptr
	if err := e.err(e.api.hookAdd(handle, &hookHandle, hookType, trampoline, id, begin, end)); err != nil {
		callbacks.Delete(id)
		return nil, err
	}
	e.hooks.mu.Lock()
	if e.hooks.ids == nil {
		e.hooks.ids = make(map[uintptr]hookKind)
	}
	e.hooks.ids[id] = kind
	e.hooks.mu.Unlock()
	return &Hook{engine: e, handle: hookHandle, id: id, kind: kind}, nil
}

func (h *Hook) Close() error {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.engine == nil {
		return nil
	}
	engine := h.engine
	handle, done, err := engine.beginOperation()
	if err == nil {
		err = engine.err(engine.api.hookDel(handle, h.handle))
		done()
		if err != nil {
			return err
		}
	} else if !errors.Is(err, errEngineClosed) {
		return err
	}
	switch h.kind {
	case memoryFaultHookKind:
		memoryFaultHookCallbacks.Delete(h.id)
	case memoryAccessHookKind:
		memoryAccessHookCallbacks.Delete(h.id)
	case memoryWriteHookKind:
		memoryWriteHookCallbacks.Delete(h.id)
	case memoryReadHookKind:
		memoryReadHookCallbacks.Delete(h.id)
	default:
		codeHookCallbacks.Delete(h.id)
	}
	engine.hooks.mu.Lock()
	delete(engine.hooks.ids, h.id)
	engine.hooks.mu.Unlock()
	h.engine = nil
	h.handle = 0
	h.id = 0
	return nil
}

func (e *Engine) clearCodeHooks() {
	e.hooks.mu.Lock()
	defer e.hooks.mu.Unlock()
	for id, kind := range e.hooks.ids {
		switch kind {
		case memoryFaultHookKind:
			memoryFaultHookCallbacks.Delete(id)
		case memoryAccessHookKind:
			memoryAccessHookCallbacks.Delete(id)
		case memoryWriteHookKind:
			memoryWriteHookCallbacks.Delete(id)
		case memoryReadHookKind:
			memoryReadHookCallbacks.Delete(id)
		default:
			codeHookCallbacks.Delete(id)
		}
	}
	clear(e.hooks.ids)
}

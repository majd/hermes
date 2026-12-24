package unicorn

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/majd/hermes/internal/unicornruntime"
)

const (
	queryTimeout     = 4
	controlCPUModel  = uint32(7 | 1<<26 | 1<<30)
	arm64CPUModelMax = uint32(3)
)

const (
	archARM64 = 2
	modeARM   = 0
	protAll   = 7

	RegARM64X0  = 199
	RegARM64X1  = 200
	RegARM64X2  = 201
	RegARM64X3  = 202
	RegARM64X4  = 203
	RegARM64X5  = 204
	RegARM64X6  = 205
	RegARM64X7  = 206
	RegARM64X8  = 207
	RegARM64X9  = 208
	RegARM64X10 = 209
	RegARM64X24 = 223
	RegARM64X26 = 225
	RegARM64X28 = 227
	RegARM64Q0  = 104
	RegARM64FP  = 1
	RegARM64LR  = 2
	RegARM64SP  = 4
	RegARM64PC  = 260

	RegX29 = RegARM64FP
	RegLR  = RegARM64LR
	RegSP  = RegARM64SP
	RegX0  = RegARM64X0
	RegX1  = RegARM64X1
	RegX2  = RegARM64X2
	RegX3  = RegARM64X3
	RegX4  = RegARM64X4
	RegX5  = RegARM64X5
	RegX6  = RegARM64X6
	RegX7  = RegARM64X7
	RegX14 = 213
	RegX15 = 214
	RegX16 = 215
	RegV0  = 228
	RegPC  = RegARM64PC
)

var (
	errTimeout      = errors.New("unicorn emulation timed out")
	errEngineClosed = unicornruntime.ErrEngineClosed
)

type api struct {
	version  func(*uint32, *uint32) uint32
	open     func(int32, int32, *uintptr) int32
	close    func(uintptr) int32
	query    func(uintptr, int32, *uint64) int32
	ctl      func(uintptr, uint32, uint32) int32
	strerror func(int32) string
	memMap   func(uintptr, uint64, uint64, uint32) int32
	memUnmap func(uintptr, uint64, uint64) int32
	memRead  func(uintptr, uint64, unsafe.Pointer, uint64) int32
	memWrite func(uintptr, uint64, unsafe.Pointer, uint64) int32
	regRead  func(uintptr, int32, unsafe.Pointer) int32
	regWrite func(uintptr, int32, unsafe.Pointer) int32
	emuStart func(uintptr, uint64, uint64, uint64, uint64) int32
	emuStop  func(uintptr) int32
	hookAdd  func(uintptr, *uintptr, int32, uintptr, uintptr, uint64, uint64) int32
	hookDel  func(uintptr, uintptr) int32
}

type Engine struct {
	lifecycle    unicornruntime.Lifecycle
	memoryGuard  *memoryGuard
	api          api
	library      library
	hooks        hookState
	checkpointMu sync.Mutex
	checkpoint   *MemoryCheckpoint
}

// New creates the ARM64 engine used by the portable SAP runtime.
func New(ctx context.Context) (*Engine, error) {
	return newEngineForArchitecture(ctx, archARM64, modeARM, "ARM64", openLibrary)
}

func newEngineForArchitecture(ctx context.Context, architecture, mode int32, name string, loadLibrary func(context.Context) (library, error)) (*Engine, error) {
	if ctx == nil {
		return nil, errors.New("unicorn context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("create Unicorn engine: %w", err)
	}
	library, err := loadLibrary(ctx)
	if err != nil {
		return nil, fmt.Errorf("load Unicorn: %w", err)
	}
	if err := ctx.Err(); err != nil {
		if library.Handle != 0 && library.Close != nil {
			_ = library.Close()
		}
		return nil, fmt.Errorf("create Unicorn engine: %w", err)
	}
	engine := &Engine{
		library: library,
	}
	engine.register(library.Handle)
	var major, minor uint32
	engine.api.version(&major, &minor)
	if major != 2 || minor != 1 {
		_ = library.Close()
		return nil, fmt.Errorf("unsupported Unicorn API version %d.%d", major, minor)
	}
	if err := engine.err(engine.api.open(architecture, mode, &engine.lifecycle.Handle)); err != nil {
		_ = library.Close()
		return nil, fmt.Errorf("create %s emulator: %w", name, err)
	}
	if architecture == archARM64 {
		if err := engine.err(engine.api.ctl(engine.lifecycle.Handle, controlCPUModel, arm64CPUModelMax)); err != nil {
			_ = engine.api.close(engine.lifecycle.Handle)
			_ = library.Close()
			return nil, fmt.Errorf("configure ARM64 CPU model: %w", err)
		}
	}
	if err := configureEngine(engine); err != nil {
		_ = engine.api.close(engine.lifecycle.Handle)
		_ = library.Close()
		return nil, err
	}
	runtime.SetFinalizer(engine, func(engine *Engine) {
		_ = engine.Close()
	})
	return engine, nil
}

func (e *Engine) register(handle uintptr) {
	purego.RegisterLibFunc(&e.api.version, handle, "uc_version")
	purego.RegisterLibFunc(&e.api.open, handle, "uc_open")
	purego.RegisterLibFunc(&e.api.close, handle, "uc_close")
	purego.RegisterLibFunc(&e.api.query, handle, "uc_query")
	if (runtime.GOOS == "darwin" || runtime.GOOS == "ios") && runtime.GOARCH == "arm64" {
		var control func(uintptr, uint32, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uint32) int32
		purego.RegisterLibFunc(&control, handle, "uc_ctl")
		e.api.ctl = func(engine uintptr, command, value uint32) int32 {
			return control(engine, command, 0, 0, 0, 0, 0, 0, value)
		}
	} else {
		purego.RegisterLibFunc(&e.api.ctl, handle, "uc_ctl")
	}
	purego.RegisterLibFunc(&e.api.strerror, handle, "uc_strerror")
	purego.RegisterLibFunc(&e.api.memMap, handle, "uc_mem_map")
	purego.RegisterLibFunc(&e.api.memUnmap, handle, "uc_mem_unmap")
	purego.RegisterLibFunc(&e.api.memRead, handle, "uc_mem_read")
	purego.RegisterLibFunc(&e.api.memWrite, handle, "uc_mem_write")
	purego.RegisterLibFunc(&e.api.regRead, handle, "uc_reg_read")
	purego.RegisterLibFunc(&e.api.regWrite, handle, "uc_reg_write")
	purego.RegisterLibFunc(&e.api.emuStart, handle, "uc_emu_start")
	purego.RegisterLibFunc(&e.api.emuStop, handle, "uc_emu_stop")
	purego.RegisterLibFunc(&e.api.hookAdd, handle, "uc_hook_add")
	purego.RegisterLibFunc(&e.api.hookDel, handle, "uc_hook_del")
}

func (e *Engine) MemMap(address, size uint64) error {
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	return e.err(e.api.memMap(handle, address, size, protAll))
}

func (e *Engine) MemUnmap(address, size uint64) error {
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	return e.err(e.api.memUnmap(handle, address, size))
}

func (e *Engine) MemRead(address, size uint64) ([]byte, error) {
	handle, done, err := e.beginOperation()
	if err != nil {
		return nil, err
	}
	defer done()
	if err := e.checkMemory(address, size); err != nil {
		return nil, err
	}
	data := make([]byte, size)
	if len(data) == 0 {
		return data, nil
	}
	err = e.err(e.api.memRead(handle, address, unsafe.Pointer(&data[0]), size))
	return data, err
}

func (e *Engine) MemReadInto(data []byte, address uint64) error {
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	if len(data) == 0 {
		return nil
	}
	if err := e.checkMemory(address, uint64(len(data))); err != nil {
		return err
	}
	return e.err(e.api.memRead(handle, address, unsafe.Pointer(&data[0]), uint64(len(data))))
}

func (e *Engine) MemWrite(address uint64, data []byte) error {
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	if len(data) == 0 {
		return nil
	}
	if err := e.checkMemory(address, uint64(len(data))); err != nil {
		return err
	}
	e.checkpointMu.Lock()
	checkpoint := e.checkpoint
	e.checkpointMu.Unlock()
	if checkpoint != nil {
		if err := checkpoint.capture(address, uint64(len(data))); err != nil {
			return err
		}
	}
	return e.err(e.api.memWrite(handle, address, unsafe.Pointer(&data[0]), uint64(len(data))))
}

func (e *Engine) RegRead(register int) (uint64, error) {
	handle, done, err := e.beginOperation()
	if err != nil {
		return 0, err
	}
	defer done()
	var value uint64
	err = e.err(e.api.regRead(handle, int32(register), unsafe.Pointer(&value)))
	return value, err
}

func (e *Engine) RegWrite(register int, value uint64) error {
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	return e.err(e.api.regWrite(handle, int32(register), unsafe.Pointer(&value)))
}

func (e *Engine) RegRead128(register int) ([16]byte, error) {
	handle, done, err := e.beginOperation()
	if err != nil {
		return [16]byte{}, err
	}
	defer done()
	var value [16]byte
	err = e.err(e.api.regRead(handle, int32(register), unsafe.Pointer(&value[0])))
	return value, err
}

func (e *Engine) RegWrite128(register int, value [16]byte) error {
	handle, done, err := e.beginOperation()
	if err != nil {
		return err
	}
	defer done()
	return e.err(e.api.regWrite(handle, int32(register), unsafe.Pointer(&value[0])))
}

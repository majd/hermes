package unicornruntime

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

var (
	flushInstructionCache = kernel32.NewProc("FlushInstructionCache")
	amd64LongjmpAddress   uintptr
)

// amd64Longjmp restores the nonvolatile state saved by the Windows x64
// _setjmp function without invoking the system unwinder. Unicorn saves a null
// frame specifically because its generated code has no Windows unwind data.
var amd64Longjmp = []byte{
	0x89, 0xd0, 0x85, 0xc0, 0x75, 0x02, 0xff, 0xc0, 0x0f, 0xae, 0x51, 0x58,
	0xd9, 0x69, 0x5c, 0xf3, 0x0f, 0x6f, 0x71, 0x60, 0xf3, 0x0f, 0x6f, 0x79,
	0x70, 0xf3, 0x44, 0x0f, 0x6f, 0x81, 0x80, 0x00, 0x00, 0x00, 0xf3, 0x44,
	0x0f, 0x6f, 0x89, 0x90, 0x00, 0x00, 0x00, 0xf3, 0x44, 0x0f, 0x6f, 0x91,
	0xa0, 0x00, 0x00, 0x00, 0xf3, 0x44, 0x0f, 0x6f, 0x99, 0xb0, 0x00, 0x00,
	0x00, 0xf3, 0x44, 0x0f, 0x6f, 0xa1, 0xc0, 0x00, 0x00, 0x00, 0xf3, 0x44,
	0x0f, 0x6f, 0xa9, 0xd0, 0x00, 0x00, 0x00, 0xf3, 0x44, 0x0f, 0x6f, 0xb1,
	0xe0, 0x00, 0x00, 0x00, 0xf3, 0x44, 0x0f, 0x6f, 0xb9, 0xf0, 0x00, 0x00,
	0x00, 0x48, 0x8b, 0x59, 0x08, 0x48, 0x8b, 0x69, 0x18, 0x48, 0x8b, 0x71,
	0x20, 0x48, 0x8b, 0x79, 0x28, 0x4c, 0x8b, 0x61, 0x30, 0x4c, 0x8b, 0x69,
	0x38, 0x4c, 0x8b, 0x71, 0x40, 0x4c, 0x8b, 0x79, 0x48, 0x4c, 0x8b, 0x59,
	0x50, 0x48, 0x8b, 0x61, 0x10, 0x41, 0xff, 0xe3,
}

func prepareArchitectureLibrary(image []byte, imports uint64) error {
	longjmp, err := findImport(image, imports, "msvcrt.dll", "longjmp")
	if err != nil {
		return err
	}
	replacement, err := allocateAMD64Longjmp()
	if err != nil {
		return err
	}
	if err := replaceImport(longjmp, replacement); err != nil {
		return fmt.Errorf("replace longjmp import: %w", err)
	}
	return nil
}

func allocateAMD64Longjmp() (uintptr, error) {
	if amd64LongjmpAddress != 0 {
		return amd64LongjmpAddress, nil
	}
	var allocate func(uintptr, uintptr, uint32, uint32) *byte
	purego.RegisterFunc(&allocate, originalVirtualAlloc.Load())
	size := uintptr(len(amd64Longjmp))
	memory := allocate(0, size, windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
	if memory == nil {
		return 0, errors.New("could not allocate compatible longjmp")
	}
	copy(unsafe.Slice(memory, size), amd64Longjmp)
	address := uintptr(unsafe.Pointer(memory))
	var oldProtection uint32
	if err := windows.VirtualProtect(address, size, windows.PAGE_EXECUTE_READ, &oldProtection); err != nil {
		_ = windows.VirtualFree(address, 0, windows.MEM_RELEASE)
		return 0, fmt.Errorf("make compatible longjmp executable: %w", err)
	}
	result, _, flushErr := flushInstructionCache.Call(uintptr(windows.CurrentProcess()), address, size)
	if result == 0 {
		_ = windows.VirtualFree(address, 0, windows.MEM_RELEASE)
		return 0, fmt.Errorf("flush compatible longjmp instructions: %w", flushErr)
	}
	amd64LongjmpAddress = address
	return address, nil
}

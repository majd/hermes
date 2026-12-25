package unicornruntime

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	peSignature            = 0x00004550
	pe32PlusMagic          = 0x020b
	peImportDirectory      = 1
	peOptionalHeaderOffset = 24
	peDataDirectoryOffset  = 112
	peImportDescriptorSize = 20
	peOrdinalFlag64        = uint64(1 << 63)
)

var (
	prepareLibraryMu     sync.Mutex
	originalVirtualAlloc atomic.Uintptr
	virtualAllocHook     = syscall.NewCallback(commitVirtualAlloc)
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	getModuleInformation = kernel32.NewProc("K32GetModuleInformation")
)

func prepareLibrary(handle syscall.Handle) error {
	prepareLibraryMu.Lock()
	defer prepareLibraryMu.Unlock()
	image, err := moduleImage(handle)
	if err != nil {
		return err
	}
	imports, err := peImports(image)
	if err != nil {
		return err
	}
	virtualAlloc, err := findImport(image, imports, "kernel32.dll", "VirtualAlloc")
	if err != nil {
		return err
	}
	currentVirtualAlloc := *virtualAlloc
	if currentVirtualAlloc != virtualAllocHook {
		known := originalVirtualAlloc.Load()
		if known != 0 && known != currentVirtualAlloc {
			return errors.New("VirtualAlloc import changed unexpectedly")
		}
		originalVirtualAlloc.Store(currentVirtualAlloc)
		if err := replaceImport(virtualAlloc, virtualAllocHook); err != nil {
			return fmt.Errorf("replace VirtualAlloc import: %w", err)
		}
	} else if originalVirtualAlloc.Load() == 0 {
		return errors.New("VirtualAlloc hook has no original function")
	}
	return prepareArchitectureLibrary(image, imports)
}

// The module is owned by the loader. Its memory is valid until FreeLibrary.
func moduleImage(handle syscall.Handle) ([]byte, error) {
	// MODULEINFO has pointer-sized fields on either side of a DWORD.
	var info struct {
		base  *byte
		size  uint32
		entry uintptr
	}
	ok, _, err := getModuleInformation.Call(uintptr(windows.CurrentProcess()), uintptr(handle),
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if ok == 0 {
		return nil, fmt.Errorf("query Unicorn module: %w", err)
	}
	return unsafe.Slice(info.base, info.size), nil
}

func peImports(image []byte) (uint64, error) {
	if len(image) < 0x40 || binary.LittleEndian.Uint16(image) != 0x5a4d {
		return 0, errors.New("invalid DOS header")
	}
	nt := uint64(binary.LittleEndian.Uint32(image[0x3c:]))
	optional := nt + peOptionalHeaderOffset
	directory := optional + peDataDirectoryOffset + peImportDirectory*8
	if directory+8 > uint64(len(image)) || binary.LittleEndian.Uint32(image[nt:]) != peSignature {
		return 0, errors.New("invalid PE header")
	}
	if binary.LittleEndian.Uint16(image[optional:]) != pe32PlusMagic {
		return 0, errors.New("expected a 64-bit Unicorn PE image")
	}
	imports := uint64(binary.LittleEndian.Uint32(image[directory:]))
	if imports == 0 || imports+peImportDescriptorSize > uint64(len(image)) {
		return 0, errors.New("invalid PE import directory")
	}
	return imports, nil
}

func findImport(image []byte, imports uint64, dll, function string) (*uintptr, error) {
	for pos := imports; pos+peImportDescriptorSize <= uint64(len(image)); pos += peImportDescriptorSize {
		descriptor := image[pos : pos+peImportDescriptorSize]
		nameRVA := binary.LittleEndian.Uint32(descriptor[12:])
		if nameRVA == 0 {
			break
		}
		name, err := readImageString(image, uint64(nameRVA))
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(name, dll) {
			continue
		}
		names := uint64(binary.LittleEndian.Uint32(descriptor))
		addresses := uint64(binary.LittleEndian.Uint32(descriptor[16:]))
		if names == 0 || addresses == 0 {
			break
		}
		for offset := uint64(0); ; offset += 8 {
			if names+offset+8 > uint64(len(image)) || addresses+offset+8 > uint64(len(image)) {
				return nil, errors.New("PE import table extends beyond the image")
			}
			entry := binary.LittleEndian.Uint64(image[names+offset:])
			if entry == 0 {
				break
			}
			if entry&peOrdinalFlag64 != 0 {
				continue
			}
			name, err := readImageString(image, entry+2)
			if err != nil {
				return nil, err
			}
			if name == function {
				return (*uintptr)(unsafe.Pointer(&image[addresses+offset])), nil
			}
		}
	}
	return nil, fmt.Errorf("%s!%s import was not found", dll, function)
}

func readImageString(image []byte, rva uint64) (string, error) {
	if rva >= uint64(len(image)) {
		return "", errors.New("PE string extends beyond the image")
	}
	name, _, ok := bytes.Cut(image[rva:], []byte{0})
	if !ok {
		return "", errors.New("PE string is not terminated")
	}
	return string(name), nil
}

func replaceImport(slot *uintptr, replacement uintptr) error {
	if *slot == replacement {
		return nil
	}
	address := uintptr(unsafe.Pointer(slot))
	var old uint32
	if err := windows.VirtualProtect(address, unsafe.Sizeof(*slot), windows.PAGE_READWRITE, &old); err != nil {
		return fmt.Errorf("make import table writable: %w", err)
	}
	*slot = replacement
	var ignored uint32
	if err := windows.VirtualProtect(address, unsafe.Sizeof(*slot), old, &ignored); err != nil {
		return fmt.Errorf("restore import table protection: %w", err)
	}
	return nil
}

func commitVirtualAlloc(address, size, allocationType, protection uintptr) uintptr {
	if allocationType == windows.MEM_RESERVE && protection == windows.PAGE_EXECUTE_READWRITE {
		allocationType |= windows.MEM_COMMIT
	}
	result, _, _ := syscall.SyscallN(originalVirtualAlloc.Load(), address, size, allocationType, protection)
	return result
}

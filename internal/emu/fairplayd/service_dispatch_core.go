package fairplayd

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/majd/hermes/internal/sap/unicorn"
)

type dispatchCall struct {
	daemon    *Daemon
	name      string
	arguments [6]uint64
	result    uint64
	err       error
}

func (call *dispatchCall) handleGroup1() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {

	case "_malloc", "_malloc_type_malloc", "_malloc_zone_malloc", "_operator new", "__Znwm":
		result, err = d.allocate(arguments[0])
	case "_mmap":
		result, err = d.mapFile(arguments)
	case "_calloc", "_malloc_type_calloc":
		if arguments[0] != 0 && arguments[1] > math.MaxUint64/arguments[0] {
			return true, errors.New("calloc size overflows")
		}
		result, err = d.allocate(arguments[0] * arguments[1])
	case "_realloc", "_malloc_type_realloc":
		result, err = d.allocate(arguments[1])
	case "_memcpy", "_memmove":
		result, err = d.memoryCopy(arguments[0], arguments[1], arguments[2])
	case "_memset":
		result, err = d.memorySet(arguments[0], byte(arguments[1]), arguments[2])
	case "_bzero":
		_, err = d.memorySet(arguments[0], 0, arguments[1])
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup2() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_strlen":
		var value string
		value, err = d.readCString(arguments[0], 1<<20)
		result = uint64(len(value))
	case "_strcmp":
		var left, right string
		left, err = d.readCString(arguments[0], 1<<20)
		if err == nil {
			right, err = d.readCString(arguments[1], 1<<20)
		}
		result = uint64(int64(strings.Compare(left, right)))
	case "_strtol":
		var value string
		value, err = d.readCString(arguments[0], 4096)
		if err == nil {
			base := int(arguments[2])
			if base != 0 && (base < 2 || base > 36) {
				return true, errors.New("strtol base is invalid")
			}
			var parsed int64
			parsed, err = strconv.ParseInt(value, base, 64)
			if err != nil {
				d.setErrno(22)
				result = 0
				err = nil
			} else {
				result = uint64(parsed)
			}
			if arguments[1] != 0 {
				writeErr := d.writeUint64(arguments[1], arguments[0]+uint64(len(value)))
				if err == nil {
					err = writeErr
				}
			}
		}
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup3() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_arc4random":
		result = uint64(d.nextRandom())
		d.recordDiagnostic("arc4random=%#x", result)
	case "_ptrace":
		result = 0
	case "_container_system_path_for_identifier":
		identifier := ""
		if arguments[1] != 0 {
			identifier, _ = d.readCString(arguments[1], 4096)
		}
		result, err = d.copyHeap([]byte("/private/var/mobile/Library/FairPlay\x00"))
		if err == nil {
			d.mu.Lock()
			d.recent = append(d.recent, fmt.Sprintf("container_system_path_for_identifier(%#x,%q)", arguments[0], identifier))
			d.mu.Unlock()
		}
	case "_objc_autoreleasePoolPush":
		result = 1
	case "_objc_autoreleasePoolPop":
		result = 0
	case "_objc_msgSend":
		selector := ""
		if arguments[1] != 0 {
			selector, _ = d.readCString(arguments[1], 4096)
		}
		d.mu.Lock()
		d.recent = append(d.recent, fmt.Sprintf("objc_msgSend(%#x,%q)", arguments[0], selector))
		d.mu.Unlock()
		if selector != "isEphemeralMultiUser" {
			result = arguments[0]
		}
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup4() (bool, error) {
	d, name, arguments :=

		call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_sysconf":
		d.recordDiagnostic("sysconf(name=%d)", arguments[0])
		if arguments[0] == 29 {
			result = d.systemPageSize()
		} else {
			result = math.MaxUint64
			d.setErrno(22)
		}
	case "_stat", "_stat$INODE64", "_lstat", "_lstat$INODE64":
		result, err = d.statPath(name, arguments[0], arguments[1])
	case "_open", "_open$NOCANCEL", "_open_dprotected_np":
		result, err = d.openFile(name, arguments)
	case "_mkdir":
		result, err = d.makeDirectory(arguments[0], arguments[1])
	case "_rename":
		result, err = d.renameFile(arguments[0], arguments[1])
	case "_unlink":
		result, err = d.unlinkFile(arguments[0])
	case "_read", "_read$NOCANCEL":
		result, err = d.readFile(arguments[0], arguments[1], arguments[2])
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup5() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_write", "_write$NOCANCEL":
		result, err = d.writeFile(arguments[0], arguments[1], arguments[2])
	case "_ftruncate":
		result = d.truncateFile(arguments[0], arguments[1])
	case "_fcntl":
		d.recordDiagnostic("fcntl(fd=%d,command=%d,arg=%#x)", arguments[0], arguments[1], arguments[2])
		result = 0
	case "_fstat", "_fstat$INODE64":
		result, err = d.statFile(arguments[0], arguments[1])
	case "_close", "_close$NOCANCEL":
		result = d.closeFile(arguments[0])
	case "_munmap", "_free", "_malloc_type_free":
		result = 0
	case "_vm_allocate", "_mach_vm_allocate":
		if arguments[1] == 0 {
			return true, fmt.Errorf("%s address output is nil", name)
		}
		var allocation uint64
		allocation, err = d.allocate(align(arguments[2], d.systemPageSize()))
		if err == nil {
			err = d.writeUint64(arguments[1], allocation)
		}
		d.recordDiagnostic("%s(size=%#x,flags=%#x,address=%#x)", name, arguments[2], arguments[3], allocation)
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup6(

// Guest allocations live in one pre-mapped arena. Reclaiming individual
// ranges is unnecessary for the short-lived request and would invalidate
// later bump allocations that share the same Unicorn mapping.
) (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_vm_deallocate", "_mach_vm_deallocate":

		result = 0
	case "_dlopen":
		result, err = d.openDynamicLibrary(arguments[0])
	case "_dlsym":
		result, err = 0, d.dynamicSymbol(arguments[1])
	case "___error":
		if d.errnoAddress == 0 {
			d.errnoAddress, err = d.allocate(4)
		}
		result = d.errnoAddress
	case "_mach_msg":
		result, err = d.machMessage(arguments)
	case "_CC_SHA1_Init":
		if arguments[0] == 0 {
			return true, errors.New("CC_SHA1_Init context is nil")
		}
		d.sha1Contexts[arguments[0]] = sha1.New()
		result = 1
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup7() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_CC_SHA1_Update":
		context, ok := d.sha1Contexts[arguments[0]]
		if !ok {
			return true, errors.New("CC_SHA1_Update received an unknown context")
		}
		stack, _ := d.engine.RegRead(unicorn.RegARM64SP)
		d.recordDiagnostic("CC_SHA1_Update(buffer=%#x,length=%#x,stack=%#x)", arguments[1], arguments[2], stack)
		if arguments[2] != 0 {
			var data []byte
			data, err = d.engine.MemRead(arguments[1], arguments[2])
			if err == nil {
				_, err = context.Write(data)
			}
		}
		result = 1
	case "_CC_SHA1_Final":
		context, ok := d.sha1Contexts[arguments[1]]
		if !ok {
			return true, errors.New("CC_SHA1_Final received an unknown context")
		}
		if arguments[0] == 0 {
			return true, errors.New("CC_SHA1_Final output is nil")
		}
		err = d.writeMemory(arguments[0], context.Sum(nil))
		delete(d.sha1Contexts, arguments[1])
		result = 1
	case "_cc_clear":
		_, err = d.memorySet(arguments[1], 0, arguments[0])
	case "_ccder_sizeof_integer":
		result = arguments[0]*8 + 1
	case "_ccec_cp_256":
		result, err = d.allocate(1024)
	default:
		return false, nil
	}
	return true, nil
}

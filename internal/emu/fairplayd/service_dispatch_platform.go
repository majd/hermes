package fairplayd

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (call *dispatchCall) handleGroup14() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.
		arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_CFNumberGetValue":
		value, ok := d.cfNumbers[arguments[0]]
		if !ok || arguments[2] == 0 {
			result = 0
			break
		}

		if arguments[1] == 3 {
			err = d.writeUint32(arguments[2], uint32(value))
		} else {
			err = d.writeUint64(arguments[2], uint64(value))
		}
		if err == nil {
			result = 1
		}
	case "_CFDataGetLength":
		data, ok := d.cfData[arguments[0]]
		if !ok {
			return true, errors.New("CFDataGetLength received an unknown object")
		}
		result = uint64(len(data))
	case "_CFDataGetBytes":
		data, ok := d.cfData[arguments[0]]
		if !ok {
			return true, errors.New("CFDataGetBytes received an unknown object")
		}
		location, length := arguments[1], arguments[2]
		if location > uint64(len(data)) || length > uint64(len(data))-location {
			return true, errors.New("CFDataGetBytes range exceeds object")
		}
		if length != 0 {
			err = d.writeMemory(arguments[3], data[location:location+length])
		}
	default:
		return false, nil
	}
	return true, nil
}
func

// SecTask is opaque to the daemon. Keep the audit-token address as the
// object identity so subsequent entitlement queries remain tied to the
// same synthetic sender.
(call *dispatchCall) handleGroup15() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_SecTaskCreateWithAuditToken":

		result = arguments[1]
		if result == 0 {
			result, err = d.allocate(32)
		}
	case "_SecTaskCopyValueForEntitlement":
		entitlement := ""
		if arguments[1] != 0 {
			entitlement, _ = d.readCString(arguments[1], 4096)
		}
		d.recordDiagnostic("SecTaskCopyValueForEntitlement(%q)", entitlement)
		if arguments[2] != 0 {
			err = d.writeMemory(arguments[2], make([]byte, 8))
		}
		if err == nil {
			result, err = d.copyEntitlement(entitlement)
		}
	default:
		return false, nil
	}
	return true, nil
}

func (d *Daemon) copyEntitlement(entitlement string) (uint64, error) {
	d.mu.Lock()
	value, ok := d.entitlements[entitlement]
	d.mu.Unlock()
	if !ok {
		return 0, nil
	}
	if entitlement != "fairplay-client" {
		return d.copyHeap(append([]byte(value), 0))
	}
	number, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, err
	}
	result, err := d.allocate(16)
	if err == nil {
		d.cfNumbers[result] = number
	}
	return result, err
}
func (call *dispatchCall) handleGroup16() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_CFMachPortCreateRunLoopSource", "_CFFileDescriptorCreateRunLoopSource", "_CFRunLoopGetCurrent", "_CFRunLoopGetMain":
		result = 1
	case "_CFRunLoopAddSource":
		result = 0
	case "_kqueue":
		result = 10
	case "_CFFileDescriptorGetNativeDescriptor":
		result = 10
	case "_gettimeofday":
		if arguments[0] != 0 {
			data := make([]byte, 16)
			binary.LittleEndian.PutUint64(data[0:8], deterministicFairPlayUnixTime)
			err = d.writeMemory(arguments[0], data)
		}
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup17() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_audit_token_to_au32":
		x6, readX6Err := d.engine.RegRead(unicorn.RegARM64X6)
		x7, readX7Err := d.engine.RegRead(unicorn.RegARM64X7)
		stack, readStackErr := d.engine.RegRead(unicorn.RegARM64SP)
		if readX6Err != nil {
			return true, fmt.Errorf("read audit PID output: %w", readX6Err)
		}
		if readX7Err != nil {
			return true, fmt.Errorf("read audit session output: %w", readX7Err)
		}
		if readStackErr != nil {
			return true, fmt.Errorf("read audit PID-version stack: %w", readStackErr)
		}
		stackArgument, readStackArgumentErr := d.engine.MemRead(stack, 8)
		if readStackArgumentErr != nil {
			return true, fmt.Errorf("read audit PID-version output: %w", readStackArgumentErr)
		}
		pidVersionOutput := binary.LittleEndian.Uint64(stackArgument)
		d.recordDiagnostic("audit_token_to_au32(%#x,%#x,%#x,%#x,%#x,%#x,%#x,%#x,%#x)", arguments[0], arguments[1], arguments[2], arguments[3], arguments[4], arguments[5], x6, x7, pidVersionOutput)
		var token []byte
		token, err = d.engine.MemRead(arguments[0], 32)
		outputs := [...]uint64{arguments[1], arguments[2], arguments[3], arguments[4], arguments[5], x6, x7, pidVersionOutput}
		for index, output := range outputs {
			if err != nil {
				break
			}
			if output != 0 {
				err = d.writeUint32(output, binary.LittleEndian.Uint32(token[index*4:index*4+4]))
			}
		}
	case "_csr_get_active_config":
		d.recordDiagnostic("csr_get_active_config(%#x)", arguments[0])
		if arguments[0] != 0 {
			err = d.writeUint32(arguments[0], 0)
		}
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup18() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_bootpolicy_get_security_mode":
		d.recordDiagnostic("bootpolicy_get_security_mode(%#x,%#x,%#x)", arguments[0], arguments[1], arguments[2])
		if arguments[2] != 0 {
			err = d.writeUint32(arguments[2], 1)
		}
		result = 0
	case "_pthread_self":
		result = 1
	case "_pthread_get_qos_class_np":
		if arguments[1] != 0 {
			err = d.writeUint32(arguments[1], 0)
		}
		result = 0x15
	case "_pthread_once":
		err = d.beginPthreadOnce(arguments[0], arguments[1])
	case "$pthread_once_return":
		err = d.finishPthreadOnce()
	case "_pthread_set_qos_class_self_np":
		result = 0
	case "_xpc_connection_create_mach_service":
		result, err = d.allocate(32)
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup19() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments

	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_xpc_connection_set_event_handler", "_xpc_connection_resume", "_xpc_connection_activate":
		result = 0
	case "___chkstk_darwin":

		result = arguments[0]
	case "_CFRunLoopRun", "_dispatch_main":
		d.mu.Lock()
		d.ready = true
		d.mu.Unlock()
		err = d.engine.Stop()
	case "_exit", "___stack_chk_fail", "_abort":
		return true, errors.New("daemon terminated")
	default:
		return false, nil
	}
	return true, nil
}
func (d *Daemon) dispatch(name string) error {
	arguments, err := d.arguments()
	if err != nil {
		return err
	}
	d.recordDispatchCall(name)
	result := uint64(0)
	call := &dispatchCall{daemon: d, name: name, arguments: arguments, result: result, err: err}
	if err := call.run(); err != nil {
		return err
	}
	result, err = call.result, call.err

	if err != nil {
		return fmt.Errorf("handle fairplayd service %s: %w", name, err)
	}
	if err := d.engine.RegWrite(unicorn.RegARM64X0, result); err != nil {
		return fmt.Errorf("write service result: %w", err)
	}
	return nil
}

func (d *Daemon) recordDispatchCall(name string) {
	fileCall := name == "_open" || name == "_open$NOCANCEL" || name == "_open_dprotected_np" || name == "_unlink" || name == "_read" || name == "_read$NOCANCEL" || name == "_stat" || name == "_stat$INODE64" || name == "_lstat" || name == "_lstat$INODE64"
	diagnostic := name == "_mmap" || strings.HasPrefix(name, "_fstat") || strings.HasPrefix(name, "_CC_SHA1_")
	returnAddress, err := d.engine.RegRead(unicorn.RegARM64LR)
	if err != nil {
		return
	}
	if fileCall {
		d.recordFileDiagnostic("%s caller=%#x", name, returnAddress)
	}
	if diagnostic {
		d.recordDiagnostic("%s caller=%#x", name, returnAddress)
	}
}

func (call *dispatchCall) run() error {
	handlers := []func() (bool, error){call.handleGroup1, call.handleGroup2, call.handleGroup3, call.handleGroup4, call.handleGroup5, call.handleGroup6, call.handleGroup7, call.handleGroup8, call.handleGroup9, call.handleGroup10, call.handleGroup11, call.handleGroup12, call.handleGroup13, call.handleGroup14, call.handleGroup15, call.handleGroup16, call.handleGroup17, call.handleGroup18, call.handleGroup19}
	for _, handler := range handlers {
		handled, err := handler()
		if err != nil {
			return err
		}
		if handled {
			return nil
		}
	}
	return nil
}

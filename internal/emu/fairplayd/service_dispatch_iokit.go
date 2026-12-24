package fairplayd

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (call *dispatchCall) handleGroup8() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_bootstrap_check_in":
		if arguments[2] == 0 {
			return true, errors.New("bootstrap port output is nil")
		}
		if arguments[1] != 0 {
			d.pendingName, _ = d.readCString(arguments[1], 4096)
		}
		port := d.nextPort
		d.nextPort++
		err = d.writeUint32(arguments[2], port)
	case "_CFMachPortCreate":
		d.mu.Lock()
		port := d.nextPort
		d.nextPort++
		d.mu.Unlock()
		result, err = d.newPortReference(port)
		if err == nil {
			d.setCallback(arguments[1], contextInfo(arguments[2]), result, port)
		}
	case "_CFMachPortCreateWithPort":
		port := uint32(arguments[1])
		result, err = d.newPortReference(port)
		if err == nil {
			d.setCallback(arguments[2], contextInfo(arguments[3]), result, port)
		}
	case "_CFFileDescriptorCreate":
		d.setCallback(arguments[3], contextInfo(arguments[4]), 2, 0)
		result = 2
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup9() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_CFMachPortGetPort":
		d.recordDiagnostic("CFMachPortGetPort(%#x)", arguments[0])
		var data []byte
		data, err = d.engine.MemRead(arguments[0]+16, 4)
		if err == nil {
			result = uint64(binary.LittleEndian.Uint32(data))
		} else {
			err = fmt.Errorf("read port reference %#x: %w", arguments[0], err)
		}
	case "_IOMainPort", "_IOMasterPort":
		if arguments[1] == 0 {
			return true, fmt.Errorf("%s output is nil", name)
		}
		err = d.writeUint32(arguments[1], d.nextPort)
		d.nextPort++
	case "_IOServiceMatching", "_IOServiceNameMatching":
		matchingName := ""
		if arguments[0] != 0 {
			matchingName, _ = d.readCString(arguments[0], 4096)
		}
		d.recordDiagnostic("%s(%q)", name, matchingName)
		result, err = d.allocate(16)
	case "_IOServiceGetMatchingService":
		result = uint64(d.nextPort)
		d.nextPort++
	case "_IORegistryEntryFromPath":
		registryPath := ""
		if arguments[1] != 0 {
			registryPath, _ = d.readCString(arguments[1], 4096)
		}
		d.recordDiagnostic("IORegistryEntryFromPath(%q)", registryPath)
		result = uint64(d.nextPort)
		d.nextPort++
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup10() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_IORegistryEntryCreateCFProperty":
		propertyName := ""
		if arguments[1] != 0 {
			propertyName, _ = d.readCString(arguments[1], 4096)
		}
		d.recordDiagnostic("IORegistryEntryCreateCFProperty(entry=%#x,key=%q)", arguments[0], propertyName)
		if propertyName == "product-id" && len(d.deviceProductID) == 20 {
			result, err = d.allocate(16)
			if err == nil {
				d.cfData[result] = append([]byte(nil), d.deviceProductID...)
			}
		}
	case "_IOServiceGetMatchingServices":
		if arguments[2] == 0 {
			return true, errors.New("IOServiceGetMatchingServices iterator output is nil")
		}
		iterator := d.nextPort
		d.nextPort++
		d.ioIterators[iterator] = false
		err = d.writeUint32(arguments[2], iterator)
	case "_IOIteratorNext":
		iterator := uint32(arguments[0])
		if exhausted, ok := d.ioIterators[iterator]; ok && !exhausted {
			d.ioIterators[iterator] = true
			result = uint64(d.nextPort)
			d.nextPort++
		}
	case "_IOServiceOpen":
		if arguments[3] == 0 {
			return true, errors.New("IOServiceOpen connection output is nil")
		}
		err = d.writeUint32(arguments[3], d.nextPort)
		d.nextPort++
	case "_IOObjectRelease", "_IOServiceClose":
		result = 0
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup11() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_IOConnectCallStructMethod":
		result, err = d.ioConnectCallStructMethod(arguments)
	default:
		return false, nil
	}
	return true, nil
}

func (d *Daemon) ioConnectCallStructMethod(arguments [6]uint64) (uint64, error) {
	outputSize, inputTag := d.iokitCallMetadata(arguments)
	if d.iokitBridge == nil {
		return 0, nil
	}
	if arguments[3] > fairPlayIOKitMessageSize {
		return 0, errors.New("FairPlay IOKit input exceeds method limit")
	}
	var input []byte
	var err error
	if arguments[3] != 0 {
		input, err = d.engine.MemRead(arguments[2], arguments[3])
		if err != nil {
			return 0, fmt.Errorf("read FairPlay IOKit input: %w", err)
		}
	}
	result, output, err := d.iokitBridge.Call(d.context, uint32(arguments[1]), input, outputSize)
	if err != nil {
		return uint64(result), err
	}
	if uint64(len(output)) > outputSize {
		return uint64(result), errors.New("FairPlay IOKit bridge output exceeds guest capacity")
	}
	if len(output) != 0 {
		err = d.writeMemory(arguments[4], output)
	}
	if err == nil && arguments[5] != 0 {
		encodedSize := binary.LittleEndian.AppendUint64(nil, uint64(len(output)))
		err = d.writeMemory(arguments[5], encodedSize)
	}
	_ = inputTag
	return uint64(result), err
}

func (d *Daemon) iokitCallMetadata(arguments [6]uint64) (uint64, uint32) {
	outputSize, inputTag := uint64(0), uint32(0)
	if arguments[2] != 0 && arguments[3] >= 4 {
		if data, err := d.engine.MemRead(arguments[2], 4); err == nil {
			inputTag = binary.LittleEndian.Uint32(data)
		}
	}
	if arguments[5] != 0 {
		if data, err := d.engine.MemRead(arguments[5], 8); err == nil {
			outputSize = binary.LittleEndian.Uint64(data)
		}
	}
	returnAddress, _ := d.engine.RegRead(unicorn.RegARM64LR)
	d.recordDiagnostic("IOConnectCallStructMethod(connection=%#x,selector=%d,inputSize=%#x,inputTag=%#x,output=%#x,outputSize=%#x,return=%#x)", arguments[0], arguments[1], arguments[3], inputTag, arguments[4], outputSize, returnAddress-daemonBase)
	return outputSize, inputTag
}
func (call *dispatchCall) handleGroup12(

// The emulated runtime treats immutable CF strings as their stable UTF-8
// backing pointer. FairPlay only retains and compares these values here;
// returning null prevents the authenticated class-candidate cache from
// being created at all.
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
	case "_CFStringCreateWithCString", "_CFStringCreateWithCStringNoCopy":

		result = arguments[1]
	case "_CFStringGetLength":
		var value string
		value, err = d.readCString(arguments[0], 1<<20)
		result = uint64(len(value))
	case "_CFStringGetMaximumSizeForEncoding":
		if arguments[0] > math.MaxUint64/4 {
			return true, errors.New("CF string size overflows")
		}
		result = arguments[0] * 4
	case "_CFStringGetCString":
		var value string
		value, err = d.readCString(arguments[0], 1<<20)
		if err == nil && arguments[2] > 0 {
			data := append([]byte(value), 0)
			d.recordDiagnostic("CFStringGetCString(length=%d,capacity=%d,encoding=%#x)", len(value), arguments[2], arguments[3])
			if uint64(len(data)) > arguments[2] {
				result = 0
			} else {
				err = d.writeMemory(arguments[1], data)
				result = 1
			}
		}
	case "_CFStringGetSystemEncoding":
		result = 0x08000100
	default:
		return false, nil
	}
	return true, nil
}
func (call *dispatchCall) handleGroup13() (bool, error) {
	d, name, arguments := call.daemon, call.name, call.arguments
	result, err := call.result, call.err
	_ = d
	_ = name
	_ = arguments
	defer func() {
		call.result, call.err = result, err
	}()
	switch call.name {
	case "_MGCopyAnswer":
		key := ""
		if arguments[0] != 0 {
			key, _ = d.readCString(arguments[0], 4096)
		}
		d.recordDiagnostic("MGCopyAnswer(%q)", key)
		if key == "UniqueDeviceID" && len(d.machineID) != 0 {
			result, err = d.copyHeap(append([]byte(hex.EncodeToString(d.machineID)), 0))
		}
	case "_CFGetTypeID":
		if _, ok := d.cfData[arguments[0]]; ok {
			result = 2
		} else if _, ok := d.cfNumbers[arguments[0]]; ok {
			result = 3
		} else {
			result = 1
		}
	case "_CFStringGetTypeID":
		result = 1
	case "_CFDataGetTypeID":
		result = 2
	case "_CFNumberGetTypeID":
		result = 3
	default:
		return false, nil
	}
	return true, nil
}

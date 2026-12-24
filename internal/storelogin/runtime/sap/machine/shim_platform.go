package machine

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const (
	fakeHandle        = uint64(math.MaxUint64)
	coreFPFile        = uint64(3)
	adiFile           = uint64(5)
	icxsPath          = "./../CoreFP.icxs"
	keySerial         = "IOPlatformSerialNumber"
	keyUUID           = "IOPlatformUUID"
	keyBoard          = "board-id"
	keyedMessage      = "objectForKey:"
	xpcDictionaryType = uint64(0xffff100000000001)
)

func (s *shims) registerPlatformServices() error {
	for _, services := range platformServiceGroups(s) {
		for _, service := range services {
			if err := s.addAliases(service.names, service.handler); err != nil {
				return err
			}
		}
	}
	return s.registerPlatformData()
}

func (s *shims) registerPlatformData() error {
	var err error
	s.errno, err = s.addData("guest.errno", make([]byte, 8))
	if err != nil {
		return err
	}
	if _, err := s.addData("___stack_chk_guard", []byte{0xA5, 0x71, 0x3C, 0xD9, 0x86, 0x42, 0xEF, 0x10}); err != nil {
		return err
	}
	for _, name := range []string{
		"_NDR_record",
		"_kCFAllocatorDefault",
		"_kCFAllocatorNull",
		"_kDADiskDescriptionVolumeUUIDKey",
		"_kIOMasterPortDefault",
	} {
		if _, err := s.addData(name, make([]byte, 8)); err != nil {
			return err
		}
	}
	for name, value := range map[string]uint64{
		"_kCFBooleanFalse":               fakeHandle,
		"_kCFBooleanTrue":                fakeHandle,
		"__xpc_type_dictionary":          xpcDictionaryType,
		"__xpc_type_error":               xpcDictionaryType + 1,
		"__xpc_error_connection_invalid": xpcDictionaryType + 2,
	} {
		var data [8]byte
		binary.LittleEndian.PutUint64(data[:], value)
		if _, err := s.addData(name, data[:]); err != nil {
			return err
		}
	}
	if _, err := s.addFunction("callback.complete", s.callbackComplete); err != nil {
		return err
	}
	return nil
}

func (s *shims) machMsgRPCFromKernel() error {
	message, err := s.argument(0)
	if err != nil {
		return err
	}
	sendSize, err := s.argument(1)
	if err != nil {
		return err
	}
	receiveSize, err := s.argument(2)
	if err != nil {
		return err
	}
	if sendSize == 0 || sendSize > 1<<20 || receiveSize > 1<<20 {
		return errors.New("kernel Mach RPC size is invalid")
	}
	request, err := s.engine.MemRead(message, sendSize)
	if err != nil {
		return fmt.Errorf("read kernel Mach RPC request: %w", err)
	}
	if s.machRPCHandler == nil {
		return errors.New("kernel Mach RPC handler is unavailable")
	}
	reply, err := s.machRPCHandler(request, int(receiveSize))
	if err != nil {
		return err
	}
	if len(reply) == 0 || len(reply) > int(receiveSize) {
		return errors.New("kernel Mach RPC reply is invalid")
	}
	if err := s.engine.MemWrite(message, reply); err != nil {
		return fmt.Errorf("write kernel Mach RPC reply: %w", err)
	}
	return s.setResult(0)
}

func (s *shims) machMsg() error {
	message, err := s.argument(0)
	if err != nil {
		return err
	}
	sendSize, err := s.argument(2)
	if err != nil {
		return err
	}
	if sendSize == 0 || sendSize > 1<<20 {
		return s.setResult(0)
	}
	reply, err := s.engine.MemRead(message, sendSize)
	if err != nil {
		return fmt.Errorf("read Mach message: %w", err)
	}
	s.machMessageReply = append([]byte(nil), reply...)
	return s.setResult(0)
}

func (s *shims) kqueue() error {
	return s.setResult(6)
}

func (s *shims) cfRunLoopRun() error {
	if !s.pauseRunLoop {
		return s.returnZero()
	}
	if err := s.engine.Stop(); err != nil {
		return fmt.Errorf("pause guest run loop: %w", err)
	}
	return nil
}

func (s *shims) cfMachPortCreateWithPort() error {
	callback, err := s.argument(2)
	if err != nil {
		return err
	}
	context, err := s.argument(3)
	if err != nil {
		return err
	}
	s.machPortCallback = callback
	s.machPortContext = context
	if context != 0 {
		s.machPortInfo, _ = s.readUint64(context + 8)
	}
	shouldFreeInfo, err := s.argument(4)
	if err == nil && shouldFreeInfo != 0 {
		if writeErr := s.engine.MemWrite(shouldFreeInfo, []byte{0}); writeErr != nil {
			return fmt.Errorf("initialize Mach port release flag: %w", writeErr)
		}
	}
	return s.setResult(fakeHandle)
}

func (s *shims) newXPCObject(data []byte) uint64 {
	s.xpcNextObject++
	s.xpcObjects[s.xpcNextObject] = &xpcObject{data: append([]byte(nil), data...), hasData: data != nil}
	return s.xpcNextObject
}

func (s *shims) xpcConnectionSendMessageWithReplySync() error {
	object := s.newXPCObject(s.xpcSyncReply)
	return s.setResult(object)
}

func (s *shims) xpcConnectionCreateMachService() error {
	return s.setResult(s.newXPCObject(nil))
}

func (s *shims) xpcConnectionSetEventHandler() error {
	block, err := s.argument(1)
	if err != nil {
		return err
	}
	copyAddress, err := s.allocate(64)
	if err != nil {
		return err
	}
	data, err := s.engine.MemRead(block, 64)
	if err != nil {
		return fmt.Errorf("copy XPC event handler: %w", err)
	}
	if err := s.engine.MemWrite(copyAddress, data); err != nil {
		return fmt.Errorf("store XPC event handler: %w", err)
	}
	s.xpcEventHandler = copyAddress
	return s.setResult(0)
}

func (s *shims) xpcDictionaryCreateEmpty() error {
	return s.setResult(s.newXPCObject(nil))
}

func (s *shims) xpcDictionaryCreateReply() error {
	return s.setResult(s.newXPCObject(nil))
}

func (s *shims) xpcDictionaryGetAuditToken() error {
	token, err := s.argument(1)
	if err != nil {
		return err
	}
	if token != 0 {
		value := make([]byte, 32)
		binary.LittleEndian.PutUint32(value[0:4], math.MaxUint32)
		binary.LittleEndian.PutUint32(value[20:24], 123)
		binary.LittleEndian.PutUint32(value[24:28], 100000)
		binary.LittleEndian.PutUint32(value[28:32], 1)
		if err := s.engine.MemWrite(token, value); err != nil {
			return fmt.Errorf("write XPC audit token: %w", err)
		}
	}
	return s.setResult(0)
}

func (s *shims) xpcDictionarySendReply() error {
	object, err := s.argument(0)
	if err != nil {
		return err
	}
	if value := s.xpcObjects[object]; value != nil {
		s.xpcReply = append(s.xpcReply[:0], value.data...)
	}
	s.xpcReplied = true
	return s.setResult(0)
}

func (s *shims) xpcGetType() error {
	object, err := s.argument(0)
	if err != nil {
		return err
	}
	if s.xpcObjects[object] != nil {
		return s.setResult(s.symbols["__xpc_type_dictionary"])
	}
	return s.setResult(0)
}

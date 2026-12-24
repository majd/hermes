package machine

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
)

const (
	fakeHandle   = uint64(math.MaxUint64)
	coreFPFile   = uint64(3)
	icxsPath     = "./../CoreFP.icxs"
	keySerial    = "IOPlatformSerialNumber"
	keyUUID      = "IOPlatformUUID"
	keyBoard     = "board-id"
	keyedMessage = "objectForKey:"
)

func (s *shims) registerPlatformServices() error {
	services := []struct {
		names   []string
		handler shimHandler
	}{
		{[]string{"_CFBundleGetMainBundle", "_CFDataGetBytePtr", "_CFDataGetLength", "_CFStringGetLength", "_CFStringGetMaximumSizeForEncoding", "_CFUUIDCreateString", "_IORegistryEntryFromPath", "_IORegistryEntrySearchCFProperty", "_IOServiceMatching", "_getenv", "_pthread_self"}, s.returnZero},
		{[]string{"_CFDictionaryGetValue", "_CFPropertyListCreateWithStream", "_CFReadStreamCreateWithFile", "_CFURLCreateFromFileSystemRepresentation", "_DADiskCopyDescription", "_DADiskCreateFromBSDName", "_DASessionCreate", "_IORegistryEntryCreateCFProperty"}, s.returnFakeHandle},
		{[]string{"_CFRelease", "_IOObjectRelease", "_close", "_close$UNIX2003", "_mach_msg_destroy", "_mig_dealloc_reply_port", "_mig_put_reply_port", "_pthread_mutex_lock", "_pthread_mutex_unlock", "_pthread_rwlock_init", "_pthread_rwlock_init$UNIX2003", "_pthread_rwlock_unlock", "_pthread_rwlock_unlock$UNIX2003", "_pthread_rwlock_wrlock", "_pthread_rwlock_wrlock$UNIX2003", "_voucher_mach_msg_set"}, s.returnZero},
		{[]string{"_CFStringCreateWithCString"}, s.cfStringCreate},
		{[]string{"_CFStringCreateWithCStringNoCopy"}, s.returnZero},
		{[]string{"_CFStringGetCString"}, s.cfStringGetCString},
		{[]string{"_CFStringGetCStringPtr"}, s.cfStringGetCStringPtr},
		{[]string{"_CFReadStreamOpen"}, s.returnOne},
		{[]string{"_CFReadStreamClose"}, s.returnZero},
		{[]string{"___chkstk_darwin", "____chkstk_darwin"}, s.returnUnchanged},
		{[]string{"_IOIteratorNext"}, s.ioIteratorNext},
		{[]string{"_IORegistryEntryGetParentEntry"}, s.ioRegistryEntryGetParentEntry},
		{[]string{"_IOServiceGetMatchingServices"}, s.ioServiceGetMatchingServices},
		{[]string{"_IOServiceGetMatchingService"}, s.returnUint32Max},
		{[]string{"_OSAtomicCompareAndSwap32Barrier"}, s.compareAndSwap32},
		{[]string{"___error"}, s.errorPointer},
		{[]string{"_abort", "___stack_chk_fail", "dyld_stub_binder"}, s.abort},
		{[]string{"_arc4random"}, s.arc4random},
		{[]string{"_basename"}, s.basename},
		{[]string{"_bootstrap_look_up"}, s.bootstrapLookUp},
		{[]string{"_dispatch_once"}, s.dispatchOnce},
		{[]string{"_dlopen"}, s.dlopen},
		{[]string{"_dlsym"}, s.dlsym},
		{[]string{"_fcntl", "_fcntl$UNIX2003", "_lstat$INODE64", "_statfs", "_statfs$INODE64"}, s.returnMinusOne},
		{[]string{"_gettimeofday"}, s.gettimeofday},
		{[]string{"_mach_msg"}, s.machMsg},
		{[]string{"_mig_get_reply_port"}, s.migGetReplyPort},
		{[]string{"_objc_msgSend"}, s.objcMsgSend},
		{[]string{"_open", "_open$UNIX2003"}, s.open},
		{[]string{"_pthread_once"}, s.pthreadOnce},
		{[]string{"_read", "_read$UNIX2003"}, s.read},
		{[]string{"_sysctl"}, s.returnMinusOne},
		{[]string{"_sysctlbyname"}, s.sysctlbyname},
		{[]string{"_sysconf"}, s.sysconf},
		{[]string{"_sscanf"}, s.returnZero},
	}
	for _, service := range services {
		if err := s.addAliases(service.names, service.handler); err != nil {
			return err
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
		"_kCFAllocatorDefault",
		"_kCFAllocatorNull",
		"_kDADiskDescriptionVolumeUUIDKey",
		"_kIOMasterPortDefault",
	} {
		if _, err := s.addData(name, make([]byte, 8)); err != nil {
			return err
		}
	}
	if _, err := s.addFunction("callback.complete", s.callbackComplete); err != nil {
		return err
	}
	return nil
}

func (s *shims) returnZero() error {
	return s.setResult(0)
}

func (s *shims) returnOne() error { return s.setResult(1) }

func (s *shims) returnUnchanged() error {
	return nil
}

func (s *shims) returnFakeHandle() error {
	return s.setResult(fakeHandle)
}

func (s *shims) returnUint32Max() error {
	return s.setResult(math.MaxUint32)
}

func (s *shims) returnMinusOne() error {
	return s.setResult(math.MaxUint64)
}

func (s *shims) cfStringCreate() error {
	address, err := s.argument(1)
	if err != nil {
		return err
	}
	value, err := s.readCString(address)
	if err != nil {
		return err
	}
	switch value {
	case keySerial, keyUUID, keyBoard:
		return s.setResult(fakeHandle)
	default:
		return s.setResult(0)
	}
}

func (s *shims) cfStringGetCString() error {
	buffer, err := s.argument(1)
	if err != nil {
		return err
	}
	capacity, err := s.argument(2)
	if err != nil {
		return err
	}
	if buffer == 0 || capacity == 0 {
		return s.setResult(0)
	}
	if err := s.engine.MemWrite(buffer, []byte{0}); err != nil {
		return fmt.Errorf("terminate guest string buffer: %w", err)
	}
	return s.setResult(1)
}

func (s *shims) cfStringGetCStringPtr() error {
	address, err := s.addData("guest.product-version", append([]byte(s.productVersion), 0))
	if err != nil {
		return err
	}
	return s.setResult(address)
}

func (s *shims) ioIteratorNext() error {
	s.iterator++
	return s.setResult(uint64(s.iterator % 2))
}

func (s *shims) ioRegistryEntryGetParentEntry() error {
	parent, err := s.argument(2)
	if err != nil {
		return err
	}
	if parent == 0 {
		return errors.New("parent registry entry output is null")
	}
	if err := s.writeUint32(parent, math.MaxUint32); err != nil {
		return err
	}
	return s.setResult(0)
}

func (s *shims) ioServiceGetMatchingServices() error {
	iterator, err := s.argument(2)
	if err != nil {
		return err
	}
	if iterator == 0 {
		return errors.New("matching services iterator output is null")
	}
	s.iterator = 0
	if err := s.writeUint32(iterator, math.MaxUint32); err != nil {
		return err
	}
	return s.setResult(0)
}

func (s *shims) compareAndSwap32() error {
	oldValue, err := s.argument(0)
	if err != nil {
		return err
	}
	newValue, err := s.argument(1)
	if err != nil {
		return err
	}
	address, err := s.argument(2)
	if err != nil {
		return err
	}
	current, err := s.readUint32(address)
	if err != nil {
		return err
	}
	if current != uint32(oldValue) {
		return s.setResult(0)
	}
	if err := s.writeUint32(address, uint32(newValue)); err != nil {
		return err
	}
	return s.setResult(1)
}

func (s *shims) errorPointer() error {
	return s.setResult(s.errno)
}

func (s *shims) abort() error {
	return errors.New("guest aborted")
}

func (s *shims) arc4random() error {
	var value [4]byte
	if _, err := rand.Read(value[:]); err != nil {
		return fmt.Errorf("generate guest random value: %w", err)
	}
	return s.setResult(uint64(binary.LittleEndian.Uint32(value[:])))
}

func (s *shims) basename() error {
	address, err := s.argument(0)
	if err != nil {
		return err
	}
	value, err := s.readCString(address)
	if err != nil {
		return err
	}
	value = strings.TrimRight(value, "/")
	if index := strings.LastIndexByte(value, '/'); index >= 0 {
		address += uint64(index + 1)
	}
	return s.setResult(address)
}

func (s *shims) bootstrapLookUp() error {
	service, err := s.argument(2)
	if err != nil {
		return err
	}
	if service != 0 {
		port := uint32(0)
		status := uint64(5)
		if s.machTransport != nil {
			port = 1
			status = 0
		}
		if err := s.writeUint32(service, port); err != nil {
			return err
		}
		return s.setResult(status)
	}
	return s.setResult(5) // KERN_FAILURE
}

func (s *shims) migGetReplyPort() error { return s.setResult(2) }

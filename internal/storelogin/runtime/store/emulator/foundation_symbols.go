package emulator

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"time"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *Runtime) symbolGroup11(name string) {
	switch name {
	case "objc_opt_isKindOfClass":
		object, target := r.objects[r.arg(0)], r.classNames[r.arg(1)]
		if object == nil {
			r.set(0)
			return
		}
		r.set(boolValue(r.kindOf(object.Class, target)))
	case "objc_opt_respondsToSelector":
		r.set(boolValue(r.responds(r.arg(0), r.cstring(r.arg(1)))))
	case "objc_msgSend":
		r.message(r.arg(0), r.cstring(r.arg(1)), false)
	case "objc_msgSendSuper2":
		super := r.arg(0)
		receiver := r.read64(super)
		class := r.classNames[r.read64(super+8)]
		selector := r.cstring(r.arg(1))
		_, meta := r.classNames[receiver]
		if c := r.classes[class]; c != nil {
			if entry := r.lookup(c.Super, selector, meta); entry != 0 {
				r.jump(entry, receiver, selector)
				return
			}
		}
		r.message(receiver, selector, true)
	case "CFBundleGetMainBundle":
		r.set(r.bundle())
	case "CFBundleGetInfoDictionary":
		r.set(r.bundleInfo())
	case "CFBundleGetValueForInfoDictionaryKey":
		info := r.objects[r.bundleInfo()].Value.(map[string]uint64)
		r.set(info[r.String(r.arg(1))])
	case "CFBundleCopyExecutableURL":
		r.set(r.New("NSURL", "file:///hermes"))
	}
}
func (r *Runtime) symbolGroup12(name string) {
	switch name {
	case "getprogname":
		v := []byte("hermes\x00")
		ptr := r.alloc(uint64(len(v)))
		_ = r.MemWrite(ptr, v)
		r.set(ptr)
	case "getpid", "_getpid":
		r.set(123)
	case "CFGetTypeID":
		obj := r.objects[r.arg(0)]
		if obj == nil {
			panic("CFGetTypeID of unknown object")
		}
		switch obj.Value.(type) {
		case bool:
			r.set(4)
		case []byte:
			r.set(1)
		case string:
			r.set(2)
		default:
			r.set(3)
		}
	case "CFBooleanGetTypeID":
		r.set(4)
	case "CFBooleanGetValue":
		r.set(boolValue(r.objects[r.arg(0)].Value.(bool)))
	case "CFDataGetTypeID":
		r.set(1)
	case "CFStringGetTypeID":
		r.set(2)
	case "IOMasterPort":
		r.write32(r.arg(1), 1)
		r.set(0)
	}
}
func (r *Runtime) symbolGroup13(name string) {
	switch name {
	case "IOServiceMatching":
		r.set(r.New("NSDictionary", map[string]uint64{"IOProviderClass": r.New("NSString", r.cstring(r.arg(0)))}))
	case "IOBSDNameMatching":
		r.set(r.New("NSDictionary", map[string]uint64{"IOBSDName": r.New("NSString", r.cstring(r.arg(2)))}))
	case "IOServiceGetMatchingService":
		r.set(0)
	case "IOServiceGetMatchingServices":
		r.write32(r.arg(2), 1)
		r.set(0)
	case "IOIteratorNext":
		r.set(1)
	case "IORegistryEntryGetParentEntry":
		r.write32(r.arg(2), 2)
		r.set(0)
	case "IORegistryEntryCreateCFProperty", "IORegistryEntrySearchCFProperty":
		if r.arg(0) == 0 {
			r.set(0)
			return
		}
		keyIndex := 1
		if name == "IORegistryEntrySearchCFProperty" {
			keyIndex = 2
		}
		key := r.String(r.arg(keyIndex))
		switch key {
		case "IOBuiltin", "IOPrimaryInterface":
			r.set(r.New("NSNumber", true))
		case "IOMACAddress":
			r.set(r.New("NSData", append([]byte(nil), r.hardwareID...)))
		default:
			panic("unsupported IOKit property " + key)
		}
	case "IOObjectRelease", "CFRelease":
		r.set(0)
	}
}
func (r *Runtime) symbolGroup14(name string) {
	switch name {
	case "CFDataGetLength":
		r.set(uint64(len(r.objects[r.arg(0)].Value.([]byte))))
	case "CFDataGetBytePtr":
		data := r.objects[r.arg(0)].Value.([]byte)
		ptr := r.alloc(uint64(len(data)))
		_ = r.MemWrite(ptr, data)
		r.set(ptr)
	case "CFDataGetBytes":
		data := r.objects[r.arg(0)].Value.([]byte)
		start, length, dst := r.arg(1), r.arg(2), r.arg(3)
		_ = r.MemWrite(dst, data[start:start+length])
		r.set(0)
	case "CFUUIDCreate":
		data := make([]byte, 16)
		if _, err := rand.Read(data); err != nil {
			panic(err)
		}
		data[6] = (data[6] & 15) | 64
		data[8] = (data[8] & 63) | 128
		r.set(r.New("HostUUID", data))
	case "CFUUIDGetUUIDBytes":
		data := r.objects[r.arg(0)].Value.([]byte)
		r.set(binary.LittleEndian.Uint64(data))
		_ = r.engine.RegWrite(unicorn.RegX1, binary.LittleEndian.Uint64(data[8:]))
	case "NSClassFromString":
		r.set(r.ClassAddress(r.String(r.arg(0))))
	case "class_getMethodImplementation":
		r.set(r.lookup(r.classNames[r.arg(0)], r.cstring(r.arg(1)), false))
	case "sel_getName":
		return
	}
}
func (r *Runtime) symbolGroup15(name string) {
	switch name {
	case "objc_getClass":
		r.set(r.ClassAddress(r.cstring(r.arg(0))))
	case "NSStringFromClass":
		if r.arg(0) == 0 {
			r.set(0)
		} else {
			r.set(r.New("NSString", r.classNames[r.arg(0)]))
		}
	case "NSSelectorFromString":
		r.set(r.selector(r.String(r.arg(0))))
	case "NSStringFromSelector":
		r.set(r.New("NSString", r.cstring(r.arg(0))))
	case "SecTaskCreateFromSelf":
		r.set(r.New("HostSecurityTask", nil))
	case "SecTaskCopyValueForEntitlement":
		if out := r.arg(2); out != 0 {
			r.write64(out, 0)
		}
		r.set(0)
	case "dispatch_time":
		base := r.arg(0)
		if base == 0 {
			base = uint64(time.Now().UnixNano())
		}
		r.set(base + r.arg(1))
	case "dispatch_after":
		deadline, block := r.arg(0), r.arg(2)
		r.copyBlock(block, func(copied uint64) { r.timers = append(r.timers, timer{at: deadline, block: copied}); r.set(0) })
	}
}
func (r *Runtime) symbolGroup16(name string) {
	switch name {
	case "dispatch_assert_queue":
		if !r.queueIsWithin(r.currentQueue, r.arg(0)) {
			panic(fmt.Sprintf("dispatch queue mismatch: running %#x expected %#x", r.currentQueue, r.arg(0)))
		}
	case "dispatch_sync":
		previous := r.currentQueue
		r.currentQueue = r.arg(0)
		r.callback(r.arg(1), nil, func() { r.currentQueue = previous; r.set(0) })
	case "dispatch_sync_f":
		previous := r.currentQueue
		r.currentQueue = r.arg(0)
		r.callbackFunction(r.arg(2), []uint64{r.arg(1)}, func() { r.currentQueue = previous; r.set(0) })
	case "dispatch_block_create":
		r.copyBlock(r.arg(1), func(block uint64) { r.set(block) })
	case "dispatch_async":
		queue := r.arg(0)
		r.copyBlock(r.arg(1), func(block uint64) { r.queuePending(block, queue); r.set(0) })
	case "dispatch_suspend":
		r.objects[r.arg(0)].Properties["suspendCount"]++
	case "dispatch_resume":
		q := r.objects[r.arg(0)]
		if q.Properties["suspendCount"] == 0 {
			panic("resuming active dispatch queue")
		}
		q.Properties["suspendCount"]--
	case "dispatch_retain", "dispatch_release":
		return
	}
}
func (r *Runtime) symbolGroup17(name string) {
	switch name {
	case "dispatch_semaphore_create":
		r.set(r.New("HostSemaphore", int64(r.arg(0))))
	case "dispatch_semaphore_signal":
		obj := r.objects[r.arg(0)]
		obj.Value = obj.Value.(int64) + 1
		r.set(0)
	case "dispatch_semaphore_wait":
		semaphore := r.objects[r.arg(0)]
		switch {
		case semaphore.Value.(int64) > 0:
			semaphore.Value = semaphore.Value.(int64) - 1
			r.set(0)
		case len(r.pending) > 0:
			block := r.nextPending()
			if block == 0 {
				panic("all pending queues are suspended")
			}
			r.pendingCallback(block, func() {
				if semaphore.Value.(int64) == 0 {
					panic("guest semaphore remains unsignaled")
				}
				semaphore.Value = semaphore.Value.(int64) - 1
				r.set(0)
			})
		default:
			panic("guest waits on an unavailable host service")
		}
	case "Block_copy", "objc_retainBlock":
		r.copyBlock(r.arg(0), func(value uint64) { r.set(value) })
	case "Block_release", "Block_object_dispose":
		return
	}
}
func (r *Runtime) symbolGroup18(name string) {
	switch name {
	case "Block_object_assign":
		destination, value, flags := r.arg(0), r.arg(1), r.arg(2)
		switch {
		case flags&0xf == 7:
			r.copyBlock(value, func(copied uint64) { r.write64(destination, copied) })
		case flags&8 != 0:
			r.copyByref(value, func(copied uint64) { r.write64(destination, copied) })
		default:
			r.write64(destination, value)
		}
	case "dispatch_once":
		predicate, block := r.arg(0), r.arg(1)
		if r.read64(predicate) != 0 {
			r.set(0)
			return
		}
		r.write64(predicate, ^uint64(0))
		r.pendingCallback(block, func() { r.set(0) })
	case "swift_once":
		predicate, function, context := r.arg(0), r.arg(1), r.arg(2)
		if r.read64(predicate) != 0 {
			r.set(0)
			return
		}
		r.write64(predicate, ^uint64(0))
		r.callbackFunction(function, []uint64{context}, func() { r.set(0) })
	case "dispatch_once_f":
		predicate, context, function := r.arg(0), r.arg(1), r.arg(2)
		if r.read64(predicate) != 0 {
			r.set(0)
			return
		}
		r.write64(predicate, ^uint64(0))
		r.callbackFunction(function, []uint64{context}, func() { r.set(0) })
	}
}

package profilegen

import (
	"fmt"
)

func (v *bootstrapVM) hostGroup1(name string) bool {
	switch name {

	case "os_log_create":
		v.set(0, v.alloc(16))
	case "os_log_type_enabled", "os_signpost_enabled":
		v.set(0, 0)
	case "_os_log_impl", "_os_log_error_impl", "_os_log_fault_impl":
		return true
	case "csops":
		if v.arg(1) != 0 || v.arg(3) != 4 {
			panic("unsupported bootstrap code-signing query")
		}
		v.write(v.arg(2), make([]byte, 4))
		v.set(0, 0)
	case "getpid":
		v.set(0, 1)
	case "getuid", "geteuid", "getgid", "getegid", "getppid":
		v.set(0, 0)
	case "dyld_program_sdk_at_least", "dyld_program_minos_at_least":
		requested := v.arg(0)
		platform, version := uint32(requested), uint32(requested>>32)
		ok := platform == 1 && version <= 0x1b0001 || platform == ^uint32(0) && version>>16 <= 2026
		v.set(0, 0)
		if ok {
			v.set(0, 1)
		}
	}
	return true
}
func (v *bootstrapVM) hostGroup2(name string) bool {
	switch name {

	case "objc_readClassPair", "_objc_realizeClassFromSwift":
		return true
	case "objc_registerClassPair":
		return true
	case "objc_msgSend":
		receiver, selector := v.arg(0), v.string(v.arg(1))
		if receiver == 0 {
			v.set(0, 0)
			return true
		}
		switch selector {
		case "class":
			if _, ok := v.source.classes[receiver]; ok {
				v.set(0, receiver)
			} else {
				v.set(0, v.u64(receiver))
			}
		default:
			panic(fmt.Sprintf("unhandled bootstrap ObjC message %s to %#x", selector, receiver))
		}
	case "objc_opt_self", "objc_retain", "objc_autorelease":
		return true
	case "objc_release":
		return true
	case "objc_opt_class":
		receiver := v.arg(0)
		if receiver != 0 {
			if _, ok := v.source.classes[receiver]; ok {
				v.set(0, receiver)
			} else {
				v.set(0, v.u64(receiver))
			}
		}
	}
	return true
}
func (v *bootstrapVM) hostGroup3(name string) bool {
	switch name {

	case "_os_feature_enabled_simple_impl":
		v.set(0, 0)
	case "dlopen":
		name := v.string(v.arg(0))
		if f := v.source.images[name]; f != nil {
			v.set(0, f.GetBaseAddress())
		} else {
			v.set(0, 0)
		}
	case "dlsym":
		v.set(0, v.source.exports["_"+v.string(v.arg(1))])
	case "dlerror":
		v.set(0, 0)
	case "objc_getClass", "objc_lookUpClass":
		name := className(v.string(v.arg(0)))
		v.set(0, 0)
		for _, c := range v.source.classes {
			if c.Name == name {
				v.set(0, c.Address)
				break
			}
		}
	case "class_getName":
		class := v.arg(0)
		if c := v.source.classes[class]; c != nil {
			v.set(0, v.cstring(c.Name))
		} else {
			v.set(0, v.cstring("nil"))
		}
	case "class_getSuperclass":
		v.set(0, v.u64(v.arg(0)+8))
	}
	return true
}
func (v *bootstrapVM) hostGroup4(name string) bool {
	switch name {

	case "class_getInstanceSize":
		if c := v.source.classes[v.arg(0)]; c != nil {
			v.set(0, c.Size)
		} else {
			panic("unknown ObjC class size")
		}
	case "object_getClass":
		if v.arg(0) != 0 {
			v.set(0, v.u64(v.arg(0)))
		}
	case "thread_chkstk_darwin", "___chkstk_darwin", "__chkstk_darwin":
		return true
	case "__cxa_guard_acquire":
		guard := v.u64(v.arg(0))
		switch {
		case guard&255 != 0:
			v.set(0, 0)
		case guard&0xff00 != 0:
			panic("recursive C++ static initialization")
		default:
			v.put(v.arg(0), 0x100)
			v.set(0, 1)
		}
	case "__cxa_guard_release":
		v.put(v.arg(0), 1)
	case "__cxa_guard_abort":
		v.put(v.arg(0), 0)
	case "pthread_mach_thread_np":
		v.set(0, 1)
	}
	return true
}

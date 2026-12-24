package emulator

import (
	"crypto/sha512"
	"fmt"

	"github.com/majd/hermes/internal/sap/unicorn"
)

var symbolHandlers = map[string]func(*Runtime, string){"AMSError": (*Runtime).
	// AMSAccountAuthenticationPlugin uses this factory when Apple returns a
	// server dialog and native presentation is disabled. Preserve the error
	// as an NSError so the framework can finish the request and the caller can
	// inspect the original response instead of aborting the guest.
	symbolGroup1,

	"xpc_get_type": (*Runtime).symbolGroup1,

	"CC_SHA512": (*Runtime).symbolGroup2,

	"strftime": (*Runtime).symbolGroup3,

	"strptime": (*Runtime).symbolGroup4,

	"timegm": (*Runtime).symbolGroup4,

	"CFURLResponseCopyPeerAddress": (*Runtime).
		// The portable response exposes no CFNetwork peer-address metadata.
		symbolGroup4,

	"res_9_ndestroy": (*Runtime).symbolGroup4,

	// No native resolver state was created by the failed res_9_ninit.

	"res_9_ninit": (*Runtime).
		// CFNetwork DNS diagnostics are unavailable; the Go transport owns DNS.
		symbolGroup5,

	"CRIsAutoSubmitEnabled": (*Runtime).
		// The isolated runtime does not opt into diagnostics submission.
		symbolGroup5,

	"NSUserName": (*Runtime).symbolGroup5, "NSFullUserName": (*Runtime).symbolGroup5,

	"NSTemporaryDirectory": (*Runtime).symbolGroup5,

	"CPSharedResourcesDirectory": (*Runtime).symbolGroup5, "NSHomeDirectory": (*Runtime).symbolGroup5,

	"getuid": (*Runtime).symbolGroup5, "geteuid": (*Runtime).symbolGroup5,

	"getgid": (*Runtime).symbolGroup5, "getegid": (*Runtime).symbolGroup5,

	"NSSearchPathForDirectoriesInDomains": (*Runtime).symbolGroup5,

	"MGCopyAnswerWithError": (*Runtime).symbolGroup6, "MGCopyAnswer": (*Runtime).symbolGroup6,

	"time": (*Runtime).symbolGroup6,

	"localtime": (*Runtime).symbolGroup7, "localtime_r": (*Runtime).symbolGroup7, "gmtime_r": (*Runtime).symbolGroup7,

	"objc_getAssociatedObject": (*Runtime).symbolGroup7,

	"objc_setAssociatedObject": (*Runtime).symbolGroup7,

	"CFPreferencesGetAppIntegerValue": (*Runtime).symbolGroup8,

	"CFPreferencesGetAppBooleanValue": (*Runtime).symbolGroup8,

	"CFPreferencesAppSynchronize": (*Runtime).symbolGroup8, "CFPreferencesSynchronize": (*Runtime).symbolGroup8,

	"CFPreferencesCopyAppValue": (*Runtime).symbolGroup9, "CFPreferencesCopyValue": (*Runtime).symbolGroup9,

	"CFPreferencesSetAppValue": (*Runtime).symbolGroup9, "CFPreferencesSetValue": (*Runtime).symbolGroup9,

	"objc_opt_self": (*Runtime).symbolGroup9, "objc_unsafeClaimAutoreleasedReturnValue": (*Runtime).symbolGroup9, "objc_retain": (*Runtime).symbolGroup9, "objc_retainAutoreleasedReturnValue": (*Runtime).symbolGroup9, "objc_claimAutoreleasedReturnValue": (*Runtime).symbolGroup9, "objc_autoreleaseReturnValue": (*Runtime).symbolGroup9, "objc_autorelease": (*Runtime).symbolGroup9, "objc_retainAutoreleaseReturnValue": (*Runtime).symbolGroup9, "objc_retainAutorelease": (*Runtime).symbolGroup9,

	"objc_release": (*Runtime).symbolGroup9, "objc_autoreleasePoolPop": (*Runtime).symbolGroup9,

	"objc_autoreleasePoolPush": (*Runtime).symbolGroup9,

	"objc_getProperty": (*Runtime).symbolGroup9,

	"objc_setProperty_nonatomic": (*Runtime).symbolGroup9, "objc_setProperty_atomic": (*Runtime).symbolGroup9,

	"objc_setProperty_nonatomic_copy": (*Runtime).symbolGroup9, "objc_setProperty_atomic_copy": (*Runtime).symbolGroup9,

	"objc_storeStrong": (*Runtime).symbolGroup10, "objc_storeWeak": (*Runtime).symbolGroup10, "objc_initWeak": (*Runtime).symbolGroup10,

	"objc_copyWeak": (*Runtime).symbolGroup10,

	"objc_moveWeak": (*Runtime).symbolGroup10,

	"objc_loadWeakRetained": (*Runtime).symbolGroup10, "objc_loadWeak": (*Runtime).symbolGroup10,

	"objc_destroyWeak": (*Runtime).symbolGroup10,

	"objc_alloc": (*Runtime).symbolGroup10, "objc_allocWithZone": (*Runtime).symbolGroup10, "objc_alloc_init": (*Runtime).symbolGroup10, "objc_opt_new": (*Runtime).symbolGroup10,

	"objc_opt_class": (*Runtime).symbolGroup10,

	"objc_opt_isKindOfClass": (*Runtime).symbolGroup11,

	"objc_opt_respondsToSelector": (*Runtime).symbolGroup11,

	"objc_msgSend": (*Runtime).symbolGroup11,

	"objc_msgSendSuper2": (*Runtime).symbolGroup11,

	"CFBundleGetMainBundle": (*Runtime).symbolGroup11,

	"CFBundleGetInfoDictionary": (*Runtime).symbolGroup11,

	"CFBundleGetValueForInfoDictionaryKey": (*Runtime).symbolGroup11,

	"CFBundleCopyExecutableURL": (*Runtime).symbolGroup11,

	"getprogname": (*Runtime).symbolGroup12,

	"getpid": (*Runtime).symbolGroup12, "_getpid": (*Runtime).symbolGroup12,

	"CFGetTypeID": (*Runtime).symbolGroup12,

	"CFBooleanGetTypeID": (*Runtime).symbolGroup12,

	"CFBooleanGetValue": (*Runtime).symbolGroup12,

	"CFDataGetTypeID": (*Runtime).symbolGroup12,

	"CFStringGetTypeID": (*Runtime).symbolGroup12,

	"IOMasterPort": (*Runtime).symbolGroup12,

	"IOServiceMatching": (*Runtime).symbolGroup13,

	"IOBSDNameMatching": (*Runtime).symbolGroup13,

	"IOServiceGetMatchingService": (*Runtime).
		// The virtual device exposes no platform expert/serial service.
		symbolGroup13,

	"IOServiceGetMatchingServices": (*Runtime).symbolGroup13,

	"IOIteratorNext": (*Runtime).symbolGroup13,

	"IORegistryEntryGetParentEntry": (*Runtime).symbolGroup13,

	"IORegistryEntryCreateCFProperty": (*Runtime).symbolGroup13, "IORegistryEntrySearchCFProperty": (*Runtime).symbolGroup13,

	"IOObjectRelease": (*Runtime).symbolGroup13, "CFRelease": (*Runtime).symbolGroup13,

	"CFDataGetLength": (*Runtime).symbolGroup14,

	"CFDataGetBytePtr": (*Runtime).symbolGroup14,

	"CFDataGetBytes": (*Runtime).symbolGroup14,

	"CFUUIDCreate": (*Runtime).symbolGroup14,

	"CFUUIDGetUUIDBytes": (*Runtime).symbolGroup14,

	"NSClassFromString": (*Runtime).symbolGroup14,

	"class_getMethodImplementation": (*Runtime).symbolGroup14,

	"sel_getName": (*Runtime).symbolGroup14,

	"objc_getClass": (*Runtime).symbolGroup15,

	"NSStringFromClass": (*Runtime).symbolGroup15,

	"NSSelectorFromString": (*Runtime).symbolGroup15,

	"NSStringFromSelector": (*Runtime).symbolGroup15,

	"SecTaskCreateFromSelf": (*Runtime).symbolGroup15,

	"SecTaskCopyValueForEntitlement": (*Runtime).symbolGroup15,

	"dispatch_time": (*Runtime).symbolGroup15,

	"dispatch_after": (*Runtime).symbolGroup15,

	"dispatch_assert_queue": (*Runtime).symbolGroup16,

	"dispatch_sync": (*Runtime).symbolGroup16,

	"dispatch_sync_f": (*Runtime).symbolGroup16,

	"dispatch_block_create": (*Runtime).symbolGroup16,

	"dispatch_async": (*Runtime).symbolGroup16,

	"dispatch_suspend": (*Runtime).symbolGroup16,

	"dispatch_resume": (*Runtime).symbolGroup16,

	"dispatch_retain": (*Runtime).symbolGroup16, "dispatch_release": (*Runtime).symbolGroup16,

	"dispatch_semaphore_create": (*Runtime).symbolGroup17,

	"dispatch_semaphore_signal": (*Runtime).symbolGroup17,

	"dispatch_semaphore_wait": (*Runtime).symbolGroup17,

	"Block_copy": (*Runtime).symbolGroup17, "objc_retainBlock": (*Runtime).symbolGroup17,

	"Block_release": (*Runtime).symbolGroup17, "Block_object_dispose": (*Runtime).symbolGroup17,

	"Block_object_assign": (*Runtime).symbolGroup18,

	"dispatch_once": (*Runtime).symbolGroup18,

	"swift_once": (*Runtime).symbolGroup18,

	"dispatch_once_f": (*Runtime).symbolGroup18,

	"dispatch_queue_attr_make_with_autorelease_frequency": (*Runtime).symbolGroup19, "dispatch_queue_attr_make_with_qos_class": (*Runtime).symbolGroup19,

	"dispatch_queue_create_with_target": (*Runtime).symbolGroup19,

	"dispatch_set_target_queue": (*Runtime).symbolGroup19,

	"dispatch_queue_create": (*Runtime).symbolGroup19, "dispatch_get_global_queue": (*Runtime).symbolGroup19, "dispatch_get_main_queue": (*Runtime).symbolGroup19,

	"os_unfair_lock_assert_not_owner": (*Runtime).symbolGroup19, "objc_sync_enter": (*Runtime).symbolGroup19, "objc_sync_exit": (*Runtime).symbolGroup19, "os_unfair_lock_lock_with_options": (*Runtime).symbolGroup19, "os_unfair_lock_lock": (*Runtime).symbolGroup19, "os_unfair_lock_unlock": (*Runtime).symbolGroup19, "os_unfair_lock_assert_owner": (*Runtime).symbolGroup19, "os_unfair_recursive_lock_lock_with_options": (*Runtime).symbolGroup19, "os_unfair_recursive_lock_unlock": (*Runtime).symbolGroup19,

	"os_feature_enabled_impl": (*Runtime).symbolGroup19,

	"os_log_create": (*Runtime).symbolGroup19,

	"os_signpost_enabled": (*Runtime).symbolGroup19, "os_log_type_enabled": (*Runtime).symbolGroup19, "os_variant_has_internal_content": (*Runtime).symbolGroup19,

	"malloc_size": (*Runtime).symbolGroup20,

	"malloc": (*Runtime).symbolGroup20, "calloc": (*Runtime).symbolGroup20, "malloc_type_malloc": (*Runtime).symbolGroup20, "malloc_type_calloc": (*Runtime).symbolGroup20,

	"chkstk_darwin": (*Runtime).symbolGroup20, "free": (*Runtime).symbolGroup20,

	"platform_memmove": (*Runtime).symbolGroup20, "platform_memcpy": (*Runtime).symbolGroup20, "memcpy": (*Runtime).symbolGroup20, "memmove": (*Runtime).symbolGroup20, "memcpy_chk": (*Runtime).symbolGroup20, "memmove_chk": (*Runtime).symbolGroup20,

	"memset": (*Runtime).symbolGroup21, "memset_chk": (*Runtime).symbolGroup21,

	"strlen": (*Runtime).symbolGroup21}

func (r *Runtime) symbol(name string) {
	if r.compressionSymbol(name) {
		return
	}
	if handler := symbolHandlers[name]; handler != nil {
		handler(r, name)
		return
	}
	if r.swiftSymbol(name) {
		return
	}
	lr, _ := r.engine.RegRead(unicorn.RegLR)
	panic(fmt.Sprintf("unsupported import %s lr=%#x", name, lr))
}
func (r *Runtime) symbolGroup1(name string) {
	switch name {
	case "AMSError":
		info := map[string]uint64{}
		if description := r.arg(1); description != 0 {
			info["NSLocalizedDescription"] = description
		}
		if reason := r.arg(2); reason != 0 {
			info["NSLocalizedFailureReason"] = reason
		}
		if underlying := r.arg(3); underlying != 0 {
			info["NSUnderlyingError"] = underlying
		}
		r.set(r.New("NSError", map[string]uint64{
			"domain":   r.New("NSString", "AMSErrorDomain"),
			"code":     r.New("NSNumber", int64(r.arg(0))),
			"userInfo": r.New("NSDictionary", info),
		}))
	case "xpc_get_type":
		object := r.objects[r.arg(0)]
		if object != nil && object.Class == "HostXPCDictionary" {
			r.set(r.profile.Symbols["__xpc_type_dictionary"])
		} else {
			r.set(0)
		}
	}
}
func (r *Runtime) symbolGroup2(name string) {
	if name == "CC_SHA512" {
		length := uint64(uint32(r.arg(1)))
		if length > heapSize {
			panic("SHA-512 input exceeds runtime budget")
		}
		data, err := r.engine.MemRead(r.arg(0), length)
		if err != nil {
			panic(err)
		}
		digest := sha512.Sum512(data)
		output := r.arg(2)
		if output == 0 {
			output = r.alloc(sha512.Size)
		}
		if err = r.MemWrite(output, digest[:]); err != nil {
			panic(err)
		}
		r.set(output)
	}
}

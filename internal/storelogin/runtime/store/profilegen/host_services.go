package profilegen

var hostHandlers = map[string]func(*bootstrapVM, string) bool{"os_log_create": (*bootstrapVM).hostGroup1,

	"os_log_type_enabled": (*bootstrapVM).hostGroup1, "os_signpost_enabled": (*bootstrapVM).hostGroup1,

	"_os_log_impl": (*bootstrapVM).hostGroup1, "_os_log_error_impl": (*bootstrapVM).hostGroup1, "_os_log_fault_impl": (*bootstrapVM).hostGroup1,

	"csops": (*bootstrapVM).hostGroup1,

	"getpid": (*bootstrapVM).hostGroup1,

	"getuid": (*bootstrapVM).hostGroup1, "geteuid": (*bootstrapVM).hostGroup1, "getgid": (*bootstrapVM).hostGroup1, "getegid": (*bootstrapVM).hostGroup1, "getppid": (*bootstrapVM).hostGroup1,

	"dyld_program_sdk_at_least": (*bootstrapVM).hostGroup1, "dyld_program_minos_at_least": (*bootstrapVM).hostGroup1,

	"objc_readClassPair": (*bootstrapVM).hostGroup2, "_objc_realizeClassFromSwift": (*bootstrapVM).hostGroup2,

	"objc_registerClassPair": (*bootstrapVM).hostGroup2,

	"objc_msgSend": (*bootstrapVM).hostGroup2,

	"objc_opt_self": (*bootstrapVM).hostGroup2, "objc_retain": (*bootstrapVM).hostGroup2, "objc_autorelease": (*bootstrapVM).hostGroup2,

	"objc_release": (*bootstrapVM).hostGroup2,

	"objc_opt_class": (*bootstrapVM).hostGroup2,

	"_os_feature_enabled_simple_impl": (*bootstrapVM).hostGroup3,

	"dlopen": (*bootstrapVM).hostGroup3,

	"dlsym": (*bootstrapVM).hostGroup3,

	"dlerror": (*bootstrapVM).hostGroup3,

	"objc_getClass": (*bootstrapVM).hostGroup3, "objc_lookUpClass": (*bootstrapVM).hostGroup3,

	"class_getName": (*bootstrapVM).hostGroup3,

	"class_getSuperclass": (*bootstrapVM).hostGroup3,

	"class_getInstanceSize": (*bootstrapVM).hostGroup4,

	"object_getClass": (*bootstrapVM).hostGroup4,

	"thread_chkstk_darwin": (*bootstrapVM).hostGroup4, "___chkstk_darwin": (*bootstrapVM).hostGroup4, "__chkstk_darwin": (*bootstrapVM).hostGroup4,

	"__cxa_guard_acquire": (*bootstrapVM).hostGroup4,

	"__cxa_guard_release": (*bootstrapVM).hostGroup4,

	"__cxa_guard_abort": (*bootstrapVM).hostGroup4,

	"pthread_mach_thread_np": (*bootstrapVM).hostGroup4,

	"pthread_key_create": (*bootstrapVM).hostGroup5,

	"pthread_key_delete": (*bootstrapVM).hostGroup5,

	"os_unfair_lock_lock_with_options": (*bootstrapVM).hostGroup5,

	"malloc_type_zone_malloc_with_options": (*bootstrapVM).hostGroup5, "malloc_zone_malloc_with_options": (*bootstrapVM).hostGroup5, "malloc_zone_memalign": (*bootstrapVM).hostGroup5, "malloc_type_zone_memalign": (*bootstrapVM).hostGroup5, "posix_memalign": (*bootstrapVM).hostGroup5, "malloc_type_posix_memalign": (*bootstrapVM).hostGroup5,

	"malloc_size": (*bootstrapVM).hostGroup5,

	"malloc_good_size": (*bootstrapVM).hostGroup5,

	"realloc": (*bootstrapVM).hostGroup6, "malloc_type_realloc": (*bootstrapVM).hostGroup6, "malloc_zone_realloc": (*bootstrapVM).hostGroup6, "malloc_type_zone_realloc": (*bootstrapVM).hostGroup6,

	"_dyld_get_shared_cache_range": (*bootstrapVM).hostGroup6,

	"_dyld_is_memory_immutable": (*bootstrapVM).hostGroup6, "_dyld_has_preoptimized_swift_protocol_conformances": (*bootstrapVM).hostGroup6, "_dyld_get_swift_prespecialized_data": (*bootstrapVM).hostGroup6, "dyld_shared_cache_some_image_overridden": (*bootstrapVM).hostGroup6, "_dyld_swift_optimizations_version": (*bootstrapVM).hostGroup6,

	"objc_addLoadImageFunc2": (*bootstrapVM).hostGroup7, "objc_addLoadImageFunc": (*bootstrapVM).hostGroup7, "_dyld_register_func_for_add_image": (*bootstrapVM).hostGroup7,

	"_dyld_lookup_section_info": (*bootstrapVM).hostGroup8,

	"_NSGetMachExecuteHeader": (*bootstrapVM).hostGroup8,

	"swift_once": (*bootstrapVM).hostGroup9, "dispatch_once_f": (*bootstrapVM).hostGroup9,

	"_ZnwmSt19__type_descriptor_t": (*bootstrapVM).hostGroup9, "_ZnamSt19__type_descriptor_t": (*bootstrapVM).hostGroup9, "_Znwm": (*bootstrapVM).hostGroup9, "_Znam": (*bootstrapVM).hostGroup9, "malloc": (*bootstrapVM).hostGroup9, "calloc": (*bootstrapVM).hostGroup9, "malloc_zone_malloc": (*bootstrapVM).hostGroup9, "malloc_zone_calloc": (*bootstrapVM).hostGroup9, "malloc_type_malloc": (*bootstrapVM).hostGroup9, "malloc_type_calloc": (*bootstrapVM).hostGroup9, "malloc_type_zone_malloc": (*bootstrapVM).hostGroup9, "malloc_type_zone_calloc": (*bootstrapVM).hostGroup9,

	"free": (*bootstrapVM).hostGroup10, "malloc_zone_free": (*bootstrapVM).hostGroup10, "pthread_mutex_lock": (*bootstrapVM).hostGroup10, "pthread_mutex_unlock": (*bootstrapVM).hostGroup10, "pthread_mutex_init": (*bootstrapVM).hostGroup10, "pthread_rwlock_rdlock": (*bootstrapVM).hostGroup10, "pthread_rwlock_wrlock": (*bootstrapVM).hostGroup10, "pthread_rwlock_unlock": (*bootstrapVM).hostGroup10, "os_unfair_lock_lock": (*bootstrapVM).hostGroup10, "os_unfair_lock_unlock": (*bootstrapVM).hostGroup10,

	"memcpy": (*bootstrapVM).hostGroup10, "memmove": (*bootstrapVM).hostGroup10,

	"memset": (*bootstrapVM).hostGroup10,

	"bzero": (*bootstrapVM).hostGroup10,

	"memcmp": (*bootstrapVM).hostGroup10,

	"strlen": (*bootstrapVM).hostGroup10,

	"strcmp": (*bootstrapVM).hostGroup10,

	"getenv": (*bootstrapVM).hostGroup11,

	"getpagesize": (*bootstrapVM).hostGroup11,

	"pthread_self": (*bootstrapVM).hostGroup11,

	"pthread_getspecific": (*bootstrapVM).hostGroup11,

	"pthread_setspecific": (*bootstrapVM).hostGroup11,

	"abort": (*bootstrapVM).hostGroup11, "__assert_rtn": (*bootstrapVM).hostGroup11, "__stack_chk_fail": (*bootstrapVM).hostGroup11}

func (v *bootstrapVM) host(name string) bool {
	if handler := hostHandlers[name]; handler != nil {
		return handler(v, name)
	}

	return false

}

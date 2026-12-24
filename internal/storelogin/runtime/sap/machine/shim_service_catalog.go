package machine

type platformService struct {
	names   []string
	handler shimHandler
}

func platformServiceGroups(s *shims) [][]platformService {
	return [][]platformService{foundationPlatformServices(s), kernelPlatformServices(s), posixPlatformServices(s), xpcPlatformServices(s)}
}

func foundationPlatformServices(s *shims) []platformService {
	return []platformService{
		{[]string{"_CFBundleGetMainBundle", "_CFDataGetBytePtr", "_CFDataGetLength", "_CFStringGetLength", "_CFStringGetMaximumSizeForEncoding", "_CFUUIDCreateString", "_IORegistryEntryFromPath", "_IORegistryEntrySearchCFProperty", "_getenv", "_pthread_self"}, s.returnZero},
		{[]string{"_CFDictionaryGetValue", "_CFFileDescriptorCreate", "_CFFileDescriptorCreateRunLoopSource", "_CFMachPortCreateRunLoopSource", "_CFRunLoopGetCurrent", "_CFRunLoopGetMain", "_CFURLCreateFromFileSystemRepresentation", "_DADiskCopyDescription", "_DADiskCreateFromBSDName", "_DASessionCreate", "_IORegistryEntryCreateCFProperty", "_dispatch_get_global_queue", "_dispatch_queue_create", "_dispatch_queue_create_with_target", "_os_transaction_create", "_xpc_connection_create"}, s.returnFakeHandle},
		{[]string{"_CFRelease", "_CFFileDescriptorEnableCallBacks", "_CFFileDescriptorInvalidate", "_CFFileSecuritySetMode", "_CFRunLoopAddSource", "_CFURLCopyResourcePropertyForKey", "_CFURLSetResourcePropertyForKey", "_CSBackupIsItemExcluded", "_CSBackupSetItemExcluded", "_IOObjectRelease", "_IOLockLock", "_IOLockUnlock", "_IOLockWakeup", "_IORWLockRead", "_IORWLockWrite", "_IORWLockUnlock", "_lck_mtx_lock", "_lck_mtx_unlock", "_lck_rw_lock_exclusive", "_lck_rw_unlock_exclusive", "_chmod", "_close", "_close$UNIX2003", "_fchmod", "_fcntl", "_fcntl$UNIX2003", "_kevent", "_lockf", "_mkdir", "_pthread_mutex_lock", "_pthread_mutex_unlock", "_pthread_rwlock_init", "_pthread_rwlock_init$UNIX2003", "_pthread_rwlock_destroy", "_pthread_rwlock_rdlock", "_pthread_rwlock_unlock", "_pthread_rwlock_unlock$UNIX2003", "_pthread_rwlock_wrlock", "_pthread_rwlock_wrlock$UNIX2003", "_pthread_set_qos_class_self_np", "_CFRunLoopStop", "_getpid", "_getuid", "_notify_post", "_ptrace", "_sched_yield", "_signal", "_umask", "_os_release", "_xpc_connection_activate", "_xpc_connection_cancel", "_xpc_connection_resume", "_xpc_connection_set_target_queue", "_xpc_dictionary_set_bool", "_xpc_dictionary_set_int64", "_xpc_dictionary_set_string", "_xpc_dictionary_set_uint64", "_xpc_dictionary_set_value", "_xpc_release", "_xpc_retain", "_xpc_transaction_begin", "_xpc_transaction_end"}, s.returnZero},
		{[]string{"_IOLog", "_IOLogv", "_notify_cancel", "_atexit"}, s.returnZero},
		{[]string{"_notify_register_check"}, s.notifyRegisterCheck}, {[]string{"_notify_check"}, s.notifyCheck}, {[]string{"_notify_get_state"}, s.notifyGetState},
		{[]string{"_CFRunLoopRun"}, s.cfRunLoopRun}, {[]string{"_CFMachPortCreateWithPort"}, s.cfMachPortCreateWithPort}, {[]string{"_CFMachPortGetPort"}, s.returnOne},
		{[]string{"_SecTaskCreateWithAuditToken", "_SecTaskCopyValueForEntitlement"}, s.returnFakeHandle}, {[]string{"_CFStringCreateWithCString"}, s.cfStringCreate},
		{[]string{"_CFStringCreateWithCStringNoCopy"}, s.cfStringCreateNoCopy}, {[]string{"_CFStringGetCString"}, s.cfStringGetCString},
		{[]string{"_CFGetTypeID", "_CFNumberGetTypeID"}, s.returnOne}, {[]string{"_CFStringGetTypeID"}, s.returnTwo}, {[]string{"_CFDictionaryGetTypeID"}, s.returnThree}, {[]string{"_CFNumberGetValue"}, s.cfNumberGetValue},
	}
}

func kernelPlatformServices(s *shims) []platformService {
	return []platformService{
		{[]string{"___chkstk_darwin", "____chkstk_darwin", "__ZN9IOService15serviceMatchingEPKcP12OSDictionary"}, s.returnUnchanged},
		{[]string{"__ZN9IOService14waitForServiceEP12OSDictionaryP13mach_timespec"}, s.waitForKernelService}, {[]string{"__ZN24IOBufferMemoryDescriptor17inTaskWithOptionsEP4taskjmm"}, s.newKernelBufferDescriptor},
		{[]string{"__ZN18IOMemoryDescriptor16withAddressRangeEyyjP4task"}, s.newKernelBufferDescriptorAt}, {[]string{"_IOIteratorNext"}, s.ioIteratorNext}, {[]string{"_IOConnectCallStructMethod"}, s.ioConnectCallStructMethod},
		{[]string{"_IORegistryEntryGetParentEntry"}, s.ioRegistryEntryGetParentEntry}, {[]string{"_IOServiceGetMatchingServices"}, s.ioServiceGetMatchingServices}, {[]string{"_IOServiceGetMatchingService"}, s.returnOne},
		{[]string{"_IOServiceMatching"}, s.returnFakeHandle}, {[]string{"_IOMainPort"}, s.ioMainPort}, {[]string{"_IOServiceOpen"}, s.ioServiceOpen},
		{[]string{"_OSAtomicCompareAndSwap32Barrier"}, s.compareAndSwap32}, {[]string{"___error"}, s.errorPointer}, {[]string{"_abort", "___stack_chk_fail", "dyld_stub_binder"}, s.abort},
		{[]string{"_arc4random"}, s.arc4random}, {[]string{"_random"}, s.random31}, {[]string{"_arc4random_uniform"}, s.arc4randomUniform}, {[]string{"_read_random", "_kernel_read_random"}, s.readRandom},
		{[]string{"_audit_token_to_au32"}, s.auditTokenToAU32}, {[]string{"_audit_token_to_euid"}, s.returnZero}, {[]string{"_bootstrap_look_up"}, s.bootstrapLookUp}, {[]string{"_bootstrap_check_in"}, s.bootstrapCheckIn},
		{[]string{"_mach_msg_rpc_from_kernel_proper"}, s.machMsgRPCFromKernel}, {[]string{"_mach_msg", "_mach_msg2_internal"}, s.machMsg},
		{[]string{"_mach_msg_destroy", "_mach_msg_destroy_from_kernel_proper", "_mach_port_deallocate", "_mig_dealloc_reply_port", "_mig_deallocate", "_mig_put_reply_port"}, s.returnZero}, {[]string{"_mig_get_reply_port"}, s.returnOne},
	}
}

func posixPlatformServices(s *shims) []platformService {
	return []platformService{
		{[]string{"_basename"}, s.basename}, {[]string{"_dispatch_once"}, s.dispatchOnce}, {[]string{"_dlopen"}, s.dlopen}, {[]string{"_dlsym"}, s.dlsym},
		{[]string{"_statfs", "_statfs$INODE64"}, s.returnMinusOne}, {[]string{"_fstat"}, s.fstat}, {[]string{"_ftruncate"}, s.ftruncate}, {[]string{"_gettimeofday"}, s.gettimeofday},
		{[]string{"_clock_get_calendar_microtime"}, s.clockGetCalendarMicrotime}, {[]string{"_time"}, s.currentTime}, {[]string{"_gethostuuid"}, s.gethostuuid}, {[]string{"_objc_msgSend"}, s.objcMsgSend},
		{[]string{"_open", "_open$UNIX2003"}, s.open}, {[]string{"_lstat", "_lstat$INODE64", "_stat", "_stat$INODE64"}, s.lstat}, {[]string{"_pthread_once"}, s.pthreadOnce},
		{[]string{"_proc_pidpath"}, s.procPIDPath}, {[]string{"_read", "_read$UNIX2003"}, s.read}, {[]string{"_write"}, s.write}, {[]string{"_unlink"}, s.unlink},
		{[]string{"_sysctl"}, s.returnMinusOne}, {[]string{"_sysctlbyname"}, s.sysctlbyname}, {[]string{"_sysconf"}, s.sysconf}, {[]string{"_kqueue"}, s.kqueue},
		{[]string{"_os_log_type_enabled"}, s.returnOne}, {[]string{"_os_log_impl", "__os_log_impl"}, s.returnZero},
	}
}

func xpcPlatformServices(s *shims) []platformService {
	return []platformService{
		{[]string{"_xpc_dictionary_get_data"}, s.xpcDictionaryGetData}, {[]string{"_xpc_dictionary_set_data"}, s.xpcDictionarySetData},
		{[]string{"_xpc_connection_create_mach_service"}, s.xpcConnectionCreateMachService}, {[]string{"_xpc_connection_send_message_with_reply_sync"}, s.xpcConnectionSendMessageWithReplySync},
		{[]string{"_xpc_connection_set_event_handler"}, s.xpcConnectionSetEventHandler}, {[]string{"_xpc_dictionary_create_empty"}, s.xpcDictionaryCreateEmpty},
		{[]string{"_xpc_dictionary_create_reply"}, s.xpcDictionaryCreateReply}, {[]string{"_xpc_dictionary_get_audit_token"}, s.xpcDictionaryGetAuditToken},
		{[]string{"_xpc_dictionary_send_reply"}, s.xpcDictionarySendReply}, {[]string{"_xpc_get_type"}, s.xpcGetType},
	}
}

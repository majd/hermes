package emulator

func (r *Runtime) symbolGroup19(name string) {
	switch name {
	case "dispatch_queue_attr_make_with_autorelease_frequency", "dispatch_queue_attr_make_with_qos_class":
		return
	case "dispatch_queue_create_with_target":
		target := r.arg(2)
		queue := r.New("HostQueue", nil)
		r.objects[queue].Properties["targetQueue"] = target
		r.set(queue)
	case "dispatch_set_target_queue":
		r.objects[r.arg(0)].Properties["targetQueue"] = r.arg(1)
	case "dispatch_queue_create", "dispatch_get_global_queue", "dispatch_get_main_queue":
		r.set(r.New("HostQueue", nil))
	case "os_unfair_lock_assert_not_owner", "objc_sync_enter", "objc_sync_exit", "os_unfair_lock_lock_with_options", "os_unfair_lock_lock", "os_unfair_lock_unlock", "os_unfair_lock_assert_owner", "os_unfair_recursive_lock_lock_with_options", "os_unfair_recursive_lock_unlock":
		r.set(0)
	case "os_feature_enabled_impl":
		key := r.cstring(r.arg(0)) + "/" + r.cstring(r.arg(1))
		value, ok := r.profile.Features[key]
		if !ok {
			panic("unresolved native feature flag " + key)
		}
		r.set(boolValue(value))
	case "os_log_create":
		r.set(r.New("HostOSLog", nil))
	case "os_signpost_enabled", "os_log_type_enabled", "os_variant_has_internal_content":
		r.set(0)
	}
}
func (r *Runtime) symbolGroup20(name string) {
	switch name {
	case "malloc_size":
		r.set(r.allocations[r.arg(0)])
	case "malloc", "calloc", "malloc_type_malloc", "malloc_type_calloc":
		size := r.arg(0)
		if name == "calloc" || name == "malloc_type_calloc" {
			if size != 0 && r.arg(1) > heapSize/size {
				panic("guest calloc exceeds heap budget")
			}
			size *= r.arg(1)
		}
		r.set(r.alloc(size))
	case "chkstk_darwin", "free":
		return
	case "platform_memmove", "platform_memcpy", "memcpy", "memmove", "memcpy_chk", "memmove_chk":
		if r.arg(2) == 0 {
			return
		}
		if r.arg(2) > heapSize {
			panic("guest copy exceeds memory budget")
		}
		data, e := r.engine.MemRead(r.arg(1), r.arg(2))
		if e != nil {
			panic(e)
		}
		if e = r.MemWrite(r.arg(0), data); e != nil {
			panic(e)
		}
	}
}
func (r *Runtime) symbolGroup21(name string) {
	switch name {
	case "memset", "memset_chk":
		if r.arg(2) > heapSize {
			panic("guest fill exceeds memory budget")
		}
		data := make([]byte, r.arg(2))
		for i := range data {
			data[i] = byte(r.arg(1))
		}
		if e := r.MemWrite(r.arg(0), data); e != nil {
			panic(e)
		}
	case "strlen":
		r.set(uint64(len(r.cstring(r.arg(0)))))
	}
}

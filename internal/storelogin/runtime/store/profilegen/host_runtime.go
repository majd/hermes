package profilegen

import (
	"bytes"
	"strings"
)

func (v *bootstrapVM) hostGroup9(name string) bool {
	switch name {

	case "swift_once", "dispatch_once_f":
		token, fn, arg := v.arg(0), v.arg(1), v.arg(2)
		if name == "dispatch_once_f" {
			fn, arg = arg, fn
		}
		if v.u64(token) == ^uint64(0) {
			return true
		}
		if v.u64(token) != 0 {
			panic("recursive bootstrap once")
		}
		v.put(token, 1)
		v.invoke(fn, []uint64{arg}, func() { v.put(token, ^uint64(0)) })
		return false
	case "_ZnwmSt19__type_descriptor_t", "_ZnamSt19__type_descriptor_t", "_Znwm", "_Znam", "malloc", "calloc", "malloc_zone_malloc", "malloc_zone_calloc", "malloc_type_malloc", "malloc_type_calloc", "malloc_type_zone_malloc", "malloc_type_zone_calloc":
		n := v.arg(0)
		if strings.Contains(name, "_zone_") {
			n = v.arg(1)
		}
		if strings.HasSuffix(name, "calloc") {
			if !strings.Contains(name, "_zone_") {
				if v.arg(1) != 0 && n > bootHeapSize/v.arg(1) {
					panic("bootstrap calloc overflow")
				}
				n *= v.arg(1)
			} else {
				if v.arg(2) != 0 && n > bootHeapSize/v.arg(2) {
					panic("bootstrap calloc overflow")
				}
				n *= v.arg(2)
			}
		}
		v.set(0, v.alloc(n))
	}
	return true
}
func (v *bootstrapVM) hostGroup10(name string) bool {
	switch name {

	case "free", "malloc_zone_free", "pthread_mutex_lock", "pthread_mutex_unlock", "pthread_mutex_init", "pthread_rwlock_rdlock", "pthread_rwlock_wrlock", "pthread_rwlock_unlock", "os_unfair_lock_lock", "os_unfair_lock_unlock":
		v.set(0, 0)
	case "memcpy", "memmove":
		a := v.arg(0)
		v.write(a, v.read(v.arg(1), v.arg(2)))
		v.set(0, a)
	case "memset":
		a, n := v.arg(0), v.arg(2)
		if n > bootHeapSize {
			panic("bootstrap memset too large")
		}
		v.write(a, bytes.Repeat([]byte{byte(v.arg(1))}, int(n)))
		v.set(0, a)
	case "bzero":
		if v.arg(1) > bootHeapSize {
			panic("bootstrap bzero too large")
		}
		v.write(v.arg(0), make([]byte, v.arg(1)))
	case "memcmp":
		v.set(0, uint64(int64(bytes.Compare(v.read(v.arg(0), v.arg(2)), v.read(v.arg(1), v.arg(2))))))
	case "strlen":
		v.set(0, uint64(len(v.string(v.arg(0)))))
	case "strcmp":
		v.set(0, uint64(int64(strings.Compare(v.string(v.arg(0)), v.string(v.arg(1))))))
	}
	return true
}
func (v *bootstrapVM) hostGroup11(name string) bool {
	switch name {

	case "getenv":
		v.set(0, 0)
	case "getpagesize":
		v.set(0, 16384)
	case "pthread_self":
		v.set(0, bootStack)
	case "pthread_getspecific":
		v.set(0, v.tls[v.arg(0)])
	case "pthread_setspecific":
		v.tls[v.arg(0)] = v.arg(1)
		v.set(0, 0)
	case "abort", "__assert_rtn", "__stack_chk_fail":
		panic("guest called " + name)
	}
	return true
}

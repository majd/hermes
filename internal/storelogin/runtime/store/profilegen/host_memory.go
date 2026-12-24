package profilegen

import (
	"encoding/binary"
	"strings"
)

func (v *bootstrapVM) hostGroup5(name string) bool {
	switch name {

	case "pthread_key_create":
		key := uint64(len(v.tls) + 1)
		v.tls[key] = 0
		v.put(v.arg(0), key)
		v.set(0, 0)
	case "pthread_key_delete":
		delete(v.tls, v.arg(0))
		v.set(0, 0)
	case "os_unfair_lock_lock_with_options":
		v.set(0, 0)
	case "malloc_type_zone_malloc_with_options", "malloc_zone_malloc_with_options", "malloc_zone_memalign", "malloc_type_zone_memalign", "posix_memalign", "malloc_type_posix_memalign":
		alignment, n := v.arg(1), v.arg(2)
		if alignment == 0 || alignment&(alignment-1) != 0 || alignment > bootHeapSize {
			panic("invalid bootstrap alignment")
		}
		if v.cursor > bootHeapSize {
			panic("bootstrap heap exhausted")
		}
		v.cursor = (v.cursor + alignment - 1) &^ (alignment - 1)
		address := v.alloc(n)
		if strings.Contains(name, "posix") {
			v.put(v.arg(0), address)
			v.set(0, 0)
		} else {
			v.set(0, address)
		}
	case "malloc_size":
		v.set(0, v.allocations[v.arg(0)])
	case "malloc_good_size":
		v.set(0, (v.arg(0)+15)&^15)
	}
	return true
}
func (v *bootstrapVM) hostGroup6(name string) bool {
	switch name {

	case "realloc", "malloc_type_realloc", "malloc_zone_realloc", "malloc_type_zone_realloc":
		p, n := v.arg(0), v.arg(1)
		if strings.Contains(name, "_zone_") {
			p, n = v.arg(1), v.arg(2)
		}
		if n == 0 {
			v.set(0, 0)
			return true
		}
		a := v.alloc(n)
		if p != 0 {
			v.write(a, v.read(p, min(v.allocations[p], n)))
		}
		v.set(0, a)
	case "_dyld_get_shared_cache_range":
		base, size := v.source.cache.AddressRange()
		if output := v.arg(0); output != 0 {
			v.put(output, size)
		}
		v.set(0, base)
	case "_dyld_is_memory_immutable", "_dyld_has_preoptimized_swift_protocol_conformances", "_dyld_get_swift_prespecialized_data", "dyld_shared_cache_some_image_overridden", "_dyld_swift_optimizations_version":
		v.set(0, 0)
	}
	return true
}
func (v *bootstrapVM) hostGroup7(name string) bool {
	switch name {

	case "objc_addLoadImageFunc2", "objc_addLoadImageFunc", "_dyld_register_func_for_add_image":
		fn := v.arg(0)
		names := v.source.imageNames()
		index := 0
		var next func()
		next = func() {
			if index == len(names) {
				v.set(0, 0)
				return
			}
			f := v.source.images[names[index]]
			index++
			v.invoke(fn, []uint64{f.GetBaseAddress(), 0}, next)
		}
		next()
		return false
	}
	return true
}
func (v *bootstrapVM) hostGroup8(name string) bool {
	switch name {

	case "_dyld_lookup_section_info":
		header, kind := v.arg(0), v.arg(2)
		v.set(0, 0)
		v.set(1, 0)
		sections := []string{"__swift5_protos", "__swift5_proto", "__swift5_types", "__swift5_replace", "__swift5_replac2", "__swift5_acfuncs", "__swift5_ac_pro"}
		if kind >= uint64(len(sections)) {
			panic("unknown dyld section kind")
		}
		for _, f := range v.source.images {
			if f.GetBaseAddress() == header {
				for _, sec := range f.Sections {
					if sec.Name == sections[kind] {
						v.set(0, sec.Addr)
						v.set(1, sec.Size)
						return true
					}
				}
				break
			}
		}
	case "_NSGetMachExecuteHeader":
		if v.mainHeader == 0 {
			v.mainHeader = v.alloc(32)
			header := make([]byte, 32)
			binary.LittleEndian.PutUint32(header, 0xfeedfacf)
			binary.LittleEndian.PutUint32(header[4:], 0x100000c)
			binary.LittleEndian.PutUint32(header[12:], 2)
			v.write(v.mainHeader, header)
		}
		v.set(0, v.mainHeader)
	}
	return true
}

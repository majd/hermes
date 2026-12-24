package emulator

import (
	"encoding/binary"
	"fmt"
	"time"

	"github.com/majd/hermes/internal/pins"
)

func (r *Runtime) symbolGroup3(name string) {
	if name == "strftime" {
		out, limit, format, tm := r.arg(0), r.arg(1), r.cstring(r.arg(2)), r.arg(3)
		if format != "%a, %d %b %Y %H:%M:%S GMT" {
			panic("unsupported date output format " + format)
		}
		data, err := r.engine.MemRead(tm, 36)
		if err != nil {
			panic(err)
		}
		field := func(i int) int { return int(int32(binary.LittleEndian.Uint32(data[i*4:]))) }
		value := time.Date(field(5)+1900, time.Month(field(4)+1), field(3), field(2), field(1), field(0), 0, time.UTC).Format("Mon, 02 Jan 2006 15:04:05 GMT")
		if uint64(len(value))+1 > limit {
			r.set(0)
			return
		}
		if err = r.MemWrite(out, append([]byte(value), 0)); err != nil {
			panic(err)
		}
		r.set(uint64(len(value)))
	}
}
func (r *Runtime) symbolGroup4(name string) {
	switch name {
	case "strptime":
		value, format, out := r.cstring(r.arg(0)), r.cstring(r.arg(1)), r.arg(2)
		if format != "%a, %d %b %Y %H:%M:%S GMT" && format != "%a, %d %b %Y %H:%M:%S %Z" {
			panic("unsupported date format " + format)
		}
		date, err := time.Parse("Mon, 02 Jan 2006 15:04:05 GMT", value)
		if err != nil {
			r.set(0)
			return
		}
		fields := []int{date.Second(), date.Minute(), date.Hour(), date.Day(), int(date.Month()) - 1, date.Year() - 1900, int(date.Weekday()), date.YearDay() - 1, 0}
		for i, value := range fields {
			var word [4]byte
			binary.LittleEndian.PutUint32(word[:], uint32(value))
			if err = r.MemWrite(out+uint64(i*4), word[:]); err != nil {
				panic(err)
			}
		}
		r.set(r.arg(0) + uint64(len(value)))
	case "timegm":
		data, err := r.engine.MemRead(r.arg(0), 36)
		if err != nil {
			panic(err)
		}
		field := func(i int) int { return int(int32(binary.LittleEndian.Uint32(data[i*4:]))) }
		r.set(uint64(time.Date(field(5)+1900, time.Month(field(4)+1), field(3), field(2), field(1), field(0), 0, time.UTC).Unix()))
	case "CFURLResponseCopyPeerAddress":
		r.set(0)
	case "res_9_ndestroy":
		return
	}
}
func (r *Runtime) symbolGroup5(name string) {
	switch name {
	case "res_9_ninit":
		r.set(uint64(0xffffffff))
	case "CRIsAutoSubmitEnabled":
		r.set(0)
	case "NSUserName", "NSFullUserName":
		r.set(r.New("NSString", "hermes"))
	case "NSTemporaryDirectory":
		r.set(r.New("NSString", "/hermes/tmp/"))
	case "CPSharedResourcesDirectory", "NSHomeDirectory":
		r.set(r.New("NSString", "/hermes"))
	case "getuid", "geteuid":
		r.set(501)
	case "getgid", "getegid":
		r.set(20)
	case "NSSearchPathForDirectoriesInDomains":
		if r.arg(0) != 5 || r.arg(1) != 8 {
			panic("unsupported virtual filesystem directory")
		}
		r.set(r.New("NSArray", []uint64{r.New("NSString", "/System/Library")}))
	}
}
func (r *Runtime) symbolGroup6(name string) {
	switch name {
	case "MGCopyAnswerWithError", "MGCopyAnswer":
		key := r.String(r.arg(0))
		var value string
		switch key {
		case "BuildVersion":
			value = r.profile.ProductBuildVersion
		case "ProductVersion":
			value = r.profile.ProductVersion
		case "DeviceClass":
			value = pins.StoreDeviceClass
		case "ProductType":
			value = r.profile.ProductType
		default:
			panic("unsupported device property " + key)
		}
		if name == "MGCopyAnswerWithError" && r.arg(2) != 0 {
			if err := r.MemWrite(r.arg(2), []byte{0, 0, 0, 0}); err != nil {
				panic(err)
			}
		}
		r.set(r.New("NSString", value))
	case "time":
		now := uint64(time.Now().Unix())
		if r.arg(0) != 0 {
			r.write64(r.arg(0), now)
		}
		r.set(now)
	}
}
func (r *Runtime) symbolGroup7(name string) {
	switch name {
	case "localtime", "localtime_r", "gmtime_r":
		now := time.Unix(int64(r.read64(r.arg(0))), 0).UTC()
		out := r.arg(1)
		if name == "localtime" {
			out = r.alloc(56)
		}
		data := make([]byte, 56)
		fields := []int{now.Second(), now.Minute(), now.Hour(), now.Day(), int(now.Month()) - 1, now.Year() - 1900, int(now.Weekday()), now.YearDay() - 1, 0}
		for i, v := range fields {
			binary.LittleEndian.PutUint32(data[i*4:], uint32(v))
		}
		if err := r.MemWrite(out, data); err != nil {
			panic(err)
		}
		r.set(out)
	case "objc_getAssociatedObject":
		r.set(r.associations[r.arg(0)][r.arg(1)])
	case "objc_setAssociatedObject":
		object, key, value, policy := r.arg(0), r.arg(1), r.arg(2), r.arg(3)
		if r.associations == nil {
			r.associations = map[uint64]map[uint64]uint64{}
		}
		if r.associations[object] == nil {
			r.associations[object] = map[uint64]uint64{}
		}
		save := func(value uint64) { r.associations[object][key] = value; r.set(0) }
		if policy&255 == 3 {
			r.copyValue(value, save)
		} else {
			save(value)
		}
	}
}
func (r *Runtime) symbolGroup8(name string) {
	switch name {
	case "CFPreferencesGetAppIntegerValue":
		p := r.preferences[r.String(r.arg(1))+"/"+r.String(r.arg(0))]
		var value int64
		valid := false
		if object := r.objects[p]; object != nil {
			value, valid = object.Value.(int64)
		}
		if out := r.arg(2); out != 0 {
			if err := r.MemWrite(out, []byte{byte(boolValue(valid))}); err != nil {
				panic(err)
			}
		}
		r.set(uint64(value))
	case "CFPreferencesGetAppBooleanValue":
		p := r.preferences[r.String(r.arg(1))+"/"+r.String(r.arg(0))]
		value, valid := false, false
		if obj := r.objects[p]; obj != nil {
			switch v := obj.Value.(type) {
			case bool:
				value, valid = v, true
			case int64:
				value, valid = v != 0, true
			}
		}
		if out := r.arg(2); out != 0 {
			if err := r.MemWrite(out, []byte{byte(boolValue(valid))}); err != nil {
				panic(err)
			}
		}
		r.set(boolValue(value))
	case "CFPreferencesAppSynchronize", "CFPreferencesSynchronize":
		r.set(1)
	}
}
func (r *Runtime) symbolGroup9(name string) {
	switch name {
	case "CFPreferencesCopyAppValue", "CFPreferencesCopyValue":
		r.set(r.preferences[r.String(r.arg(1))+"/"+r.String(r.arg(0))])
	case "CFPreferencesSetAppValue", "CFPreferencesSetValue":
		if r.preferences == nil {
			r.preferences = map[string]uint64{}
		}
		r.preferences[r.String(r.arg(2))+"/"+r.String(r.arg(0))] = r.arg(1)
		r.set(0)
	case "objc_opt_self", "objc_unsafeClaimAutoreleasedReturnValue", "objc_retain", "objc_retainAutoreleasedReturnValue", "objc_claimAutoreleasedReturnValue", "objc_autoreleaseReturnValue", "objc_autorelease", "objc_retainAutoreleaseReturnValue", "objc_retainAutorelease":
		return
	case "objc_release", "objc_autoreleasePoolPop":
		return
	case "objc_autoreleasePoolPush":
		r.set(0)
	case "objc_getProperty":
		r.set(r.read64(r.arg(0) + r.arg(2)))
	case "objc_setProperty_nonatomic", "objc_setProperty_atomic":
		r.write64(r.arg(0)+r.arg(3), r.arg(2))
	case "objc_setProperty_nonatomic_copy", "objc_setProperty_atomic_copy":
		destination, value := r.arg(0)+r.arg(3), r.arg(2)
		r.copyValue(value, func(copied uint64) { r.write64(destination, copied); r.set(0) })
	}
}
func (r *Runtime) symbolGroup10(name string) {
	switch name {
	case "objc_storeStrong", "objc_storeWeak", "objc_initWeak":
		r.write64(r.arg(0), r.arg(1))
		r.set(r.arg(1))
	case "objc_copyWeak":
		r.write64(r.arg(0), r.read64(r.arg(1)))
	case "objc_moveWeak":
		r.write64(r.arg(0), r.read64(r.arg(1)))
		r.write64(r.arg(1), 0)
	case "objc_loadWeakRetained", "objc_loadWeak":
		r.set(r.read64(r.arg(0)))
	case "objc_destroyWeak":
		r.write64(r.arg(0), 0)
	case "objc_alloc", "objc_allocWithZone", "objc_alloc_init", "objc_opt_new":
		class := r.classNames[r.arg(0)]
		if class == "" {
			panic(fmt.Sprintf("unknown allocated class %#x", r.arg(0)))
		}
		obj := r.New(class, nil)
		r.set(obj)
		if name != "objc_alloc" && name != "objc_allocWithZone" {
			r.message(obj, "init", false)
		}
	case "objc_opt_class":
		if _, ok := r.classNames[r.arg(0)]; ok {
			return
		}
		obj := r.objects[r.arg(0)]
		if obj == nil {
			panic(fmt.Sprintf("unknown object class %#x", r.arg(0)))
		}
		r.set(r.classes[obj.Class].Address)
	}
}

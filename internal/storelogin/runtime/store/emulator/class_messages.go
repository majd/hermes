package emulator

import (
	"maps"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *Runtime) classMessageGroup1(receiver uint64, selector string, class string, object *Object) {
	switch selector {

	case "instanceMethodForSelector:":
		r.set(r.lookup(class, r.cstring(r.arg(2)), false))
		return
	case "alloc", "allocWithZone:":
		r.set(r.New(class, nil))
		return
	case "new":
		obj := r.New(class, nil)
		r.set(obj)
		r.message(obj, "init", false)
		return
	case "isSubclassOfClass:":
		r.set(boolValue(r.kindOf(class, r.classNames[r.arg(2)])))
		return
	case "class":
		r.set(receiver)
		return
	case "setWithObjects:", "arrayWithObjects:":
		items := []uint64{}
		if first := r.arg(2); first != 0 {
			items = append(items, first)
			sp, _ := r.engine.RegRead(unicorn.RegSP)
			for i := range uint64(1024) {
				v := r.read64(sp + i*8)
				if v == 0 {
					break
				}
				items = append(items, v)
			}
		}
		r.set(r.New(class, items))
		return
	}
}
func (r *Runtime) classMessageGroup2(receiver uint64, selector string, class string, object *Object) {
	switch selector {

	case "dictionaryWithDictionary:":
		d := map[string]uint64{}
		maps.Copy(d, r.objects[r.arg(2)].Value.(map[string]uint64))
		r.set(r.New(class, d))
		return
	case "fileURLWithPath:", "fileURLWithPath:isDirectory:":
		r.set(r.New("NSURL", (&url.URL{Scheme: "file", Path: r.String(r.arg(2))}).String()))
		return
	case "URLWithString:":
		r.set(r.New("NSURL", r.String(r.arg(2))))
		return
	case "setWithObject:", "arrayWithObject:":
		r.set(r.New(class, []uint64{r.arg(2)}))
		return
	case "setWithArray:":
		var items []uint64
		if r.arg(2) != 0 {
			items = append(items, r.objects[r.arg(2)].Value.([]uint64)...)
		}
		r.set(r.New(class, items))
		return
	case "UUID":
		r.set(r.New("NSUUID", r.newUUIDString()))
		return
	case "distantPast":
		r.set(r.New("NSDate", time.Unix(-62135769600, 0).UTC()))
		return
	}
}
func (r *Runtime) classMessageGroup3(receiver uint64, selector string, class string, object *Object) {
	switch selector {

	case "distantFuture":
		r.set(r.New("NSDate", time.Date(4001, 1, 1, 0, 0, 0, 0, time.UTC)))
		return
	case "dateWithTimeIntervalSinceNow:", "dateWithTimeIntervalSince1970:":
		bits, _ := r.engine.RegRead(40)
		seconds := math.Float64frombits(bits)
		if math.IsNaN(seconds) || math.IsInf(seconds, 0) {
			panic("unsupported date interval")
		}
		if selector == "dateWithTimeIntervalSinceNow:" {
			now := time.Now()
			seconds += float64(now.Unix()) + float64(now.Nanosecond())/1e9
		}
		if seconds <= math.MinInt64 || seconds >= math.MaxInt64 {
			panic("date interval exceeds supported range")
		}
		whole, fraction := math.Modf(seconds)
		r.set(r.New("NSDate", time.Unix(int64(whole), int64(fraction*1e9)).UTC()))
		return
	case "date", "now":
		r.set(r.New("NSDate", time.Now()))
		return
	case "defaultSessionConfiguration", "ephemeralSessionConfiguration":
		obj := r.New("NSURLSessionConfiguration", nil)
		r.objects[obj].Properties = map[string]uint64{"usesClassicLoadingMode": 1, "protocolClasses": r.New("NSArray", []uint64{}), "HTTPShouldSetCookies": 1, "HTTPMaximumConnectionsPerHost": 6}
		r.set(obj)
		return
	case "interfaceWithProtocol:":
		r.set(r.New("NSXPCInterface", nil))
		return
	case "currentThread":
		r.set(r.New("NSThread", nil))
		return
	case "isMainThread":
		r.set(1)
		return
	}
}
func (r *Runtime) classMessageGroup4(receiver uint64, selector string, class string, object *Object) {
	switch selector {

	case "null":
		if r.nullObject == 0 {
			r.nullObject = r.New("NSNull", nil)
		}
		r.set(r.nullObject)
		return
	case "standardUserDefaults":
		r.set(r.New("NSUserDefaults", map[string]uint64{}))
		return
	case "preferredLanguages":
		r.set(r.New("NSArray", []uint64{r.New("NSString", "en-US")}))
		return
	case "decimalDigitCharacterSet":
		r.set(r.New("NSCharacterSet", "0123456789"))
		return
	case "characterSetWithCharactersInString:":
		r.set(r.New("NSCharacterSet", r.String(r.arg(2))))
		return
	case "currentLocale", "systemLocale":
		r.set(r.New("NSLocale", "en_US"))
		return
	case "defaultManager":
		r.set(r.New("NSFileManager", nil))
		return
	}
}
func (r *Runtime) classMessageGroup5(receiver uint64, selector string, class string, object *Object) {
	switch selector {

	case "bundleWithPath:":
		value := r.String(r.arg(2))
		if value != pins.WebKitFrameworkPath {
			r.set(0)
			return
		}
		bundle := r.New("NSBundle", nil)
		r.objects[bundle].Properties = map[string]uint64{"bundlePath": r.arg(2), "infoDictionary": r.New("NSDictionary", map[string]uint64{"CFBundleVersion": r.New("NSString", pins.AppleMediaServicesVersion)})}
		r.set(bundle)
		return
	case "bundleForClass:":
		bundle := r.bundle()
		if strings.Contains(r.classNames[r.arg(2)], "AMS") {
			r.objects[bundle].Properties["bundleIdentifier"] = r.New("NSString", "com.apple.AppleMediaServices")
		}
		r.set(bundle)
		return
	case "mainBundle":
		r.set(r.bundle())
		return
	case "processInfo":
		obj := r.New("NSProcessInfo", nil)
		r.objects[obj].Properties = map[string]uint64{"processName": r.New("NSString", "hermes"), "environment": r.New("NSDictionary", map[string]uint64{})}
		r.set(obj)
		return
	case "dictionary", "dictionaryWithCapacity:":
		r.set(r.New(class, map[string]uint64{}))
		return
	case "weakToStrongObjectsMapTable", "weakToWeakObjectsMapTable", "strongToWeakObjectsMapTable", "strongToStrongObjectsMapTable":
		r.set(r.New("NSMapTable", map[string]uint64{}))
		return
	case "set", "setWithCapacity:", "array", "arrayWithCapacity:":
		r.set(r.New(class, []uint64{}))
		return
	}
}
func (r *Runtime) classMessageGroup6(receiver uint64, selector string, class string, object *Object) {
	switch selector {

	case "numberWithDouble:", "numberWithFloat:":
		bits, _ := r.engine.RegRead(40)
		value := math.Float64frombits(bits)
		if selector == "numberWithFloat:" {
			value = float64(math.Float32frombits(uint32(bits)))
		}
		r.set(r.New("NSNumber", value))
		return
	case "numberWithBool:":
		r.set(r.New("NSNumber", r.arg(2) != 0))
		return
	case "numberWithInteger:", "numberWithInt:", "numberWithUnsignedInteger:", "numberWithLongLong:", "numberWithUnsignedLongLong:":
		r.set(r.New("NSNumber", int64(r.arg(2))))
		return
	case "dictionaryWithObjects:forKeys:count:":
		values, keys, count := r.arg(2), r.arg(3), r.arg(4)
		if count > 65536 {
			panic("guest dictionary exceeds runtime limit")
		}
		d := map[string]uint64{}
		for i := range count {
			d[r.String(r.read64(keys+i*8))] = r.read64(values + i*8)
		}
		r.set(r.New("NSDictionary", d))
		return
	case "setWithObjects:count:", "arrayWithObjects:count:":
		values, count := r.arg(2), r.arg(3)
		if count > 65536 {
			panic("guest array exceeds runtime limit")
		}
		a := make([]uint64, count)
		for i := range a {
			a[i] = r.read64(values + uint64(i)*8)
		}
		r.set(r.New(class, a))
		return
	}
}
func (r *Runtime) classMessageGroup7(receiver uint64, selector string, class string, object *Object) {
	switch selector {

	case "stringWithFormat:":
		r.set(r.New("NSString", r.format(r.String(r.arg(2)))))
		return
	case "stringWithUTF8String:":
		r.set(r.New("NSString", r.cstring(r.arg(2))))
		return
	case "errorWithDomain:code:userInfo:":
		r.set(r.New("NSError", map[string]uint64{"domain": r.arg(2), "code": r.New("NSNumber", int64(r.arg(3))), "userInfo": r.arg(4)}))
		return
	}
}

func (r *Runtime) messagePreamble1(receiver uint64, selector, class string, meta, super bool, object *Object) bool {

	if class == "HostUnavailableProxy" {
		domain := r.New("NSString", "NSCocoaErrorDomain")
		err := r.New("NSError", map[string]uint64{"domain": domain, "code": r.New("NSNumber", int64(4099)), "userInfo": r.New("NSDictionary", map[string]uint64{})})
		r.callback(object.Properties["errorBlock"], []uint64{err}, func() { r.set(0) })
		return true
	}
	if class == "AMSLogConfig" || (class == "AMSConcurrency" && selector == "logFaultFromSwiftConcurrencyOnInternalBuild") {
		r.set(0)
		return true
	}
	if class == "AMSKeepAlive" {
		switch selector {
		case "keepAliveWithName:style:", "rbs_keepAliveWithName:style:":
			if meta {
				value := r.New("AMSKeepAlive", nil)
				r.objects[value].Properties["name"] = r.arg(2)
				r.objects[value].Properties["style"] = r.arg(3)
				r.set(value)
				return true
			}
		case "invalidate", "rbs_invalidate":
			r.set(0)
			return true
		case "name", "style":
			r.set(object.Properties[selector])
			return true
		}
	}
	if entry := r.lookup(class, selector, meta); !super && entry != 0 {
		r.jump(entry, receiver, selector)
		return true
	}
	if r.notificationMessage(receiver, class, selector, meta) {
		return true
	}
	return false
}
func (r *Runtime) messagePreamble2(receiver uint64, selector, class string, meta bool, object *Object) bool {

	if r.accountMessage(receiver, class, selector, meta) {
		return true
	}
	if r.networkMessage(receiver, class, selector, meta) {
		return true
	}
	if !meta && (class == "NSURLSessionConfiguration" || class == "NSOperationQueue" || class == "NSCache") {
		if strings.HasPrefix(selector, "set") && strings.HasSuffix(selector, ":") && strings.Count(selector, ":") == 1 {
			key := selector[3 : len(selector)-1]
			if len(key) < 2 || key[1] < 'A' || key[1] > 'Z' {
				key = strings.ToLower(key[:1]) + key[1:]
			}
			object.Properties[key] = r.arg(2)
			r.set(0)
			return true
		}
		if value, ok := object.Properties[selector]; ok {
			r.set(value)
			return true
		}
	}
	return false
}
func (r *Runtime) messagePreamble3(receiver uint64, selector, class string, meta bool, object *Object) bool {

	if selector == "initWithObjectsAndKeys:" || (meta && selector == "dictionaryWithObjectsAndKeys:") {
		values := map[string]uint64{}
		v := r.arg(2)
		sp, _ := r.engine.RegRead(unicorn.RegSP)
		for index := uint64(0); v != 0; index++ {
			if index > 1024 {
				panic("dictionary varargs exceeds budget")
			}
			key := r.read64(sp + index*16)
			values[r.collectionKey(key)] = v
			v = r.read64(sp + index*16 + 8)
		}
		if meta {
			r.set(r.New(class, values))
		} else {
			object.Value = values
			r.set(receiver)
		}
		return true
	}
	return false
}

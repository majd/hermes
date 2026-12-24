package emulator

import (
	"fmt"
	"math"
	"path"
	"strings"
	"time"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *Runtime) resolveMessageReceiver(receiver uint64, selector string) (string, bool, *Object, bool) {
	if receiver == 0 {
		_ = r.engine.RegWrite(unicorn.RegX1, 0)
		for register := 40; register < 44; register++ {
			_ = r.engine.RegWrite(register, 0)
		}
		r.set(0)
		return "", false, nil, true
	}
	class, meta := r.classNames[receiver]
	object := r.objects[receiver]
	if meta {
		return class, true, object, false
	}
	if object != nil {
		return object.Class, false, object, false
	}
	if selector == "copy" && receiver >= heapBase && receiver < stackBase+stackSize {
		r.copyBlock(receiver, func(copied uint64) { r.set(copied) })
		return "", false, nil, true
	}
	panic(fmt.Sprintf("unknown receiver %#x for %s", receiver, selector))
}
func (r *Runtime) messageGroup1(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "initWithMachServiceName:options:":
		object.Properties["serviceName"] = r.arg(2)
		r.set(receiver)
	case "_setQueue:":
		object.Properties["queue"] = r.arg(2)
		r.set(0)
	case "setRemoteObjectInterface:":
		object.Properties["interface"] = r.arg(2)
		r.set(0)
	case "setInterruptionHandler:", "setInvalidationHandler:":
		r.copyBlock(r.arg(2), func(block uint64) { object.Properties[selector] = block; r.set(0) })
	case "remoteObjectProxyWithErrorHandler:":
		r.copyBlock(r.arg(2), func(block uint64) {
			proxy := r.New("HostUnavailableProxy", nil)
			r.objects[proxy].Properties["errorBlock"] = block
			r.set(proxy)
		})
	case "resume", "invalidate", "setClass:forSelector:argumentIndex:ofReply:", "setClasses:forSelector:argumentIndex:ofReply:", "setInterface:forSelector:argumentIndex:ofReply:":
		if class != "NSXPCConnection" && class != "NSXPCInterface" {
			panic("unsupported message " + class + " " + selector)
		}
		r.set(0)
	case "addOperationWithBlock:":
		r.copyBlock(r.arg(2), func(block uint64) { r.queuePending(block, receiver); r.set(0) })
	case "lock", "unlock", "signal", "broadcast":
		if class != "NSCondition" && class != "NSLock" && class != "NSRecursiveLock" {
			panic("unsupported lock receiver " + class)
		}
		r.set(0)
	}
}
func (r *Runtime) messageGroup2(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "wait", "waitUntilDate:":
		if class != "NSCondition" || len(r.pending) == 0 {
			panic("guest condition has no runnable callback")
		}
		block := r.nextPending()
		if block == 0 {
			panic("all pending queues are suspended")
		}
		r.pendingCallback(block, func() { r.set(1) })
	case "createDirectoryAtURL:withIntermediateDirectories:attributes:error:", "createDirectoryAtPath:withIntermediateDirectories:attributes:error:":
		if r.arg(5) != 0 {
			r.write64(r.arg(5), r.New("NSError", map[string]uint64{"domain": r.New("NSString", "NSCocoaErrorDomain"), "code": r.New("NSNumber", int64(513)), "userInfo": r.New("NSDictionary", map[string]uint64{})}))
		}
		r.set(0)
	case "isWritableFileAtPath:", "fileExistsAtPath:", "fileExistsAtPath:isDirectory:":
		if selector == "fileExistsAtPath:isDirectory:" && r.arg(3) != 0 {
			_ = r.MemWrite(r.arg(3), []byte{0})
		}
		r.set(0)
	case "URLsForDirectory:inDomains:":
		if class != "NSFileManager" {
			panic("invalid file-manager receiver")
		}
		r.set(r.New("NSArray", []uint64{r.New("NSURL", "file:///hermes/cache/")}))
	case "URLForDirectory:inDomain:appropriateForURL:create:error:":
		r.set(r.New("NSURL", "file:///hermes/cache/"))
	case "threadDictionary":
		if object.Properties[selector] == 0 {
			object.Properties[selector] = r.New("NSMutableDictionary", map[string]uint64{})
		}
		r.set(object.Properties[selector])
	}
}
func (r *Runtime) messageGroup3(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "boolForKey:":
		value := object.Value.(map[string]uint64)[r.String(r.arg(2))]
		if value == 0 {
			r.set(0)
		} else {
			r.message(value, "boolValue", false)
		}
	case "operatingSystemVersion":
		major, minor, patch := productVersion(r.profile.ProductVersion)
		out, _ := r.engine.RegRead(unicorn.RegX0 + 8)
		r.write64(out, major)
		r.write64(out+8, minor)
		r.write64(out+16, patch)
	case "operatingSystemVersionString":
		r.set(r.New("NSString", fmt.Sprintf("Version %s (Build %s)", r.profile.ProductVersion, r.profile.ProductBuildVersion)))
	case "initWithTimeIntervalSince1970:":
		if class != "NSDate" {
			panic("unsupported date initializer")
		}
		bits, _ := r.engine.RegRead(40)
		seconds, fraction := math.Modf(math.Float64frombits(bits))
		object.Value = time.Unix(int64(seconds), int64(fraction*1e9)).UTC()
		r.set(receiver)
	case "initWithBytesNoCopy:length:encoding:freeWhenDone:":
		if !r.kindOf(class, "NSString") || (r.arg(4) != 4 && r.arg(4) != 1) || r.arg(3) > 1<<20 {
			panic("unsupported string buffer initialization")
		}
		data, err := r.engine.MemRead(r.arg(2), r.arg(3))
		if err != nil {
			panic(err)
		}
		object.Value = string(data)
		r.set(receiver)
	}
}
func (r *Runtime) messageGroup4(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "initWithBytesNoCopy:length:freeWhenDone:":
		if !r.kindOf(class, "NSData") || r.arg(3) > 1<<20 {
			panic("unsupported data buffer initialization")
		}
		data, err := r.engine.MemRead(r.arg(2), r.arg(3))
		if err != nil {
			panic(err)
		}
		object.Value = data
		r.set(receiver)
	case "timeIntervalSinceDate:":
		date := object.Value.(time.Time)
		other := r.objects[r.arg(2)].Value.(time.Time)
		_ = r.engine.RegWrite(40, math.Float64bits(date.Sub(other).Seconds()))
	case "timeIntervalSinceNow", "timeIntervalSince1970", "timeIntervalSinceReferenceDate":
		date := object.Value.(time.Time)
		seconds := float64(date.Unix()) + float64(date.Nanosecond())/1e9
		switch selector {
		case "timeIntervalSinceNow":
			seconds = time.Until(date).Seconds()
		case "timeIntervalSinceReferenceDate":
			seconds -= 978307200
		}
		_ = r.engine.RegWrite(40, math.Float64bits(seconds))
	case "localizedStringForKey:value:table:":
		if class != "NSBundle" {
			panic("unsupported localization receiver")
		}
		if value := r.arg(3); value != 0 && r.String(value) != "" {
			r.set(value)
		} else {
			r.set(r.arg(2))
		}
	}
}
func (r *Runtime) messageGroup5(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "localeIdentifier":
		r.set(r.New("NSString", "en_US"))
	case "languageCode":
		r.set(r.New("NSString", "en"))
	case "infoDictionary":
		if value := object.Properties["infoDictionary"]; value != 0 {
			r.set(value)
		} else {
			r.set(r.bundleInfo())
		}
	case "executableURL", "bundleURL":
		r.set(r.New("NSURL", "file:///hermes"))
	case "bundleIdentifier", "bundlePath", "processName", "environment":
		r.set(object.Properties[selector])
	case "objectForInfoDictionaryKey:":
		p := object.Properties["infoDictionary"]
		if p == 0 {
			p = r.bundleInfo()
		}
		info := r.objects[p].Value.(map[string]uint64)
		r.set(info[r.String(r.arg(2))])
	case "initWithCapacity:":
		switch {
		case class == "NSMutableString":
			object.Value = ""
		case strings.Contains(class, "Array"):
			object.Value = []uint64{}
		default:
			object.Value = map[string]uint64{}
		}
		r.set(receiver)
	case "appendFormat:":
		object.Value = r.String(receiver) + r.format(r.String(r.arg(2)))
		r.set(0)
	}
}
func (r *Runtime) messageGroup6(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "init":
		r.initializeCollectionValue(object, class)
		r.set(receiver)
	case "containsObject:":
		r.set(boolValue(r.collectionContains(object.Value.([]uint64), r.arg(2))))
	case "UUIDString":
		r.set(r.New("NSString", object.Value))
	case "initWithFormat:":
		object.Value = r.format(r.String(r.arg(2)))
		r.set(receiver)
	case "initWithFormat:locale:arguments:":
		object.Value = r.formatAt(r.String(r.arg(2)), r.arg(4))
		r.set(receiver)
	case "initWithString:":
		object.Value = r.String(r.arg(2))
		r.set(receiver)
	case "stringByAppendingPathComponent:":
		r.set(r.New("NSString", path.Join(r.String(receiver), r.String(r.arg(2)))))
	case "stringByDeletingPathExtension":
		v := r.String(receiver)
		r.set(r.New("NSString", strings.TrimSuffix(v, path.Ext(v))))
	}
}

func (r *Runtime) initializeCollectionValue(object *Object, class string) {
	if object.Value != nil {
		return
	}
	switch class {
	case "NSString", "NSMutableString":
		object.Value = ""
	case "NSCache", "NSDictionary", "NSMutableDictionary":
		object.Value = map[string]uint64{}
	case "NSArray", "NSMutableArray", "NSSet", "NSMutableSet", "NSOrderedSet", "NSMutableOrderedSet":
		object.Value = []uint64{}
	}
}

func (r *Runtime) collectionContains(items []uint64, wanted uint64) bool {
	for _, value := range items {
		if value == wanted {
			return true
		}
		left, right := r.objects[value], r.objects[wanted]
		if left != nil && right != nil && fmt.Sprint(left.Value) == fmt.Sprint(right.Value) {
			return true
		}
	}
	return false
}
func (r *Runtime) messageGroup7(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "componentsJoinedByString:":
		items := object.Value.([]uint64)
		parts := make([]string, len(items))
		for i, v := range items {
			parts[i] = r.String(v)
		}
		r.set(r.New("NSString", strings.Join(parts, r.String(r.arg(2)))))
	case "componentsSeparatedByString:":
		parts := strings.Split(r.String(receiver), r.String(r.arg(2)))
		items := make([]uint64, len(parts))
		for i, v := range parts {
			items[i] = r.New("NSString", v)
		}
		r.set(r.New("NSArray", items))
	}
}
func (r *Runtime) messageGroup8(receiver uint64, selector string, class string, object *Object) {
	if selector == "sortedArrayUsingComparator:" {
		items := append([]uint64(nil), object.Value.([]uint64)...)
		if len(items) > 4096 {
			panic("sort exceeds runtime budget")
		}
		block := r.arg(2)
		i, j := 1, 1
		var next func()
		next = func() {
			if i >= len(items) {
				r.set(r.New("NSArray", items))
				return
			}
			if j == 0 {
				i++
				j = i
				next()
				return
			}
			r.callback(block, []uint64{items[j-1], items[j]}, func() {
				if int64(r.arg(0)) > 0 {
					items[j-1], items[j] = items[j], items[j-1]
					j--
				} else {
					i++
					j = i
				}
				next()
			})
		}
		next()
	}
}
func (r *Runtime) messageGroup9(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "compare:":
		if date, ok := object.Value.(time.Time); ok {
			other := r.objects[r.arg(2)].Value.(time.Time)
			r.set(uint64(int64(date.Compare(other))))
			return
		}
		r.set(uint64(strings.Compare(r.String(receiver), r.String(r.arg(2)))))
	case "allObjects":
		r.set(r.New("NSArray", append([]uint64(nil), object.Value.([]uint64)...)))
	case "firstObject", "lastObject":
		items := object.Value.([]uint64)
		switch {
		case len(items) == 0:
			r.set(0)
		case selector == "firstObject":
			r.set(items[0])
		default:
			r.set(items[len(items)-1])
		}
	case "objectAtIndex:", "objectAtIndexedSubscript:":
		r.set(object.Value.([]uint64)[r.arg(2)])
	}
}

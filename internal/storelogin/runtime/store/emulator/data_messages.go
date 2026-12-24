package emulator

import (
	"fmt"
	"maps"
	"math"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *Runtime) messageGroup10(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "removeObjectsInArray:", "removeObject:":
		if r.arg(2) == 0 {
			r.set(0)
			return
		}
		remove := []uint64{r.arg(2)}
		if selector == "removeObjectsInArray:" {
			remove = r.objects[r.arg(2)].Value.([]uint64)
		}
		items := []uint64{}
		for _, v := range object.Value.([]uint64) {
			found := false
			for _, q := range remove {
				found = found || r.foundationEqual(v, q)
			}
			if !found {
				items = append(items, v)
			}
		}
		object.Value = items
		r.set(0)
	case "addObjectsFromArray:":
		object.Value = append(object.Value.([]uint64), r.objects[r.arg(2)].Value.([]uint64)...)
		r.set(0)
	}
}
func (r *Runtime) messageGroup11(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "removeObjectAtIndex:":
		items := object.Value.([]uint64)
		i := r.arg(2)
		if i >= uint64(len(items)) {
			panic("array removal index out of bounds")
		}
		items = append(items[:i], items[i+1:]...)
		object.Value = items
		r.set(0)
	case "addObject:":
		object.Value = append(object.Value.([]uint64), r.arg(2))
		r.set(0)
	case "path", "lastPathComponent":
		value := object.Value.(string)
		if class == "NSURL" {
			parsed, e := url.Parse(value)
			if e != nil {
				panic(e)
			}
			value = parsed.Path
		}
		if selector == "lastPathComponent" {
			value = path.Base(value)
		}
		r.set(r.New("NSString", value))
	case "absoluteString":
		r.set(r.New("NSString", object.Value.(string)))
	case "stringValue":
		r.set(r.New("NSString", fmt.Sprint(object.Value)))
	case "description":
		if !r.kindOf(class, "NSString") {
			panic("unsupported instance message " + methodKey(class, selector, false))
		}
		r.set(receiver)
	}
}
func (r *Runtime) messageGroup12(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "lowercaseString":
		r.set(r.New("NSString", strings.ToLower(r.String(receiver))))
	case "uppercaseString":
		r.set(r.New("NSString", strings.ToUpper(r.String(receiver))))
	case "appendString:":
		object.Value = r.String(receiver) + r.String(r.arg(2))
		r.set(0)
	case "stringByAppendingString:":
		r.set(r.New("NSString", r.String(receiver)+r.String(r.arg(2))))
	case "initWithDomain:code:userInfo:":
		object.Value = map[string]uint64{"domain": r.arg(2), "code": r.New("NSNumber", int64(r.arg(3))), "userInfo": r.arg(4)}
		r.set(receiver)
	case "copy":
		if entry := r.lookup(class, "copyWithZone:", false); entry != 0 {
			_ = r.engine.RegWrite(unicorn.RegX2, 0)
			r.jump(entry, receiver, "copyWithZone:")
		} else {
			r.set(r.foundationCopy(receiver, false))
		}
	case "retain", "autorelease", "copyWithZone:":
		r.set(receiver)
	case "mutableCopy", "mutableCopyWithZone:":
		if d, ok := object.Value.(map[string]uint64); ok {
			copied := map[string]uint64{}
			maps.Copy(copied, d)
			r.set(r.New("NSMutableDictionary", copied))
		} else {
			r.set(r.New(class, object.Value))
		}
	}
}
func (r *Runtime) messageGroup13(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "release":
		r.set(0)
	case "class":
		r.set(r.classes[class].Address)
	case "isKindOfClass:":
		r.set(boolValue(r.kindOf(class, r.classNames[r.arg(2)])))
	case "isEqualToDate:", "isEqual:", "isEqualToString:", "isEqualToDictionary:", "isEqualToArray:":
		r.set(boolValue(r.foundationEqual(receiver, r.arg(2))))
	case "length", "count":
		switch v := object.Value.(type) {
		case string:
			r.set(uint64(len(v)))
		case []byte:
			r.set(uint64(len(v)))
		case []uint64:
			r.set(uint64(len(v)))
		case map[string]uint64:
			r.set(uint64(len(v)))
		default:
			panic("count of " + class)
		}
	case "valueForKey:", "__swift_objectForKeyedSubscript:", "objectForKey:", "objectForKeyedSubscript:":
		d, ok := object.Value.(map[string]uint64)
		if !ok {
			panic("dictionary access on " + class)
		}
		r.set(d[r.collectionKey(r.arg(2))])
	}
}
func (r *Runtime) messageGroup14(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "setObject:forKey:cost:", "setValue:forKey:", "setObject:forKey:", "setObject:forKeyedSubscript:":
		d, ok := object.Value.(map[string]uint64)
		if !ok {
			panic("dictionary mutation on " + class)
		}
		key := r.collectionKey(r.arg(3))
		if r.arg(2) == 0 {
			delete(d, key)
		} else {
			d[key] = r.arg(2)
		}
		r.set(0)
	}
}
func (r *Runtime) messageGroup15(receiver uint64, selector string, class string, object *Object) {
	if selector == "countByEnumeratingWithState:objects:count:" {
		state, buffer, limit := r.arg(2), r.arg(3), r.arg(4)
		if limit > 100000 {
			panic("enumeration limit too large")
		}
		var items []uint64
		switch v := object.Value.(type) {
		case []uint64:
			items = v
		case map[string]uint64:
			keys := make([]string, 0, len(v))
			for k := range v {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				items = append(items, r.New("NSString", k))
			}
		default:
			panic("invalid collection")
		}
		index := r.read64(state)
		if index >= uint64(len(items)) {
			r.set(0)
			return
		}
		count := min(limit, uint64(len(items))-index)
		for i := range count {
			r.write64(buffer+i*8, items[index+i])
		}
		if object.Properties == nil {
			object.Properties = map[string]uint64{}
		}
		if object.Properties["mutationCounter"] == 0 {
			object.Properties["mutationCounter"] = r.alloc(8)
		}
		r.write64(state, index+count)
		r.write64(state+8, buffer)
		r.write64(state+16, object.Properties["mutationCounter"])
		r.set(count)
	}
}
func (r *Runtime) messageGroup16(receiver uint64, selector string, class string, object *Object) {
	if selector == "enumerateKeysAndObjectsUsingBlock:" {
		d := object.Value.(map[string]uint64)
		keys := make([]string, 0, len(d))
		for k := range d {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		block := r.arg(2)
		stop := r.alloc(8)
		index := 0
		var next func()
		next = func() {
			if index == len(keys) || r.read64(stop) != 0 {
				r.set(0)
				return
			}
			key := keys[index]
			index++
			r.callback(block, []uint64{r.New("NSString", key), d[key], stop}, next)
		}
		next()
	}
}
func (r *Runtime) messageGroup17(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "allValues":
		d := object.Value.(map[string]uint64)
		keys := make([]string, 0, len(d))
		for k := range d {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		items := make([]uint64, 0, len(d))
		for _, k := range keys {
			items = append(items, d[k])
		}
		r.set(r.New("NSArray", items))
	case "allKeys":
		d := object.Value.(map[string]uint64)
		keys := make([]string, 0, len(d))
		for k := range d {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		a := make([]uint64, len(keys))
		for i, k := range keys {
			a[i] = r.New("NSString", k)
		}
		r.set(r.New("NSArray", a))
	}
}
func (r *Runtime) messageGroup18(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "doubleValue", "floatValue":
		var value float64
		switch v := object.Value.(type) {
		case float64:
			value = v
		case int64:
			value = float64(v)
		case bool:
			value = float64(boolValue(v))
		case string:
			value, _ = strconv.ParseFloat(v, 64)
		default:
			panic("unsupported numeric conversion")
		}
		bits := math.Float64bits(value)
		if selector == "floatValue" {
			bits = uint64(math.Float32bits(float32(value)))
		}
		_ = r.engine.RegWrite(40, bits)
	case "integerValue", "intValue", "longLongValue", "unsignedIntegerValue", "unsignedLongLongValue", "boolValue":
		var value int64
		switch v := object.Value.(type) {
		case float64:
			value = int64(v)
			if selector == "boolValue" {
				value = int64(boolValue(v != 0))
			}
		case int64:
			value = v
		case string:
			value, _ = strconv.ParseInt(v, 10, 64)
		case bool:
			if v {
				value = 1
			}
		}
		r.set(uint64(value))
	}
}
func (r *Runtime) messageGroup19(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "localizedDescription", "localizedFailureReason", "localizedRecoverySuggestion":
		if !r.kindOf(class, "NSError") {
			panic("unsupported localized error receiver")
		}
		fields := object.Value.(map[string]uint64)
		key := map[string]string{"localizedDescription": "NSLocalizedDescription", "localizedFailureReason": "NSLocalizedFailureReason", "localizedRecoverySuggestion": "NSLocalizedRecoverySuggestion"}[selector]
		var value uint64
		if info := r.objects[fields["userInfo"]]; info != nil {
			value = info.Value.(map[string]uint64)[key]
		}
		if value == 0 && selector == "localizedDescription" {
			value = r.New("NSString", fmt.Sprintf("%s error %d", r.String(fields["domain"]), r.objects[fields["code"]].Value))
		}
		r.set(value)
	case "domain", "userInfo", "code":
		d := object.Value.(map[string]uint64)
		value := d[selector]
		if selector == "code" {
			value = uint64(r.objects[value].Value.(int64))
		}
		r.set(value)
	case "cStringUsingEncoding:", "UTF8String":
		v := r.String(receiver)
		addr := r.alloc(uint64(len(v) + 1))
		_ = r.MemWrite(addr, append([]byte(v), 0))
		r.set(addr)
	}
}

package emulator

import (
	"bytes"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *Runtime) responds(receiver uint64, selector string) bool {
	if receiver == 0 {
		return false
	}
	class, meta := r.classNames[receiver]
	object := r.objects[receiver]
	if !meta {
		if object == nil {
			return false
		}
		class = object.Class
	}
	if r.lookup(class, selector, meta) != 0 {
		return true
	}
	if meta {
		return selector == "class" || selector == "alloc" || selector == "new"
	}
	switch selector {
	case "class", "retain", "release", "autorelease", "copy", "mutableCopy", "isKindOfClass:", "isEqual:", "respondsToSelector:":
		return true
	}
	return respondsToFoundationValue(object.Value, selector)
}

func respondsToFoundationValue(value any, selector string) bool {
	switch value.(type) {
	case string:
		switch selector {
		case "length", "isEqualToString:", "hasPrefix:", "UTF8String", "integerValue", "intValue", "longLongValue", "unsignedIntegerValue", "unsignedLongLongValue", "boolValue":
			return true
		}
	case int64:
		switch selector {
		case "integerValue", "intValue", "longLongValue", "unsignedIntegerValue", "unsignedLongLongValue", "boolValue":
			return true
		}
	case map[string]uint64:
		switch selector {
		case "count", "objectForKey:", "objectForKeyedSubscript:", "allKeys", "setObject:forKey:", "setObject:forKeyedSubscript:":
			return true
		}
	case []uint64, []byte:
		return selector == "count" || selector == "length"
	}
	return false
}

func (r *Runtime) format(format string) string {
	sp, _ := r.engine.RegRead(unicorn.RegSP)
	return r.formatAt(format, sp)
}
func (r *Runtime) formatAt(format string, sp uint64) string {
	offset := uint64(0)
	var result strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			result.WriteByte(format[i])
			continue
		}
		i++
		if i >= len(format) {
			panic("incomplete format")
		}
		if format[i] == '%' {
			result.WriteByte('%')
			continue
		}
		width, next := formatWidth(format, i)
		i = next
		if i >= len(format) {
			panic("invalid format")
		}
		value := r.read64(sp + offset)
		offset += 8
		result.WriteString(r.formatValue(format[i], width, value, format))
	}
	return result.String()
}

func formatWidth(format string, index int) (string, int) {
	start := index
	for index < len(format) && format[index] >= '0' && format[index] <= '9' {
		index++
	}
	width := format[start:index]
	for index < len(format) && (format[index] == 'l' || format[index] == 'z') {
		index++
	}
	return width, index
}

func (r *Runtime) formatValue(kind byte, width string, value uint64, format string) string {
	switch kind {
	case '@':
		if value == 0 {
			return "(null)"
		}
		if obj := r.objects[value]; obj != nil {
			return fmt.Sprint(obj.Value)
		}
		if class := r.classNames[value]; class != "" {
			return class
		}
		panic(fmt.Sprintf("unknown format object %#x", value))
	case 'd', 'i':
		return strconv.FormatInt(int64(value), 10)
	case 'u':
		return strconv.FormatUint(value, 10)
	case 'x', 'X', 'p':
		return fmt.Sprintf("%"+width+string(kind), value)
	case 's':
		return r.cstring(value)
	default:
		panic("unsupported format " + format)
	}
}

func (r *Runtime) bundle() uint64 {
	obj := r.New("NSBundle", nil)
	r.objects[obj].Properties = map[string]uint64{"bundleIdentifier": r.New("NSString", "me.majd.hermes"), "bundlePath": r.New("NSString", "/hermes")}
	return obj
}
func (r *Runtime) bundleInfo() uint64 {
	return r.New("NSDictionary", map[string]uint64{"CFBundleIdentifier": r.New("NSString", "me.majd.hermes"), "CFBundleVersion": r.New("NSString", "1.0"), "CFBundleExecutable": r.New("NSString", "hermes"), "CFBundleName": r.New("NSString", "hermes")})
}

func productVersion(value string) (uint64, uint64, uint64) {
	parts := strings.Split(value, ".")
	values := [3]uint64{}
	for index := 0; index < len(parts) && index < len(values); index++ {
		values[index], _ = strconv.ParseUint(parts[index], 10, 64)
	}
	return values[0], values[1], values[2]
}

func (r *Runtime) foundationCopy(receiver uint64, mutable bool) uint64 {
	obj := r.objects[receiver]
	switch obj.Class {
	case "NSArray", "NSMutableArray", "NSSet", "NSMutableSet":
		class := "NSArray"
		if strings.Contains(obj.Class, "Set") {
			class = "NSSet"
		}
		if mutable {
			class = "NSMutable" + strings.TrimPrefix(class, "NS")
		}
		return r.New(class, append([]uint64(nil), obj.Value.([]uint64)...))
	case "NSDictionary", "NSMutableDictionary":
		class := "NSDictionary"
		if mutable {
			class = "NSMutableDictionary"
		}
		d := map[string]uint64{}
		maps.Copy(d, obj.Value.(map[string]uint64))
		return r.New(class, d)
	case "NSMutableString":
		return r.New("NSString", obj.Value)
	default:
		return receiver
	}
}

// copyItems copies each immediate value, using its native copyWithZone: when
// available. Nested collection contents remain shared, as in Foundation.
func (r *Runtime) initializeDictionary(receiver, source uint64, copyItems bool) {
	values := map[string]uint64{}
	maps.Copy(values, r.objects[source].Value.(map[string]uint64))
	r.objects[receiver].Value = values
	if !copyItems {
		r.set(receiver)
		return
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	index := 0
	var next func()
	next = func() {
		for index < len(keys) {
			key := keys[index]
			value := values[key]
			index++
			if entry := r.lookup(r.objects[value].Class, "copyWithZone:", false); entry != 0 {
				r.callbackFunction(entry, []uint64{value, r.selector("copyWithZone:"), 0}, func() {
					values[key] = r.arg(0)
					next()
				})
				return
			}
			values[key] = r.foundationCopy(value, false)
		}
		r.set(receiver)
	}
	next()
}

func (r *Runtime) collectionKey(address uint64) string {
	if obj := r.objects[address]; obj != nil {
		switch v := obj.Value.(type) {
		case string:
			return v
		case int64:
			return fmt.Sprintf("#number:%d", v)
		}
	}
	return fmt.Sprintf("#object:%x", address)
}

func (r *Runtime) foundationEqual(a, b uint64) bool {
	if a == b {
		return true
	}
	x, y := r.objects[a], r.objects[b]
	if x == nil || y == nil {
		return false
	}
	return r.foundationValueEqual(x.Value, y.Value)
}

func (r *Runtime) foundationValueEqual(left, right any) bool {
	if values, ok := left.([]uint64); ok {
		return r.foundationSliceEqual(values, right)
	}
	if values, ok := left.(map[string]uint64); ok {
		return r.foundationMapEqual(values, right)
	}
	switch v := left.(type) {
	case time.Time:
		w, ok := right.(time.Time)
		return ok && v.Equal(w)
	case string:
		w, ok := right.(string)
		return ok && v == w
	case int64:
		switch w := right.(type) {
		case int64:
			return v == w
		case bool:
			return v == int64(boolValue(w))
		}
	case bool:
		switch w := right.(type) {
		case int64:
			return int64(boolValue(v)) == w
		case bool:
			return v == w
		}
	case []byte:
		w, ok := right.([]byte)
		return ok && bytes.Equal(v, w)
	}
	return false
}

func (r *Runtime) foundationSliceEqual(left []uint64, right any) bool {
	values, ok := right.([]uint64)
	if !ok || len(left) != len(values) {
		return false
	}
	for index, value := range left {
		if !r.foundationEqual(value, values[index]) {
			return false
		}
	}
	return true
}

func (r *Runtime) foundationMapEqual(left map[string]uint64, right any) bool {
	values, ok := right.(map[string]uint64)
	if !ok || len(left) != len(values) {
		return false
	}
	for key, value := range left {
		other, found := values[key]
		if !found || !r.foundationEqual(value, other) {
			return false
		}
	}
	return true
}

func characterSetContains(set *Object, c rune) bool {
	chars := set.Value.(string)
	match := strings.ContainsRune(chars, c)
	if chars == "0123456789" {
		match = unicode.IsDigit(c)
	}
	if set.Properties["inverted"] != 0 {
		match = !match
	}
	return match
}

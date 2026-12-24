package emulator

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"maps"
	"strings"
	"unicode/utf16"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *Runtime) messageGroup20(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "dataUsingEncoding:":
		var data []byte
		switch r.arg(2) {
		case 4:
			data = []byte(r.String(receiver))
		case 10:
			words := utf16.Encode([]rune(r.String(receiver)))
			data = make([]byte, 2+len(words)*2)
			binary.LittleEndian.PutUint16(data, 0xfeff)
			for index, word := range words {
				binary.LittleEndian.PutUint16(data[2+index*2:], word)
			}
		default:
			panic(fmt.Sprintf("unsupported string encoding %d", r.arg(2)))
		}
		r.set(r.New("NSData", data))
	case "base64EncodedStringWithOptions:":
		if !r.kindOf(class, "NSData") {
			panic("base64 encoding on " + class)
		}
		r.set(r.New("NSString", base64.StdEncoding.EncodeToString(object.Value.([]byte))))
	case "removeAllObjects":
		switch object.Value.(type) {
		case []uint64:
			object.Value = []uint64{}
		case map[string]uint64:
			object.Value = map[string]uint64{}
		default:
			panic("removeAllObjects on " + class)
		}
		r.set(0)
	case "removeObjectForKey:":
		delete(object.Value.(map[string]uint64), r.collectionKey(r.arg(2)))
		r.set(0)
	}
}
func (r *Runtime) messageGroup21(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "addEntriesFromDictionary:":
		maps.Copy(object.Value.(map[string]uint64), r.objects[r.arg(2)].Value.(map[string]uint64))
		r.set(0)
	case "initWithArray:":
		object.Value = append([]uint64(nil), r.objects[r.arg(2)].Value.([]uint64)...)
		r.set(receiver)
	case "initWithDictionary:":
		d := map[string]uint64{}
		maps.Copy(d, r.objects[r.arg(2)].Value.(map[string]uint64))
		object.Value = d
		r.set(receiver)
	case "initWithDictionary:copyItems:":
		r.initializeDictionary(receiver, r.arg(2), r.arg(3) != 0)
	}
}
func (r *Runtime) messageGroup22(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "rangeOfString:options:", "rangeOfString:":
		value, needle := r.String(receiver), r.String(r.arg(2))
		options := uint64(0)
		if selector == "rangeOfString:options:" {
			options = r.arg(3)
		}
		if options&1 != 0 {
			value, needle = strings.ToLower(value), strings.ToLower(needle)
		}
		index := strings.Index(value, needle)
		if options&4 != 0 {
			index = strings.LastIndex(value, needle)
		}
		start, length := uint64(0x7fffffffffffffff), uint64(0)
		if index >= 0 {
			start = uint64(len(utf16.Encode([]rune(value[:index]))))
			length = uint64(len(utf16.Encode([]rune(needle))))
		}
		r.set(start)
		_ = r.engine.RegWrite(unicorn.RegX1, length)
	case "invertedSet":
		set := r.New("NSCharacterSet", object.Value)
		r.objects[set].Properties["inverted"] = 1 - object.Properties["inverted"]
		r.set(set)
	case "stringByTrimmingCharactersInSet:":
		set := r.objects[r.arg(2)]
		r.set(r.New("NSString", strings.TrimFunc(r.String(receiver), func(c rune) bool { return characterSetContains(set, c) })))
	}
}
func (r *Runtime) messageGroup23(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "rangeOfCharacterFromSet:", "rangeOfCharacterFromSet:options:":
		set := r.objects[r.arg(2)]
		options := uint64(0)
		if selector == "rangeOfCharacterFromSet:options:" {
			options = r.arg(3)
		}
		start, length := uint64(0x7fffffffffffffff), uint64(0)
		offset := uint64(0)
		for _, c := range r.String(receiver) {
			n := uint64(len(utf16.Encode([]rune{c})))
			if characterSetContains(set, c) {
				start, length = offset, n
				if options&4 == 0 {
					break
				}
			}
			offset += n
		}
		r.set(start)
		_ = r.engine.RegWrite(unicorn.RegX1, length)
	}
}
func (r *Runtime) messageGroup24(receiver uint64, selector string, class string, object *Object) {
	switch selector {
	case "substringFromIndex:", "substringToIndex:", "substringWithRange:":
		value := utf16.Encode([]rune(r.String(receiver)))
		start, end := uint64(0), uint64(len(value))
		switch selector {
		case "substringFromIndex:":
			start = r.arg(2)
		case "substringToIndex:":
			end = r.arg(2)
		case "substringWithRange:":
			start = r.arg(2)
			end = start + r.arg(3)
		}
		if end > uint64(len(value)) || start > end {
			panic("substring range exceeds string")
		}
		r.set(r.New("NSString", string(utf16.Decode(value[start:end]))))
	case "hasSuffix:":
		r.set(boolValue(strings.HasSuffix(r.String(receiver), r.String(r.arg(2)))))
	case "containsString:":
		r.set(boolValue(strings.Contains(r.String(receiver), r.String(r.arg(2)))))
	case "caseInsensitiveCompare:":
		r.set(uint64(strings.Compare(strings.ToLower(r.String(receiver)), strings.ToLower(r.String(r.arg(2))))))
	case "hasPrefix:":
		r.set(boolValue(strings.HasPrefix(r.String(receiver), r.String(r.arg(2)))))
	}
}

package emulator

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/majd/hermes/internal/sap/unicorn"
	"golang.org/x/text/unicode/norm"
)

func (r *Runtime) swiftSymbolGroup2(name string) bool {
	if name == "swift_dynamicCast" {
		r.swiftDynamicCast()
	}
	return true
}
func (r *Runtime) swiftDynamicCast() {
	destination, source, sourceType, targetType := r.arg(0), r.arg(1), r.arg(2), r.arg(3)
	switch {
	case sourceType == r.profile.Symbols["$ss11AnyHashableVN"] && targetType == r.profile.Symbols["$sSSN"]:
		if r.read64(source+24) != r.profile.Bridges["anyHashableStringMetadata"] {
			panic("unsupported AnyHashable cast box")
		}
		sourceType = targetType
	case sourceType == r.profile.Symbols["$sypN"]+8:
		sourceType = r.read64(source + 24)
	}
	switch {
	case sourceType == targetType:
		size := r.read64(r.read64(sourceType-8) + 64)
		if size > 24 {
			panic("unsupported Swift cast value size")
		}
		data, err := r.engine.MemRead(source, size)
		if err != nil {
			panic(err)
		}
		if err = r.MemWrite(destination, data); err != nil {
			panic(err)
		}
		r.set(1)
	case targetType == r.profile.Symbols["$sSSN"] && (sourceType == r.profile.Symbols["$sSiN"] || sourceType == r.profile.Symbols["$sSbN"] || sourceType == r.profile.Symbols["$sSdN"]) && r.arg(4)&1 == 0:
		r.set(0)
	default:
		panic(fmt.Sprintf("unsupported Swift cast metadata %#x -> %#x flags=%d", sourceType, targetType, r.arg(4)))
	}
}
func (r *Runtime) swiftSymbolGroup3(name string) bool {
	switch name {
	case "$ss17CodingUserInfoKeyVwCP", "$sSSwCP", "$sSSwcp", "$sSSwca":
		data, err := r.engine.MemRead(r.arg(1), 16)
		if err != nil {
			panic(err)
		}
		if err = r.MemWrite(r.arg(0), data); err != nil {
			panic(err)
		}
	case "$ss11AnyHashableVwxx", "$sSSwxx":
	case "$ss11AnyHashableVwcp", "$ss11AnyHashableVwca":
		if r.read64(r.arg(1)+24) != r.profile.Bridges["anyHashableStringMetadata"] {
			panic("unsupported AnyHashable copy layout")
		}
		data, err := r.engine.MemRead(r.arg(1), 40)
		if err != nil {
			panic(err)
		}
		if err = r.MemWrite(r.arg(0), data); err != nil {
			panic(err)
		}
	case "$sSD10FoundationE36_unconditionallyBridgeFromObjectiveCySDyxq_GSo12NSDictionaryCSgFZ":
		if !r.supportsDictionaryBridge() {
			panic(fmt.Sprintf("unsupported dictionary bridge metadata %#x/%#x", r.arg(1), r.arg(2)))
		}
		r.set(r.bridgeDictionaryToSwift(r.arg(0), r.arg(1), r.arg(2)))
	case "$sSo13os_log_type_ta0A0E5errorABvgZ":
		r.set(16)
	case "$sSo13os_log_type_ta0A0E5faultABvgZ":
		r.set(17)
	case "$sSo13os_log_type_ta0A0E4infoABvgZ":
		r.set(1)
	}
	return true
}

func (r *Runtime) supportsDictionaryBridge() bool {
	key, value := r.arg(1), r.arg(2)
	keySupported := key == r.profile.Symbols["$sSSN"] || key == r.profile.Symbols["$ss11AnyHashableVN"]
	valueSupported := value == r.profile.Symbols["$sypN"]+8 || value == r.profile.Symbols["$sSSN"]
	return keySupported && valueSupported
}

func (r *Runtime) swiftSymbolGroup4(name string) bool {
	switch name {
	case "$sSo13os_log_type_ta0A0E5debugABvgZ":
		r.set(2)
	case "$sSo13os_log_type_ta0A0E7defaultABvgZ":
		r.set(0)
	case "$sSS6appendyySSF":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		value := r.swiftString(r.read64(self), r.read64(self+8)) + r.swiftString(r.arg(0), r.arg(1))
		r.returnSwiftString(value)
		r.write64(self, r.arg(0))
		r.write64(self+8, r.arg(1))
	case "$ss9_typeName_9qualifiedSSypXp_SbtF":
		name := r.classNames[r.arg(0)]
		if name == "" && r.read64(r.arg(0)) == 0x305 {
			name = r.classNames[r.read64(r.arg(0)+8)]
		}
		if name == "" {
			panic(fmt.Sprintf("unprepared Swift type name %#x", r.arg(0)))
		}
		r.returnSwiftString(name)
	}
	return true
}
func (r *Runtime) swiftSymbolGroup5(name string) bool {
	if name == "$ss9TaskLocalC12wrappedValueAByxGx_tcfc" {
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		metadata := r.read64(self)
		valueType := r.read64(metadata + 80)
		size := r.read64(r.read64(valueType-8) + 64)
		if size > r.allocations[self]-16 {
			panic("TaskLocal value exceeds allocation")
		}
		data, err := r.engine.MemRead(r.arg(0), size)
		if err != nil {
			panic(err)
		}
		if err = r.MemWrite(self+16, data); err != nil {
			panic(err)
		}
		r.objects[self] = &Object{Class: "HostSwiftTaskLocal", Properties: map[string]uint64{"valueSize": size, "defaultValue": self + 16}}
		r.set(self)
	}
	return true
}
func (r *Runtime) swiftSymbolGroup6(name string) bool {
	switch name {
	case "$ss9TaskLocalC3getxyF", "$ss9TaskLocalC12wrappedValuexvg":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		obj := r.objects[self]
		if obj == nil {
			panic("unknown TaskLocal")
		}
		out, _ := r.engine.RegRead(unicorn.RegX0 + 8)
		source := r.taskLocalValue(self)
		if source == 0 {
			source = obj.Properties["defaultValue"]
		}
		data, err := r.engine.MemRead(source, obj.Properties["valueSize"])
		if err != nil {
			panic(err)
		}
		if err = r.MemWrite(out, data); err != nil {
			panic(err)
		}
	case "$sSo9OS_os_logC0B0E9subsystem8categoryABSS_SStcfC":
		r.set(r.New("HostOSLog", nil))
	}
	return true
}
func (r *Runtime) swiftSymbolGroup7(name string) bool {
	switch name {
	case "$s10Foundation10URLRequestV8setValue_18forHTTPHeaderFieldySSSg_SStF":
		copied := r.mutableSwiftRequest()
		object := r.objects[copied]
		if object.Properties["allHTTPHeaderFields"] == 0 {
			object.Properties["allHTTPHeaderFields"] = r.New("NSMutableDictionary", map[string]uint64{})
		}
		fields := r.objects[object.Properties["allHTTPHeaderFields"]].Value.(map[string]uint64)
		key := http.CanonicalHeaderKey(r.swiftString(r.arg(2), r.arg(3)))
		if r.arg(1) == 0 {
			delete(fields, key)
		} else {
			fields[key] = r.New("NSString", r.swiftString(r.arg(0), r.arg(1)))
		}
	case "swift_initWithCopy_strong", "swift_initWithTake_strong", "swift_assignWithCopy_strong", "swift_assignWithTake_strong":
		r.write64(r.arg(0), r.read64(r.arg(1)))
	case "$s10Foundation3URLV14absoluteStringSSvg":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		r.returnSwiftString(r.String(r.read64(self)))
	case "$s10Foundation10URLRequestV3urlAA3URLVSgvg":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		object := r.objects[r.read64(self)]
		if object == nil {
			panic("invalid Swift URLRequest value")
		}
		out, _ := r.engine.RegRead(unicorn.RegX0 + 8)
		r.write64(out, object.Properties["URL"])
		r.write64(out+8, 0)
	}
	return true
}
func (r *Runtime) swiftSymbolGroup8(name string) bool {
	switch name {
	case "swift_getSingletonMetadata":
		value := r.profile.SwiftSingletons[strconv.FormatUint(r.arg(1), 10)]
		if value == 0 {
			panic(fmt.Sprintf("unprepared singleton metadata %#x", r.arg(1)))
		}
		r.set(value)
		_ = r.engine.RegWrite(unicorn.RegX1, 0)
	case "$s10Foundation22_convertErrorToNSErrorySo0E0Cs0C0_pF":
		value := r.arg(0)
		for range 16 {
			object := r.objects[value]
			if object == nil {
				panic("unknown Swift error value")
			}
			if r.kindOf(object.Class, "NSError") {
				r.set(value)
				return true
			}
			if object.Class != "HostSwiftError" || object.Properties["metadata"] != r.profile.SwiftTypes[strconv.FormatUint(0x1a2e1c7fa, 10)] {
				panic(fmt.Sprintf("unsupported Swift error bridge %s metadata %#x", object.Class, object.Properties["metadata"]))
			}
			value = r.read64(object.Properties["value"])
		}
		panic("recursive Swift error box")
	}
	return true
}
func (r *Runtime) swiftSymbolGroup9(name string) bool {
	switch name {
	case "$ss38_bridgeAnythingNonVerbatimToObjectiveCyyXlxnlF":
		source, metadata := r.arg(0), r.arg(1)
		switch metadata {
		case r.profile.Symbols["$sSSN"]:
			r.set(r.New("NSString", r.swiftString(r.read64(source), r.read64(source+8))))
		case r.profile.Symbols["$sSiN"]:
			r.set(r.New("NSNumber", int64(r.read64(source))))
		default:
			panic(fmt.Sprintf("unsupported nonverbatim bridge metadata %#x", metadata))
		}
	case "$sSD10FoundationE19_bridgeToObjectiveCSo12NSDictionaryCyF":
		r.set(r.bridgeDictionaryToObjC(r.arg(0), r.arg(1), r.arg(2)))
	case "$sSS4hash4intoys6HasherVz_tF":
		value := norm.NFC.String(r.swiftString(r.arg(1), r.arg(2)))
		r.hashBytes(r.arg(0), append([]byte(value), 255))
	}
	return true
}
func (r *Runtime) swiftSymbolGroup10(name string) bool {
	switch name {
	case "swift_allocError":
		metadata, witness, source := r.arg(0), r.arg(1), r.arg(2)
		size := r.read64(r.read64(metadata-8) + 64)
		if size > 1<<20 {
			panic("Swift error exceeds budget")
		}
		value := r.alloc(size)
		box := r.New("HostSwiftError", nil)
		r.objects[box].Properties = map[string]uint64{"metadata": metadata, "witness": witness, "value": value}
		if source != 0 {
			data, err := r.engine.MemRead(source, size)
			if err != nil {
				panic(err)
			}
			if err = r.MemWrite(value, data); err != nil {
				panic(err)
			}
		}
		r.set(box)
		_ = r.engine.RegWrite(unicorn.RegX1, value)
	case "swift_getErrorValue":
		box := r.objects[r.arg(0)]
		if box == nil || box.Class != "HostSwiftError" {
			panic("unsupported unboxed Swift error")
		}
		out := r.arg(2)
		r.write64(out, box.Properties["value"])
		r.write64(out+8, box.Properties["metadata"])
		r.write64(out+16, box.Properties["witness"])
	case "swift_errorRetain", "swift_errorRelease", "swift_willThrow":
	}
	return true
}

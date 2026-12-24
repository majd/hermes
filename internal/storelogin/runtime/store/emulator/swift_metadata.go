package emulator

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"

	"github.com/majd/hermes/internal/sap/unicorn"
)

func (r *Runtime) swiftSymbolGroup11(name string) bool {
	switch name {
	case "$s10Foundation10URLRequestV36_unconditionallyBridgeFromObjectiveCyACSo12NSURLRequestCSgFZ":
		value := r.arg(0)
		if obj := r.objects[value]; obj == nil || !r.kindOf(obj.Class, "NSURLRequest") {
			panic("invalid Swift request bridge input")
		}
		out, _ := r.engine.RegRead(unicorn.RegX0 + 8)
		r.write64(out, value)
	case "$s10Foundation10URLRequestV19_bridgeToObjectiveCSo12NSURLRequestCyF":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		r.set(r.read64(self))
	case "$sScPwst":
		if r.arg(2) != 1 || r.arg(1) > 1 {
			panic("unsupported task priority optional tag")
		}
		size := r.read64(r.read64(r.arg(3)-8) + 64)
		if size != 1 {
			panic("unexpected priority size")
		}
		if err := r.MemWrite(r.arg(0)+size, []byte{byte(r.arg(1))}); err != nil {
			panic(err)
		}
	case "$sScPwet":
		size := r.read64(r.read64(r.arg(2)-8) + 64)
		data, err := r.engine.MemRead(r.arg(0)+size, 1)
		if err != nil {
			panic(err)
		}
		r.set(uint64(data[0]))
	}
	return true
}
func (r *Runtime) swiftSymbolGroup12(name string) bool {
	switch name {
	case "$s10Foundation3URLV06isFileB0Sbvg":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		u, err := url.Parse(r.String(r.read64(self)))
		if err != nil {
			panic(err)
		}
		r.set(boolValue(u.Scheme == "file"))
	case "$s10Foundation3URLV19_bridgeToObjectiveCSo5NSURLCyF":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		r.set(r.read64(self))
	case "$sSqwta", "$sSqwca", "$sSqwcp", "$sSqwtk", "swift_cvw_initWithCopy", "swift_cvw_assignWithCopy", "swift_cvw_initWithTake", "swift_cvw_assignWithTake":
		size := r.read64(r.read64(r.arg(2)-8) + 64)
		if size > 1024 {
			panic("Swift value copy exceeds budget")
		}
		data, err := r.engine.MemRead(r.arg(1), size)
		if err != nil {
			panic(err)
		}
		if err = r.MemWrite(r.arg(0), data); err != nil {
			panic(err)
		}
	case "$s10Foundation3URLVwst":
		if r.arg(2) != 1 || r.arg(1) > 1 {
			panic("unsupported URL optional tag")
		}
		if r.arg(1) == 1 {
			r.write64(r.arg(0), 0)
			r.write64(r.arg(0)+8, 0)
		}
	}
	return true
}
func (r *Runtime) swiftSymbolGroup13(name string) bool {
	switch name {
	case "$s10Foundation3URLVwet":
		if r.arg(1) != 1 {
			panic("unsupported URL optional tag")
		}
		r.set(boolValue(r.read64(r.arg(0)) == 0))
	case "$s10Foundation3URLV9appending10components13directoryHintACxd_AC09DirectoryF0OtSyRzlF", "$s10Foundation3URLV6append10components13directoryHintyxd_AC09DirectoryF0OtSyRzlF":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		array := r.arg(0)
		count := r.read64(array + 16)
		if count > 32 {
			panic("URL component count exceeds budget")
		}
		value := r.String(r.read64(self))
		for i := range count {
			p := array + 32 + i*16
			component := r.swiftString(r.read64(p), r.read64(p+8))
			var err error
			value, err = url.JoinPath(value, component)
			if err != nil {
				panic(err)
			}
		}
		if strings.Contains(name, "9appending") {
			self, _ = r.engine.RegRead(unicorn.RegX0 + 8)
		}
		r.write64(self, r.New("NSURL", value))
		r.write64(self+8, 0)
	}
	return true
}
func (r *Runtime) swiftSymbolGroup14(name string) bool {
	switch name {
	case "$s10Foundation3URLV36_unconditionallyBridgeFromObjectiveCyACSo5NSURLCSgFZ":
		if r.objects[r.arg(0)] == nil || r.objects[r.arg(0)].Class != "NSURL" {
			panic("invalid Swift URL bridge input")
		}
		out, _ := r.engine.RegRead(unicorn.RegX0 + 8)
		r.write64(out, r.arg(0))
		r.write64(out+8, 0)
	case "$s10ObjectiveC8SelectorV2eeoiySbAC_ACtFZ":
		r.set(boolValue(r.arg(0) == r.arg(1)))
	case "$ss17_NativeDictionaryV12ensureUnique02isD08capacityS2b_SitF":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		r.ensureUniqueDictionary(self, r.arg(0) != 0, r.arg(1), r.arg(2))
	case "$ss6HasherV5_seedABSi_tcfC":
		out, _ := r.engine.RegRead(unicorn.RegX0 + 8)
		r.initHasher(out, r.arg(0))
	case "$ss6HasherV8_combineyySuF":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		r.hashWord(self, r.arg(0))
	case "$ss6HasherV9_finalizeSiyF":
		self, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		r.set(r.hashCompress(self, r.read64(self), true))
	case "$s10ObjectiveC8SelectorV4hash4intoys6HasherVz_tF":
		r.hashWord(r.arg(0), r.arg(1))
	case "$sSo17OS_dispatch_queueC8DispatchE5async5group3qos5flags7executeySo0a1_b1_F0CSg_AC0D3QoSVAC0D13WorkItemFlagsVyyXBtF":
		if r.arg(0) != 0 {
			panic("Swift dispatch group unsupported")
		}
		queue, _ := r.engine.RegRead(unicorn.RegX0 + 20)
		r.copyBlock(r.arg(3), func(block uint64) { r.queuePending(block, queue); r.set(0) })
	}
	return true
}
func (r *Runtime) swiftSymbolGroup15(name string) bool {
	switch name {
	case "$sSo17OS_dispatch_queueC8DispatchE5label3qos10attributes20autoreleaseFrequency6targetABSS_AC0D3QoSVAbCE10AttributesVAbCE011AutoreleaseI0OABSgtcfC", "$sSo24OS_dispatch_queue_serialC8DispatchE5label3qos10attributes20autoreleaseFrequency6targetABSS_AC0E3QoSVAbCE10AttributesVSo0a1_b1_C0CACE011AutoreleaseJ0OANSgtcfC":
		target := r.arg(5)
		queue := r.New("HostQueue", r.swiftString(r.arg(0), r.arg(1)))
		r.objects[queue].Properties["targetQueue"] = target
		r.set(queue)
	case "$ss10SetAlgebraPyxqd__ncSTRd__7ElementQyd__ACRtzlufCTj":
		if (r.arg(3) != r.profile.SwiftAccessors["$sSo24OS_dispatch_queue_serialC8DispatchE10AttributesVMa"] && r.arg(3) != r.profile.SwiftAccessors["$sSo17OS_dispatch_queueC8DispatchE10AttributesVMa"] && r.arg(3) != r.profile.SwiftAccessors["$s8Dispatch0A13WorkItemFlagsVMa"]) || r.read64(r.read64(r.arg(0))+16) != 0 {
			panic("unsupported SetAlgebra initializer")
		}
		out, _ := r.engine.RegRead(unicorn.RegX0 + 8)
		r.write64(out, 0)
	case "$s8Dispatch0A3QoSV11unspecifiedACvgZ":
		out, _ := r.engine.RegRead(unicorn.RegX0 + 8)
		r.write64(out, 5)
		r.write64(out+8, 0)
	case "swift_isUniquelyReferenced_nonNull_native", "swift_isUniquelyReferenced_nonNull_bridgeObject":
		r.set(0)
	case "swift_retain_n", "swift_bridgeObjectRetain_n", "swift_retain", "swift_bridgeObjectRetain", "swift_unknownObjectRetain":
	case "swift_destroy_strong", "$ss15CollectionOfOneV8IteratorVwxx", "swift_pod_destroy", "swift_arrayDestroy", "swift_deallocPartialClassInstance", "swift_cvw_destroy", "swift_noop_void_return", "swift_release_n", "swift_bridgeObjectRelease_n", "swift_release", "swift_bridgeObjectRelease", "swift_unknownObjectRelease", "swift_deallocObject":
	}
	return true
}
func (r *Runtime) swiftSymbolGroup16(name string) bool {
	switch name {
	case "swift_arrayInitWithCopy", "swift_arrayInitWithTakeFrontToBack", "swift_arrayInitWithTakeBackToFront":
		destination, source, count, metadata := r.arg(0), r.arg(1), r.arg(2), r.arg(3)
		if count == 0 {
			r.set(destination)
			break
		}
		witnesses := r.read64(metadata - 8)
		stride := r.read64(witnesses + 72)
		if count > 65536 || stride > 1<<20 {
			panic("Swift array copy exceeds budget")
		}
		index := uint64(0)
		offset := uint64(16)
		if name != "swift_arrayInitWithCopy" {
			offset = 32
		}
		var next func()
		next = func() {
			if index == count {
				r.set(destination)
				return
			}
			i := index
			if name == "swift_arrayInitWithTakeBackToFront" {
				i = count - index - 1
			}
			index++
			r.callbackFunction(r.read64(witnesses+offset), []uint64{destination + i*stride, source + i*stride, metadata}, next)
		}
		next()
	}
	return true
}
func (r *Runtime) swiftSymbolGroup17(name string) bool {
	switch name {
	case "swift_allocObject":
		metadata, size := r.arg(0), r.arg(1)
		if size < 16 {
			panic("invalid Swift object size")
		}
		object := r.alloc(size)
		r.write64(object, metadata)
		r.write64(object+8, 3)
		r.set(object)
	case "swift_getForeignTypeMetadata":
		candidate := r.arg(1)
		if value := r.profile.SwiftForeign[strconv.FormatUint(candidate, 10)]; value != 0 {
			r.set(value)
			_ = r.engine.RegWrite(unicorn.RegX1, 0)
			break
		}
		if candidate != 0x1eaa52f08 || r.read64(candidate) != 0x201 {
			panic(fmt.Sprintf("unsupported foreign metadata %#x", candidate))
		}
		r.set(candidate)
		_ = r.engine.RegWrite(unicorn.RegX1, 0)
	case "swift_getWitnessTable":
		value := r.profile.SwiftWitnesses[profileformat.WitnessKey(r.arg(0), r.arg(1))]
		if value == 0 {
			panic(fmt.Sprintf("unprepared witness descriptor %#x for metadata %#x", r.arg(0), r.arg(1)))
		}
		r.set(value)
	case "$sSD17dictionaryLiteralSDyxq_Gx_q_td_tcfC":
		if r.read64(r.arg(0)+16) != 0 {
			panic("nonempty Swift dictionary literal unsupported")
		}
		r.set(r.profile.Symbols["_swiftEmptyDictionarySingleton"])
	}
	return true
}
func (r *Runtime) swiftSymbolGroup18(name string) bool {
	switch name {
	case "swift_defaultActor_initialize":
		r.objects[r.arg(0)] = &Object{Class: "HostSwiftActor", Properties: map[string]uint64{}}
	case "swift_getObjectType":
		r.set(r.read64(r.arg(0)))
	case "swift_getObjCClassFromMetadata":
		if r.classNames[r.arg(0)] != "" {
			break
		}
		if r.read64(r.arg(0)) == 0x305 {
			r.set(r.read64(r.arg(0) + 8))
			break
		}
		panic("unknown Objective-C class metadata")
	case "swift_getObjCClassMetadata":
	case "swift_getTypeByMangledNameInContext2":
		value := r.profile.SwiftTypes[strconv.FormatUint(r.arg(0), 10)]
		if value == 0 || r.arg(2) != 0 || r.arg(3) != 0 {
			panic(fmt.Sprintf("unprepared Swift type %#x/%d", r.arg(0), r.arg(1)))
		}
		r.set(value)
	case "$sSS10FoundationE36_unconditionallyBridgeFromObjectiveCySSSo8NSStringCSgFZ":
		r.returnSwiftString(r.String(r.arg(0)))
	case "$sSS10FoundationE19_bridgeToObjectiveCSo8NSStringCyF":
		r.set(r.New("NSString", r.swiftString(r.arg(0), r.arg(1))))
	}
	return true
}

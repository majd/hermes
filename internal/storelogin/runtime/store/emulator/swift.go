package emulator

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/majd/hermes/internal/sap/unicorn"
	"golang.org/x/text/unicode/norm"
)

var

// The runtime owns all allocations until Close, including Swift references.
// These are ABI services, not replacements for AMS request or response methods.
swiftSymbolHandlers = map[string]func(*Runtime, string) bool{"$ss27_stringCompareWithSmolCheck__9expectingSbs11_StringGutsV_ADs01_G16ComparisonResultOtF": (*Runtime).swiftSymbolGroup1,

	"$ss18_DictionaryStorageC6resize8original8capacity4moveAByxq_Gs05__RawaB0C_SiSbtFZ": (*Runtime).swiftSymbolGroup1,

	"swift_dynamicCast": (*Runtime).swiftSymbolGroup2,

	"$ss17CodingUserInfoKeyVwCP": (*Runtime).swiftSymbolGroup3, "$sSSwCP": (*Runtime).swiftSymbolGroup3, "$sSSwcp": (*Runtime).swiftSymbolGroup3, "$sSSwca": (*Runtime).
		// The pinned runtime shares this witness with String: two words,
		// followed by a retain that our scoped allocation lifetime subsumes.
		swiftSymbolGroup3,

	"$ss11AnyHashableVwxx": (*Runtime).swiftSymbolGroup3, "$sSSwxx": (*Runtime).
		// References remain alive until this runtime closes.
		swiftSymbolGroup3,

	"$ss11AnyHashableVwcp": (*Runtime).swiftSymbolGroup3, "$ss11AnyHashableVwca": (*Runtime).
		// This bridge currently constructs only inline String-backed boxes.
		swiftSymbolGroup3,

	"$sSD10FoundationE36_unconditionallyBridgeFromObjectiveCySDyxq_GSo12NSDictionaryCSgFZ": (*Runtime).swiftSymbolGroup3,

	"$sSo13os_log_type_ta0A0E5errorABvgZ": (*Runtime).swiftSymbolGroup3,

	"$sSo13os_log_type_ta0A0E5faultABvgZ": (*Runtime).swiftSymbolGroup3,

	"$sSo13os_log_type_ta0A0E4infoABvgZ": (*Runtime).swiftSymbolGroup3,

	"$sSo13os_log_type_ta0A0E5debugABvgZ": (*Runtime).swiftSymbolGroup4,

	"$sSo13os_log_type_ta0A0E7defaultABvgZ": (*Runtime).swiftSymbolGroup4,

	"$sSS6appendyySSF": (*Runtime).swiftSymbolGroup4,

	"$ss9_typeName_9qualifiedSSypXp_SbtF": (*Runtime).swiftSymbolGroup4,

	"$ss9TaskLocalC12wrappedValueAByxGx_tcfc": (*Runtime).swiftSymbolGroup5,

	"$ss9TaskLocalC3getxyF": (*Runtime).swiftSymbolGroup6, "$ss9TaskLocalC12wrappedValuexvg": (*Runtime).swiftSymbolGroup6,

	"$sSo9OS_os_logC0B0E9subsystem8categoryABSS_SStcfC": (*Runtime).swiftSymbolGroup6,

	"$s10Foundation10URLRequestV8setValue_18forHTTPHeaderFieldySSSg_SStF": (*Runtime).swiftSymbolGroup7,

	"swift_initWithCopy_strong": (*Runtime).swiftSymbolGroup7, "swift_initWithTake_strong": (*Runtime).swiftSymbolGroup7, "swift_assignWithCopy_strong": (*Runtime).swiftSymbolGroup7, "swift_assignWithTake_strong": (*Runtime).swiftSymbolGroup7,

	"$s10Foundation3URLV14absoluteStringSSvg": (*Runtime).swiftSymbolGroup7,

	"$s10Foundation10URLRequestV3urlAA3URLVSgvg": (*Runtime).swiftSymbolGroup7,

	"swift_getSingletonMetadata": (*Runtime).swiftSymbolGroup8,

	"$s10Foundation22_convertErrorToNSErrorySo0E0Cs0C0_pF": (*Runtime).swiftSymbolGroup8,

	"$ss38_bridgeAnythingNonVerbatimToObjectiveCyyXlxnlF": (*Runtime).swiftSymbolGroup9,

	"$sSD10FoundationE19_bridgeToObjectiveCSo12NSDictionaryCyF": (*Runtime).swiftSymbolGroup9,

	"$sSS4hash4intoys6HasherVz_tF": (*Runtime).swiftSymbolGroup9,

	"swift_allocError": (*Runtime).swiftSymbolGroup10,

	"swift_getErrorValue": (*Runtime).swiftSymbolGroup10,

	"swift_errorRetain": (*Runtime).swiftSymbolGroup10, "swift_errorRelease": (*Runtime).swiftSymbolGroup10, "swift_willThrow": (*Runtime).swiftSymbolGroup10,

	"$s10Foundation10URLRequestV36_unconditionallyBridgeFromObjectiveCyACSo12NSURLRequestCSgFZ": (*Runtime).swiftSymbolGroup11,

	"$s10Foundation10URLRequestV19_bridgeToObjectiveCSo12NSURLRequestCyF": (*Runtime).swiftSymbolGroup11,

	"$sScPwst": (*Runtime).swiftSymbolGroup11,

	"$sScPwet": (*Runtime).swiftSymbolGroup11,

	"$s10Foundation3URLV06isFileB0Sbvg": (*Runtime).swiftSymbolGroup12,

	"$s10Foundation3URLV19_bridgeToObjectiveCSo5NSURLCyF": (*Runtime).swiftSymbolGroup12,

	"$sSqwta": (*Runtime).swiftSymbolGroup12, "$sSqwca": (*Runtime).swiftSymbolGroup12, "$sSqwcp": (*Runtime).swiftSymbolGroup12, "$sSqwtk": (*Runtime).swiftSymbolGroup12, "swift_cvw_initWithCopy": (*Runtime).swiftSymbolGroup12, "swift_cvw_assignWithCopy": (*Runtime).swiftSymbolGroup12, "swift_cvw_initWithTake": (*Runtime).swiftSymbolGroup12, "swift_cvw_assignWithTake": (*Runtime).swiftSymbolGroup12,

	"$s10Foundation3URLVwst": (*Runtime).swiftSymbolGroup12,

	"$s10Foundation3URLVwet": (*Runtime).swiftSymbolGroup13,

	"$s10Foundation3URLV9appending10components13directoryHintACxd_AC09DirectoryF0OtSyRzlF": (*Runtime).swiftSymbolGroup13, "$s10Foundation3URLV6append10components13directoryHintyxd_AC09DirectoryF0OtSyRzlF": (*Runtime).swiftSymbolGroup13,

	"$s10Foundation3URLV36_unconditionallyBridgeFromObjectiveCyACSo5NSURLCSgFZ": (*Runtime).swiftSymbolGroup14,

	"$s10ObjectiveC8SelectorV2eeoiySbAC_ACtFZ": (*Runtime).swiftSymbolGroup14,

	"$ss17_NativeDictionaryV12ensureUnique02isD08capacityS2b_SitF": (*Runtime).swiftSymbolGroup14,

	"$ss6HasherV5_seedABSi_tcfC": (*Runtime).swiftSymbolGroup14,

	"$ss6HasherV8_combineyySuF": (*Runtime).swiftSymbolGroup14,

	"$ss6HasherV9_finalizeSiyF": (*Runtime).swiftSymbolGroup14,

	"$s10ObjectiveC8SelectorV4hash4intoys6HasherVz_tF": (*Runtime).swiftSymbolGroup14,

	"$sSo17OS_dispatch_queueC8DispatchE5async5group3qos5flags7executeySo0a1_b1_F0CSg_AC0D3QoSVAC0D13WorkItemFlagsVyyXBtF": (*Runtime).swiftSymbolGroup14,

	"$sSo17OS_dispatch_queueC8DispatchE5label3qos10attributes20autoreleaseFrequency6targetABSS_AC0D3QoSVAbCE10AttributesVAbCE011AutoreleaseI0OABSgtcfC": (*Runtime).swiftSymbolGroup15, "$sSo24OS_dispatch_queue_serialC8DispatchE5label3qos10attributes20autoreleaseFrequency6targetABSS_AC0E3QoSVAbCE10AttributesVSo0a1_b1_C0CACE011AutoreleaseJ0OANSgtcfC": (*Runtime).swiftSymbolGroup15,

	"$ss10SetAlgebraPyxqd__ncSTRd__7ElementQyd__ACRtzlufCTj": (*Runtime).swiftSymbolGroup15,

	"$s8Dispatch0A3QoSV11unspecifiedACvgZ": (*Runtime).swiftSymbolGroup15,

	"swift_isUniquelyReferenced_nonNull_native": (*Runtime).swiftSymbolGroup15, "swift_isUniquelyReferenced_nonNull_bridgeObject": (*Runtime).
		// Conservatively copy; host handles can retain aliases for VM lifetime.
		swiftSymbolGroup15,

	"swift_retain_n": (*Runtime).swiftSymbolGroup15, "swift_bridgeObjectRetain_n": (*Runtime).swiftSymbolGroup15, "swift_retain": (*Runtime).swiftSymbolGroup15, "swift_bridgeObjectRetain": (*Runtime).swiftSymbolGroup15, "swift_unknownObjectRetain": (*Runtime).swiftSymbolGroup15,
	"swift_destroy_strong": (*Runtime).swiftSymbolGroup15, "$ss15CollectionOfOneV8IteratorVwxx": (*Runtime).swiftSymbolGroup15, "swift_pod_destroy": (*Runtime).swiftSymbolGroup15, "swift_arrayDestroy": (*Runtime).swiftSymbolGroup15, "swift_deallocPartialClassInstance": (*Runtime).swiftSymbolGroup15, "swift_cvw_destroy": (*Runtime).swiftSymbolGroup15, "swift_noop_void_return": (*Runtime).swiftSymbolGroup15, "swift_release_n": (*Runtime).swiftSymbolGroup15, "swift_bridgeObjectRelease_n": (*Runtime).swiftSymbolGroup15, "swift_release": (*Runtime).swiftSymbolGroup15, "swift_bridgeObjectRelease": (*Runtime).swiftSymbolGroup15, "swift_unknownObjectRelease": (*Runtime).swiftSymbolGroup15, "swift_deallocObject": (*Runtime).swiftSymbolGroup15,

	"swift_arrayInitWithCopy": (*Runtime).swiftSymbolGroup16, "swift_arrayInitWithTakeFrontToBack": (*Runtime).swiftSymbolGroup16, "swift_arrayInitWithTakeBackToFront": (*Runtime).swiftSymbolGroup16,

	"swift_allocObject": (*Runtime).

		// inline refcount: one strong reference, live object
		swiftSymbolGroup17,

	"swift_getForeignTypeMetadata": (*Runtime).

		// AMSErrorCode: the pinned native runtime returns this complete, static enum
		// metadata unchanged. Do not generalize to foreign classes with initializers.
		swiftSymbolGroup17,

	"swift_getWitnessTable": (*Runtime).swiftSymbolGroup17,

	"$sSD17dictionaryLiteralSDyxq_Gx_q_td_tcfC": (*Runtime).swiftSymbolGroup17,

	"swift_defaultActor_initialize": (*Runtime).
		// Serial host scheduler: freshly allocated actor has an empty mailbox.
		// Enqueue/async entry points remain explicit unsupported services.
		swiftSymbolGroup18,

	"swift_getObjectType": (*Runtime).swiftSymbolGroup18,

	"swift_getObjCClassFromMetadata": (*Runtime).swiftSymbolGroup18,

	"swift_getObjCClassMetadata": (*Runtime).
		// Objective-C compatible class metadata uses the class address itself.
		swiftSymbolGroup18,

	"swift_getTypeByMangledNameInContext2": (*Runtime).swiftSymbolGroup18,

	"$sSS10FoundationE36_unconditionallyBridgeFromObjectiveCySSSo8NSStringCSgFZ": (*Runtime).swiftSymbolGroup18,

	"$sSS10FoundationE19_bridgeToObjectiveCSo8NSStringCyF": (*Runtime).swiftSymbolGroup18}

func (r *Runtime) swiftSymbol(name string) bool {
	if r.asyncSymbol(name) {
		return true
	}
	if handler := swiftSymbolHandlers[name]; handler != nil {
		return handler(r, name)
	}
	return r.swiftSymbolFallback(name)
}

func (r *Runtime) swiftSymbolFallback(name string) bool {
	if r.swiftCopyFallback(name) {
		return true
	}
	return r.swiftProfileFallback(name)
}

func (r *Runtime) swiftCopyFallback(name string) bool {
	if r.swiftBoxCopy(name) {
		return true
	}
	return r.swiftMemoryCopy(name)
}

func (r *Runtime) swiftBoxCopy(name string) bool {
	if strings.Contains(name, "NativeBoxIyLm8ELm8ELm8E") && strings.Contains(name, "initializeBufferWithCopyOfBuffer") {
		r.write64(r.arg(0), r.read64(r.arg(1)))
		return true
	}
	if strings.Contains(name, "BridgeObjectBox") && (strings.Contains(name, "initializeWithCopy") || strings.Contains(name, "assignWithCopy")) {
		r.write64(r.arg(0), r.read64(r.arg(1)))
		return true
	}
	if strings.Contains(name, "BridgeObjectBox") && strings.Contains(name, "destroy") {
		return true
	}
	if strings.Contains(name, "SwiftRetainableBox") && strings.Contains(name, "7destroy") {
		return true
	}
	if strings.Contains(name, "SwiftRetainableBox") && strings.Contains(name, "initializeBufferWithCopyOfBuffer") {
		r.write64(r.arg(0), r.read64(r.arg(1)))
		return true
	}
	return false
}

func (r *Runtime) swiftMemoryCopy(name string) bool {
	if strings.Contains(name, "tuple_initializeWithCopy") || strings.Contains(name, "tuple_assignWithCopy") {
		size := r.read64(r.read64(r.arg(2)-8) + 64)
		if size > 1024 {
			panic("tuple copy exceeds budget")
		}
		data, err := r.engine.MemRead(r.arg(1), size)
		if err != nil {
			panic(err)
		}
		if err = r.MemWrite(r.arg(0), data); err != nil {
			panic(err)
		}
		return true
	}
	if strings.HasPrefix(name, "swift_memcpy") {
		var size, alignment uint64
		if _, err := fmt.Sscanf(name, "swift_memcpy%d_%d", &size, &alignment); err != nil || size > 1024 {
			panic("unsupported Swift copy size")
		}
		data, err := r.engine.MemRead(r.arg(1), size)
		if err != nil {
			panic(err)
		}
		if err = r.MemWrite(r.arg(0), data); err != nil {
			panic(err)
		}
		return true
	}
	return false
}

func (r *Runtime) swiftProfileFallback(name string) bool {
	if value := r.profile.SwiftGlobals[name]; value != 0 {
		r.set(value)
		return true
	}
	if (strings.HasPrefix(name, "$sSo17OS_dispatch_queueC8DispatchE") || strings.HasPrefix(name, "$s10Foundation3URLV13DirectoryHintO")) && strings.HasSuffix(name, "Owui") {
		metadata := r.arg(2)
		if r.read64(r.read64(metadata-8)+64) != 1 {
			panic("unexpected dispatch enum size")
		}
		if err := r.MemWrite(r.arg(0), []byte{byte(r.arg(1))}); err != nil {
			panic(err)
		}
		return true
	}
	if value := r.profile.SwiftAccessors[name]; value != 0 {
		r.set(value)
		_ = r.engine.RegWrite(unicorn.RegX1, 0)
		return true
	}
	return false
}

func (r *Runtime) swiftSymbolGroup1(name string) bool {
	switch name {
	case "$ss27_stringCompareWithSmolCheck__9expectingSbs11_StringGutsV_ADs01_G16ComparisonResultOtF":
		left, right := norm.NFC.String(r.swiftString(r.arg(0), r.arg(1))), norm.NFC.String(r.swiftString(r.arg(2), r.arg(3)))
		switch r.arg(4) {
		case 0:
			r.set(boolValue(left == right))
		case 1:
			r.set(boolValue(left < right))
		default:
			panic("unsupported Swift string comparison")
		}
	case "$ss18_DictionaryStorageC6resize8original8capacity4moveAByxq_Gs05__RawaB0C_SiSbtFZ":
		storageType, capacity := r.arg(3), r.arg(1)
		var metadata uint64
		for key, layout := range r.profile.SwiftDictionaries {
			if layout.Metadata == storageType {
				metadata, _ = strconv.ParseUint(key, 10, 64)
				break
			}
		}
		if metadata == 0 {
			panic(fmt.Sprintf("unprepared dictionary storage %#x", storageType))
		}
		slot := r.alloc(8)
		r.write64(slot, r.profile.Symbols["_swiftEmptyDictionarySingleton"])
		r.ensureUniqueDictionary(slot, false, capacity, metadata)
		r.set(r.read64(slot))
	}
	return true
}

package profilegen

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/majd/hermes/internal/sap/unicorn"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

func (v *bootstrapVM) swiftMetadata(req *swiftRequests) (*profileformat.Profile, error) {
	p := v.metadata
	if p == nil {
		p = newMetadataProfile()
		v.metadata = p
	}
	if err := v.prepareSwiftSymbols(p); err != nil {
		return nil, err
	}
	if err := v.prepareSwiftRequests(p, req); err != nil {
		return nil, err
	}
	if err := v.prepareAnyHashableBridge(p); err != nil {
		return nil, err
	}
	if err := v.prepareObjCMetadata(p); err != nil {
		return nil, err
	}
	if err := v.prepareSwiftAccessors(p, req); err != nil {
		return nil, err
	}
	if err := v.prepareSwiftDictionaries(p, req); err != nil {
		return nil, err
	}
	if err := v.prepareWitnesses(req); err != nil {
		return nil, err
	}
	return p, nil
}

func (v *bootstrapVM) prepareSwiftSymbols(profile *profileformat.Profile) error {
	for _, name := range []string{"$ss11AnyHashableVN", "$sSSN", "$sSiN", "$sSbN", "$sSdN", "$sypN", "_swift_stdlib_Hashing_parameters", "_swiftEmptyDictionarySingleton", "_swiftEmptyArrayStorage", "_swiftEmptySetSingleton"} {
		address := v.source.exports["_"+name]
		if address == 0 {
			return fmt.Errorf("missing Swift data symbol %s", name)
		}
		profile.Symbols[name] = address
	}
	return nil
}

func (v *bootstrapVM) prepareSwiftRequests(profile *profileformat.Profile, req *swiftRequests) error {
	for _, r := range req.Types {
		address, _, err := v.call("swift_getTypeByMangledNameInContext2", r.Address, r.Length, 0, 0)
		if err != nil {
			return fmt.Errorf("initialize Swift type %#x/%d: %w", r.Address, r.Length, err)
		}
		if address == 0 {
			return fmt.Errorf("unresolved Swift type %#x", r.Address)
		}
		profile.SwiftTypes[strconv.FormatUint(r.Address, 10)] = address
	}
	for _, r := range req.Nominals {
		address, state, err := v.callAddress(r.Address, 0)
		if err != nil {
			return fmt.Errorf("initialize Swift nominal %#x: %w", r.Descriptor, err)
		}
		if address == 0 || state != 0 {
			return fmt.Errorf("incomplete Swift nominal %#x", r.Descriptor)
		}
	}
	for _, r := range req.Globals {
		address, _, err := v.callAddress(r.Address)
		if err != nil {
			return fmt.Errorf("decode Swift metadata requests: %w", err)
		}
		if address == 0 {
			return fmt.Errorf("unresolved Swift global %s", r.Name)
		}
		profile.SwiftGlobals[r.Name] = address
	}
	return nil
}

func (v *bootstrapVM) prepareAnyHashableBridge(profile *profileformat.Profile) error {
	boxName, protocolName := "s20_ConcreteHashableBoxVySSG", "s15_AnyHashableBox_p"
	box, _, err := v.call("swift_getTypeByMangledNameInContext2", v.cstring(boxName), uint64(len(boxName)), 0, 0)
	if err != nil {
		return fmt.Errorf("decode Swift metadata requests: %w", err)
	}
	proto, _, err := v.call("swift_getTypeByMangledNameInContext2", v.cstring(protocolName), uint64(len(protocolName)), 0, 0)
	if err != nil {
		return fmt.Errorf("decode Swift metadata requests: %w", err)
	}
	witness, _, err := v.call("swift_conformsToProtocol", box, v.u64(proto+16))
	if err != nil {
		return fmt.Errorf("decode Swift metadata requests: %w", err)
	}
	if box == 0 || witness == 0 {
		return fmt.Errorf("missing AnyHashable bridge")
	}
	profile.Bridges["anyHashableStringMetadata"] = box
	profile.Bridges["anyHashableStringWitness"] = witness
	return nil
}

func (v *bootstrapVM) prepareObjCMetadata(profile *profileformat.Profile) error {
	for _, name := range []string{"NSString", "NSNumber", "NSData", "NSDictionary", "NSArray", "NSObject", "NSNull"} {
		var class uint64
		for _, c := range v.source.classes {
			if c.Name == name {
				class = c.Address
				break
			}
		}
		address, _, err := v.call("swift_getObjCClassMetadata", class)
		if err != nil {
			return fmt.Errorf("decode Swift metadata requests: %w", err)
		}
		if address == 0 {
			return fmt.Errorf("missing ObjC metadata %s", name)
		}
		profile.ObjCMetadata[name] = address
	}
	return nil
}

func (v *bootstrapVM) prepareSwiftAccessors(profile *profileformat.Profile, req *swiftRequests) error {
	for _, name := range req.Accessors {
		address, state, err := v.call(name, 0)
		if err != nil {
			return fmt.Errorf("decode Swift metadata requests: %w", err)
		}
		if address == 0 || state != 0 {
			return fmt.Errorf("incomplete accessor %s", name)
		}
		profile.SwiftAccessors[name] = address
	}
	return nil
}

func (v *bootstrapVM) prepareSwiftDictionaries(profile *profileformat.Profile, req *swiftRequests) error {
	dictionaryDescriptor := v.source.exports["_$ss17_NativeDictionaryVMn"]
	if dictionaryDescriptor == 0 {
		return fmt.Errorf("missing Swift native dictionary descriptor")
	}
	for _, r := range req.Types {
		key := strconv.FormatUint(r.Address, 10)
		if v.u64(profile.SwiftTypes[key]+8) == dictionaryDescriptor {
			metadata := profile.SwiftTypes[key]
			slot := v.alloc(8)
			v.put(slot, profile.Symbols["_swiftEmptyDictionarySingleton"])
			v.writeRegister(unicorn.RegX0+20, slot)
			_, _, err := v.call("$ss17_NativeDictionaryV12ensureUnique02isD08capacityS2b_SitF", 0, 512, metadata)
			if err != nil {
				return fmt.Errorf("decode Swift metadata requests: %w", err)
			}
			storage := v.u64(slot)
			keyType, valueType := v.u64(metadata+16), v.u64(metadata+24)
			profile.SwiftDictionaries[strconv.FormatUint(metadata, 10)] = profileformat.DictionaryLayout{Metadata: v.u64(storage), KeyStride: v.u64(v.u64(keyType-8) + 72), ValueStride: v.u64(v.u64(valueType-8) + 72)}
		}
	}
	return nil
}

func newMetadataProfile() *profileformat.Profile {
	return &profileformat.Profile{SwiftTypes: map[string]uint64{}, SwiftAccessors: map[string]uint64{}, SwiftWitnesses: map[string]uint64{}, SwiftGlobals: map[string]uint64{}, SwiftForeign: map[string]uint64{}, SwiftSingletons: map[string]uint64{}, SwiftDictionaries: map[string]profileformat.DictionaryLayout{}, ObjCMetadata: map[string]uint64{}, Bridges: map[string]uint64{}, Symbols: map[string]uint64{}}
}

func (v *bootstrapVM) prepareWitnesses(req *swiftRequests) error {
	byDescriptor, err := v.swiftInstances(req)
	if err != nil {
		return err
	}
	for _, conformance := range req.Conformances {
		if err := v.prepareConformance(conformance, byDescriptor); err != nil {
			return err
		}
	}
	return nil
}

func (v *bootstrapVM) swiftInstances(req *swiftRequests) (map[uint64]map[uint64]bool, error) {
	byDescriptor := map[uint64]map[uint64]bool{}
	for _, a := range v.metadata.SwiftTypes {
		v.addSwiftInstance(byDescriptor, a)
	}
	for _, a := range v.metadata.SwiftAccessors {
		v.addSwiftInstance(byDescriptor, a)
	}
	for _, a := range v.metadata.SwiftSingletons {
		v.addSwiftInstance(byDescriptor, a)
	}
	for _, a := range v.metadata.SwiftForeign {
		v.addSwiftInstance(byDescriptor, a)
	}
	for _, r := range req.Nominals {
		a, _, err := v.callAddress(r.Address, 0)
		if err != nil {
			return nil, err
		}
		v.addSwiftInstance(byDescriptor, a)
	}
	return byDescriptor, nil
}

func (v *bootstrapVM) addSwiftInstance(byDescriptor map[uint64]map[uint64]bool, address uint64) {
	kind := v.u64(address)
	descriptor := uint64(0)
	if kind == 0x200 || kind == 0x201 {
		descriptor = v.u64(address + 8)
	} else if kind > 0x7ff {
		descriptor = v.u64(address + 64)
	}
	if descriptor == 0 {
		return
	}
	if byDescriptor[descriptor] == nil {
		byDescriptor[descriptor] = map[uint64]bool{}
	}
	byDescriptor[descriptor][address] = true
}

func (v *bootstrapVM) prepareConformance(conformance uint64, byDescriptor map[uint64]map[uint64]bool) error {
	flags := v.source.u32(conformance + 12)
	if flags&0xff00 != 0 || flags&0xff000000 != 0 {
		return nil
	}
	kind := (flags >> 3) & 7
	if kind > 1 {
		return nil
	}
	d := v.source.relative(conformance + 4)
	if kind == 1 {
		d = v.source.u64(d)
	}
	if v.source.u32(d)&0x80 == 0 && len(byDescriptor[d]) == 0 && v.source.u32(d+12) != 0 {
		a, state, err := v.callAddress(v.source.relative(d+12), 0)
		if err != nil {
			return fmt.Errorf("initialize conformance type %#x: %w", d, err)
		}
		if a == 0 || state != 0 {
			return fmt.Errorf("incomplete conformance type %#x", d)
		}
		v.addSwiftInstance(byDescriptor, a)
	}
	var instances []uint64
	for a := range byDescriptor[d] {
		instances = append(instances, a)
	}
	slices.Sort(instances)
	for _, a := range instances {
		witness, _, err := v.call("swift_getWitnessTable", conformance, a, 0)
		if err != nil {
			return fmt.Errorf("initialize witness %#x for %#x: %w", conformance, a, err)
		}
		if witness == 0 {
			return fmt.Errorf("unresolved witness %#x for %#x", conformance, a)
		}
	}
	return nil
}

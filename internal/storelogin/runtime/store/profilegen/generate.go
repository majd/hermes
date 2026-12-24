package profilegen

import (
	"context"
	"fmt"
	"maps"

	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
	profileformat "github.com/majd/hermes/internal/storelogin/runtime/store/profile/format"
)

// Result contains a self-contained metadata profile and its reconstructed pages.
// No native reference data is accepted during generation.
type Result struct {
	Profile *profileformat.Profile
	Pages   []byte
}

// Generate executes the retrieved Swift runtime under Unicorn and inspects the
// downloaded Mach-O metadata. The host never loads an Apple framework.
func Generate(ctx context.Context, cache *assets.StoreCache, bundle assets.Bundle) (result *Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			result = nil
			err = fmt.Errorf("generate Store profile: %v", p)
		}
	}()
	s, err := newSource(ctx, cache)
	if err != nil {
		return nil, fmt.Errorf("generate Store assets: %w", err)
	}
	defer s.close()
	req, err := s.discoverSwiftRequests()
	if err != nil {
		return nil, fmt.Errorf("discover Swift metadata: %w", err)
	}
	classes := s.objcClasses()
	v, err := newBootstrapVM(ctx, s)
	if err != nil {
		return nil, fmt.Errorf("generate Store assets: %w", err)
	}
	defer v.engine.Close()
	if err = v.realizeStoreClasses(classes); err != nil {
		return nil, fmt.Errorf("generate Store assets: %w", err)
	}
	p, err := v.swiftMetadata(req)
	if err != nil {
		return nil, fmt.Errorf("generate Store assets: %w", err)
	}
	p.Revision = profileformat.CurrentRevision
	p.ProductVersion, p.ProductBuildVersion, p.ProductType = cache.RestoreIdentity()
	p.RuntimeEntries, err = discoverRuntimeEntries(bundle)
	if err != nil {
		return nil, err
	}
	p.Features, err = s.features()
	if err != nil {
		return nil, fmt.Errorf("generate Store assets: %w", err)
	}
	pages := v.collect(p, classes)
	p.SharedCacheFunctions = sharedCacheBindings(s, p.Calls, profileFunctionNames)
	slotNames := bindingNames([]string{"___stack_chk_guard", "___chkstk_darwin"})
	p.SharedCacheSlots = s.importedSlots(amsImage, slotNames)
	maps.Copy(p.SharedCacheSlots, s.referencedSlots(amsImage, slotNames, p.SharedCacheFunctions))
	if len(p.SharedCacheFunctions) == 0 || len(p.SharedCacheSlots) == 0 {
		return nil, fmt.Errorf("shared-cache bindings are missing")
	}
	return &Result{Profile: p, Pages: pages}, nil
}

var profileFunctionNames = []string{"_malloc", "_free", "_dispatch_once", "_sysctlbyname", "_gettimeofday", "_arc4random", "___memset_chk", "_abort", "___error", "_pthread_once", "_pthread_rwlock_unlock", "_pthread_rwlock_wrlock", "_pthread_rwlock_init", "_strlen", "_CFStringCreateWithCString", "_CFStringGetLength", "_CFStringGetCString", "_CFRelease", "_CFDataGetLength", "_IOServiceMatching", "_IOServiceGetMatchingServices", "_IOIteratorNext", "_IOObjectRelease", "_dlopen", "_dlsym", "___chkstk_darwin"}

func sharedCacheBindings(source *source, calls []profileformat.Call, names []string) map[uint64]string {
	wanted := bindingNames(names)
	result := source.importedTargets(amsImage, wanted)
	maps.Copy(result, source.referencedTargets(amsImage, wanted))
	for symbol, runtimeName := range wanted {
		if address := source.exports[symbol]; address != 0 {
			result[address] = runtimeName
		}
	}
	for _, call := range calls {
		for symbol, runtimeName := range wanted {
			if normalizedBindingName(call.Symbol) == normalizedBindingName(symbol) {
				result[call.Address] = runtimeName
			}
		}
	}
	return result
}

func bindingNames(names []string) map[string]string {
	result := make(map[string]string, len(names))
	for _, name := range names {
		result[name] = name
	}
	return result
}

package profilegen

import (
	"fmt"

	"howett.net/plist"
)

func (s *source) features() (map[string]bool, error) {
	result := map[string]bool{}
	for _, domain := range []string{"AppleMediaServices", "CFNetwork", "Foundation"} {
		b, err := s.cache.FeatureFlags(domain)
		if err != nil {
			return nil, fmt.Errorf("read Store feature defaults: %w", err)
		}
		if err := addFeatureFlags(result, domain, b); err != nil {
			return nil, err
		}
	}
	for _, key := range []string{"UseNewNetworkStack", "AppendWithUnmodifiedParameters", "CompressPurchaseRequestBodies"} {
		if _, ok := result["AppleMediaServices/"+key]; !ok {
			result["AppleMediaServices/"+key] = false
		}
	}
	return result, nil
}

func addFeatureFlags(result map[string]bool, domain string, data []byte) error {
	var flags map[string]struct{ DevelopmentPhase string }
	if _, err := plist.Unmarshal(data, &flags); err != nil {
		return fmt.Errorf("read Store feature defaults: %w", err)
	}
	for key, flag := range flags {
		if flag.DevelopmentPhase != "FeatureComplete" {
			return fmt.Errorf("unsupported feature phase %s for %s/%s", flag.DevelopmentPhase, domain, key)
		}
		result[domain+"/"+key] = true
	}
	return nil
}

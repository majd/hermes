package storelogin

import "testing"

func TestStorefrontCountryCodeRejectsInvalidData(t *testing.T) {
	if _, _, err := storefrontCountryCode(nil, "x"); err == nil {
		t.Error("invalid storefront data accepted")
	}
}

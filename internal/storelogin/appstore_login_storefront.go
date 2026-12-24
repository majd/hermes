package storelogin

import "strings"

// phoneNumberStorefrontCountryCode identifies the storefront routing hint for
// phone-based Apple Accounts in mainland China and India. It does not change
// the Apple ID sent to Apple.
func phoneNumberStorefrontCountryCode(appleID string) string {
	number := strings.ReplaceAll(strings.TrimSpace(appleID), " ", "")
	number = strings.ReplaceAll(number, "-", "")
	international := false
	switch {
	case strings.HasPrefix(number, "+"):
		international = true
		number = number[1:]
	case strings.HasPrefix(number, "00"):
		international = true
		number = number[2:]
	}
	if !decimalPhoneNumber(number) {
		return ""
	}
	switch {
	case isChinaPhoneNumber(number, true):
		return "CN"
	case len(number) == 12 && strings.HasPrefix(number, "91"):
		number = number[2:]
	case international:
		return ""
	}
	if isChinaPhoneNumber(number, false) {
		return "CN"
	}
	if !international && len(number) == 11 && number[0] == '0' {
		number = number[1:]
	}
	if isIndiaPhoneNumber(number) {
		return "IN"
	}
	return ""
}

func isChinaPhoneNumber(number string, international bool) bool {
	if international {
		return len(number) == 13 && strings.HasPrefix(number, "861")
	}
	return len(number) == 11 && number[0] == '1'
}

func isIndiaPhoneNumber(number string) bool {
	return len(number) == 10 && number[0] >= '6' && number[0] <= '9'
}

func decimalPhoneNumber(number string) bool {
	for _, digit := range number {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

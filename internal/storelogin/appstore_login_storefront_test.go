package storelogin

import "testing"

func TestDecimalPhoneNumber(t *testing.T) {
	if !decimalPhoneNumber("123") || decimalPhoneNumber("12x") {
		t.Error("phone number misclassified")
	}
}

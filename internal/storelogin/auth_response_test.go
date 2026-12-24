package storelogin

import "testing"

func TestVerificationError(t *testing.T) {
	if verificationError("") == nil || verificationError("123456") == nil {
		t.Error("verification error missing")
	}
}

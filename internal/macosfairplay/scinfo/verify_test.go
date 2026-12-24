package scinfo

import (
	"crypto/rsa"
	"testing"
)

func TestEnvelopeKeyValidationRejectsMissingInputs(t *testing.T) {
	key := &rsa.PublicKey{}
	if validAuthority(key) || validEnvelopeKey(key, nil) {
		t.Error("missing RSA key material was accepted")
	}
}

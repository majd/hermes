package storeaccount

import (
	"bytes"
	"errors"
	"testing"

	"github.com/majd/hermes/internal/pins"
)

func TestEphemeralKeychainCopiesAndClearsValues(t *testing.T) {
	keychain := &ephemeralKeychain{values: make(map[string][]byte)}
	original := []byte("secret")
	if err := keychain.Set("state", original); err != nil {
		t.Fatal(err)
	}
	clear(original)
	stored, err := keychain.Get("state")
	if err != nil || string(stored) != "secret" {
		t.Fatalf("Get() = %q, %v", stored, err)
	}
	stored[0] = 'X'
	again, err := keychain.Get("state")
	if err != nil || string(again) != "secret" {
		t.Fatalf("Get() returned aliased data: %q, %v", again, err)
	}
	keychain.clear()
	if _, err := keychain.Get("state"); !errors.Is(err, errEphemeralValueNotFound) {
		t.Fatalf("Get() after clear error = %v", err)
	}
}

func TestNativeStateIsReusedForTwoFactorAuthentication(t *testing.T) {
	key := "001122334455"
	first, err := nativeState(key)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		removeNativeState(key, first)
		first.keychain.clear()
	})
	if err := first.keychain.Set("anisette-v4", []byte("provisioned")); err != nil {
		t.Fatal(err)
	}
	second, err := nativeState(key)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("native authentication state was not reused")
	}
	value, err := second.keychain.Get("anisette-v4")
	if err != nil || !bytes.Equal(value, []byte("provisioned")) {
		t.Fatalf("persisted provisioning state = %q, %v", value, err)
	}
}

func TestAuthorizationEndpointAllowsMissingPod(t *testing.T) {
	if got := authorizationEndpoint(""); got != "https://"+pins.PrivateAppStoreAPIDomain+pins.MachineAuthorizationPath {
		t.Fatalf("authorizationEndpoint(\"\") = %q", got)
	}
	if got := authorizationEndpoint("42"); got != "https://p42"+pins.PodAppStoreDomainSuffix+pins.MachineAuthorizationPath {
		t.Fatalf("authorizationEndpoint(\"42\") = %q", got)
	}
}

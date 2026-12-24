package storelogin

import (
	"errors"
	"testing"

	"github.com/majd/hermes/internal/pins"
	storehttp "github.com/majd/hermes/internal/storelogin/runtime/http"
)

func TestLoginResponseRequiresVerificationCode(t *testing.T) {
	result := storehttp.Result[loginResult]{
		StatusCode: 200,
		Data:       loginResult{CustomerMessage: CustomerMessageBadLogin},
	}
	_, _, err := (&appstore{}).parseLoginResponse(&result, 2, "", "https://"+pins.PrivateAppStoreAPIDomain+pins.PrivateAppStoreAuthPath+"/")
	if !errors.Is(err, ErrAuthCodeRequired) {
		t.Fatalf("login error = %v, want ErrAuthCodeRequired", err)
	}
}

func TestAuthenticationRedirectValidation(t *testing.T) {
	base := "https://" + pins.PrivateAppStoreAPIDomain + pins.PrivateAppStoreAuthPath + "/"
	redirect, err := resolveAuthenticationRedirect(base, "https://p42"+pins.PodAppStoreDomainSuffix+pins.PrivateAppStoreAuthPath+"/")
	if err != nil || redirect == "" {
		t.Fatalf("valid redirect = %q, %v", redirect, err)
	}
	if _, err := resolveAuthenticationRedirect(base, "https://example.com"+pins.PrivateAppStoreAuthPath+"/"); err == nil {
		t.Fatal("untrusted redirect was accepted")
	}
}

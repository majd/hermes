package storeauth

import (
	"testing"

	"github.com/majd/hermes/internal/pins"
)

func TestHeaderValueBounds(t *testing.T) {
	if !headerValue("value", 5) || headerValue("", 5) || headerValue("toolong", 5) {
		t.Error("header value misclassified")
	}
}

func TestAnisettePersonaMatchesProvisioningIdentity(t *testing.T) {
	if anisetteClientInfo != pins.AnisetteClientInfo || anisetteUserAgent != pins.AnisetteUserAgent {
		t.Fatal("anisette provisioning persona drifted")
	}
}

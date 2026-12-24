package runtimefairplay

import "testing"

func TestPackageOwnerRejectsMissingArchive(t *testing.T) {
	if _, err := PackageOwner(t.TempDir() + "/missing.ipa"); err == nil {
		t.Error("missing IPA was accepted")
	}
}

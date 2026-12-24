package emulator

import "testing"

func TestSessionConfigurationDefault(t *testing.T) {
	if !isSessionConfigurationDefault("URLCache") || isSessionConfigurationDefault("unknown") {
		t.Error("configuration selector misclassified")
	}
}

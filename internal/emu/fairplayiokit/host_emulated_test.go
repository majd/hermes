package fairplayiokit

import "testing"

func TestMobileRuntimeEntropyDeterministic(t *testing.T) {
	options := MobileHostOptions{MachineID: []byte{1}}
	if first, second := mobileRuntimeEntropy(options), mobileRuntimeEntropy(options); string(first) != string(second) || len(first) == 0 {
		t.Error("entropy is not deterministic")
	}
}

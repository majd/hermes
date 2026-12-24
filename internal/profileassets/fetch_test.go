package profileassets

import "testing"

func TestDecodeKernelcacheRejectsEmptyInput(t *testing.T) {
	if _, err := decodeKernelcache(nil); err == nil {
		t.Error("empty kernelcache was accepted")
	}
}

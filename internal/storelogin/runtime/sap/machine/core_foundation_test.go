package machine

import "testing"

func TestReadFairPlayInputRejectsUnknownSelector(t *testing.T) {
	if _, _, _, err := (&shims{}).readFairPlayInput(99, 0); err == nil {
		t.Error("unknown selector accepted")
	}
}

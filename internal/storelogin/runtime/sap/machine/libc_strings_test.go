package machine

import "testing"

func TestStrlenRequiresRuntime(t *testing.T) {
	if err := (&shims{}).strlen(); err == nil {
		t.Error("strlen succeeded without runtime")
	}
}

package unicorn

import "testing"

func TestAddCodeHookRejectsNilCallback(t *testing.T) {
	if _, err := (*Engine)(nil).AddCodeHook(0, 0, nil); err == nil {
		t.Error("nil callback accepted")
	}
}

package recovery

import "testing"

func TestAccountClassKeyRejectsHardware(t *testing.T) {
	if _, err := accountClassKey(nil, 1, 2); err == nil {
		t.Error("missing hardware accepted")
	}
}

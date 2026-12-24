package emulator

import "testing"

func TestPurchaseEncoderRejectsMissingInfo(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("missing profile did not panic")
		}
	}()
	_, _ = (&Runtime{classes: map[string]*Class{}}).configuredPurchaseEncoder(0, 0)
}

package machine

import "testing"

func TestModernADIExchangeRejectsNilReceiver(t *testing.T) {
	if _, err := (*ModernADI)(nil).ExchangeXPC(nil); err == nil {
		t.Error("nil receiver accepted")
	}
}

package http

import "testing"

func TestConfiguratorUserAgent(t *testing.T) {
	if got := ConfiguratorUserAgent("1", "2"); got == "" {
		t.Error("empty user agent")
	}
}

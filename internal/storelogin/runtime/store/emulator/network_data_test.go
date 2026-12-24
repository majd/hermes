package emulator

import "testing"

func TestNetworkPropertyClass(t *testing.T) {
	if isNetworkPropertyClass(&Runtime{}, "unknown") {
		t.Error("unknown class accepted")
	}
}

func TestURLClassMessageFallsThrough(t *testing.T) {
	if (&Runtime{}).networkMessageGroup9(0, "NSURL", "URLWithString:", true) {
		t.Error("NSURL class message handled as an instance message")
	}
}

func TestNetworkPropertyClassMessageFallsThrough(t *testing.T) {
	if (&Runtime{}).networkMessageGroup5(0, "NSURLSession", "allocWithZone:", true) {
		t.Error("network class message handled as an instance message")
	}
}

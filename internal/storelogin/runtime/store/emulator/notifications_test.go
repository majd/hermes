package emulator

import "testing"

func TestNotificationMatchesUnfilteredObserver(t *testing.T) {
	observer := &Object{Properties: map[string]uint64{}}
	if !(&Runtime{}).matchesNotification(observer, 0, 0) {
		t.Error("unfiltered observer did not match")
	}
}

package tagengine

import "testing"

func TestMixRoundsUsesHardware(t *testing.T) {
	hardware := make([]byte, 6)
	if mixRounds(hardware) != 2569 {
		t.Fatal(mixRounds(hardware))
	}
}

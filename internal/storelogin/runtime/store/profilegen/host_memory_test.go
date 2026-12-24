package profilegen

import "testing"

func TestMemoryHostGroupsCompleteDispatchedName(t *testing.T) {
	v := &bootstrapVM{}
	if !v.hostGroup5("unknown") || !v.hostGroup6("unknown") || !v.hostGroup7("unknown") || !v.hostGroup8("unknown") {
		t.Error("dispatched host was not completed")
	}
}

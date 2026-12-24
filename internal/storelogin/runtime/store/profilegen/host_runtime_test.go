package profilegen

import "testing"

func TestRuntimeHostGroupsCompleteDispatchedName(t *testing.T) {
	v := &bootstrapVM{}
	if !v.hostGroup9("unknown") || !v.hostGroup10("unknown") || !v.hostGroup11("unknown") {
		t.Error("dispatched host was not completed")
	}
}

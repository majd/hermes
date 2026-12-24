package profilegen

import "testing"

func TestObjCHostGroupsCompleteDispatchedName(t *testing.T) {
	v := &bootstrapVM{}
	if !v.hostGroup1("unknown") || !v.hostGroup2("unknown") || !v.hostGroup3("unknown") || !v.hostGroup4("unknown") {
		t.Error("dispatched host was not completed")
	}
}

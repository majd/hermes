package recovery

import "testing"

func TestClassWorkspaceInitializeUsesSeed(t *testing.T) {
	if classWorkspaceInitialize(1) == classWorkspaceInitialize(2) {
		t.Error("seed did not affect workspace")
	}
}

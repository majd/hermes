package recovery

import "testing"

func TestClassWorkspaceScheduleRejectsCell(t *testing.T) {
	state := classWorkspaceInitialize(1)
	if err := classWorkspaceScheduleCell(&state, -1, 0); err == nil {
		t.Error("negative row accepted")
	}
}

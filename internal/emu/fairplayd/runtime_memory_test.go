package fairplayd

import "testing"

func TestRuntimeMemoryValidation(t *testing.T) {
	if !isDataImport("___stack_chk_guard") || !isDataImport("_OBJC_CLASS_$_X") || isDataImport("_malloc") {
		t.Error("data import classification is incorrect")
	}
	if _, err := (*Daemon)(nil).ReadTaskMemory(1, 1); err == nil {
		t.Error("nil daemon task read succeeded")
	}
}

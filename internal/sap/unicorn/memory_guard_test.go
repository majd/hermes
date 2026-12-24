package unicorn

import "testing"

func TestGuardMemoryRejectsNilValidator(t *testing.T) {
	if err := (&Engine{}).GuardMemory(nil); err == nil {
		t.Error("nil validator accepted")
	}
}

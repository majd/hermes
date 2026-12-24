package recovery

import "testing"

func TestCurrentInputsClear(t *testing.T) {
	input := &currentRecoveryInputs{files: map[string][]byte{"x": {1}}, hardware: []byte{2}}
	input.clear()
	if len(input.files) != 0 || input.hardware != nil {
		t.Error("inputs not cleared")
	}
}

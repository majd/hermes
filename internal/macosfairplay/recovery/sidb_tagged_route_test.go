package recovery

import "testing"

func TestValidateTaggedLeafGeometry(t *testing.T) {
	if err := validateTaggedLeaf(&decodedSIDBTaggedNode{}, 1, "x"); err == nil {
		t.Error("invalid leaf accepted")
	}
}

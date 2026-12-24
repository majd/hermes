package assets

import (
	"math"
	"testing"
)

func TestExtentReaderRejectsOversize(t *testing.T) {
	if _, err := newAPFSExtentReader(nil, nil, math.MaxUint64); err == nil {
		t.Error("oversize file accepted")
	}
}

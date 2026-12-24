package profilegen

import (
	"context"
	"testing"
)

func TestNewBootstrapVMRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, err := newBootstrapVM(ctx, nil); err == nil {
		t.Error("nil context accepted")
	}
}

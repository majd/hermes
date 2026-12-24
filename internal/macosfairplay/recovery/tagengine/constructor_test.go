package tagengine

import (
	"context"
	"testing"
)

func TestConstructorStateRejectsHardware(t *testing.T) {
	if _, err := constructorStateWithContext(context.Background(), nil); err == nil {
		t.Error("missing hardware accepted")
	}
}

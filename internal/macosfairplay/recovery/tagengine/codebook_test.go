package tagengine

import (
	"context"
	"testing"
)

func TestGenerateCodebookRejectsHardware(t *testing.T) {
	if _, err := GenerateCodebookWithContext(context.Background(), nil); err == nil {
		t.Error("missing hardware accepted")
	}
}

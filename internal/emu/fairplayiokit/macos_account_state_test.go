package fairplayiokit

import (
	"context"
	"testing"
)

func TestProvisionMacOSAccountStateRejectsEmptyInput(t *testing.T) {
	if _, err := ProvisionMacOSAccountStateData(context.Background(), nil, "", MobileHostOptions{}, nil); err == nil {
		t.Error("empty input accepted")
	}
}

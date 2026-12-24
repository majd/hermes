package machine

import "testing"

func TestPlatformServiceCatalog(t *testing.T) {
	if groups := platformServiceGroups(&shims{}); len(groups) == 0 {
		t.Error("service catalog is empty")
	}
}

package machine

import "testing"

func TestADIStatePath(t *testing.T) {
	if !isADIStatePath("/var/db/fpsd/adi/adi.pb") || isADIStatePath("/other") {
		t.Error("ADI path misclassified")
	}
}

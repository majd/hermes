package profilegen

import "testing"

func TestClassNamePreservesObjCName(t *testing.T) {
	if got := className("NSObject"); got != "NSObject" {
		t.Fatal(got)
	}
}

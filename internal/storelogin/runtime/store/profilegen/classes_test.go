package profilegen

import "testing"

func TestReachableClassesEmpty(t *testing.T) {
	if got := reachableClasses(nil, nil); len(got) != 0 {
		t.Fatalf("classes = %v", got)
	}
}

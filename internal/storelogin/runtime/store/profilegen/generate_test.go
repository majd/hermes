package profilegen

import "testing"

func TestBindingNames(t *testing.T) {
	if got := bindingNames([]string{"x"}); got["x"] != "x" {
		t.Fatalf("bindings = %v", got)
	}
}

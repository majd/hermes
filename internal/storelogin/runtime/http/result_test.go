package http

import "testing"

func TestResultHeaderMissing(t *testing.T) {
	result := Result[any]{}
	if _, err := result.GetHeader("missing"); err == nil {
		t.Error("missing header accepted")
	}
}

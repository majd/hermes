package unicorn

import (
	"testing"
	"time"
)

func TestStartBoundedRejectsTimeout(t *testing.T) {
	if err := (*Engine)(nil).StartBounded(0, 0, 0*time.Second, 0); err == nil {
		t.Error("zero timeout accepted")
	}
}

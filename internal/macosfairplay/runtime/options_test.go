package macosruntime

import (
	"errors"
	"strings"
	"testing"
)

func TestEnrollmentNotFoundError(t *testing.T) {
	err := (&EnrollmentNotFoundError{Selector: "01234567:00000005"}).Error()
	for _, text := range []string{"01234567:00000005", "authenticate", "Apple Account that owns this app"} {
		if !strings.Contains(err, text) {
			t.Fatalf("error %q does not contain %q", err, text)
		}
	}
}

func TestStateError(t *testing.T) {
	cause := &EnrollmentNotFoundError{Selector: "01234567:00000005"}
	err := &StateError{Err: cause}
	if !IsStateError(err) || !errors.Is(err, cause) {
		t.Fatalf("state error classification failed: %v", err)
	}
	if IsStateError(errors.New("output failure")) {
		t.Fatal("ordinary decryption error was classified as a state error")
	}
}

package cmd

import (
	"context"
	"errors"
	"testing"

	"github.com/majd/hermes/internal/storeaccount"
)

func TestAuthenticateRuntimeAccountRetriesWithCode(t *testing.T) {
	want := errors.New("retried")
	calls := 0
	login := func(_ context.Context, _ string, _ []byte, code string, _ []byte) (*storeaccount.Session, error) {
		calls++
		if calls == 1 {
			return nil, storeaccount.ErrAuthCodeRequired
		}
		if code != "123456" {
			t.Fatalf("verification code = %q", code)
		}
		return nil, want
	}
	_, err := authenticateRuntimeAccount(context.Background(), "account@example.com", []byte("secret"), []byte("machine"), login, func() ([]byte, error) {
		return []byte("123456"), nil
	})
	if !errors.Is(err, want) || calls != 2 {
		t.Fatalf("authenticateRuntimeAccount() = %v after %d calls", err, calls)
	}
}

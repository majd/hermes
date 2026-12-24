package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/majd/hermes/internal/storeaccount"
)

type accountLogin func(context.Context, string, []byte, string, []byte) (*storeaccount.Session, error)

func loginRuntimeAccount(ctx context.Context, progress io.Writer, machineID []byte) (*storeaccount.Session, error) {
	email, err := readVisiblePrompt(os.Stdin, progress, "Apple Account email: ")
	if err != nil {
		return nil, err
	}
	password, err := readSecretPromptBytes(progress, "Apple Account password: ")
	if err != nil {
		return nil, err
	}
	defer clear(password)
	_, _ = fmt.Fprintln(progress, "authenticating")
	return authenticateRuntimeAccount(ctx, email, password, machineID, storeaccount.Login, func() ([]byte, error) {
		return readSecretPromptBytes(progress, "Verification code: ")
	})
}

func authenticateRuntimeAccount(ctx context.Context, email string, password, machineID []byte, login accountLogin, readCode func() ([]byte, error)) (*storeaccount.Session, error) {
	session, err := login(ctx, email, password, "", machineID)
	if !errors.Is(err, storeaccount.ErrAuthCodeRequired) {
		return session, err
	}
	codeBytes, err := readCode()
	if err != nil {
		return nil, err
	}
	code := string(codeBytes)
	clear(codeBytes)
	return login(ctx, email, password, code, machineID)
}

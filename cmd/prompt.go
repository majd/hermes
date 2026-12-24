package cmd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

func readVisiblePrompt(input io.Reader, output io.Writer, label string) (string, error) {
	_, _ = fmt.Fprint(output, label)
	value, err := bufio.NewReader(input).ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read Apple Account email: %w", err)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("apple account email is empty")
	}
	return value, nil
}

func readSecretPromptBytes(output interface{ Write([]byte) (int, error) }, label string) ([]byte, error) {
	descriptor := int(os.Stdin.Fd())
	if !term.IsTerminal(descriptor) {
		return nil, errors.New("apple account secret input requires an interactive terminal")
	}
	_, _ = fmt.Fprint(output, label)
	raw, err := term.ReadPassword(descriptor)
	_, _ = fmt.Fprintln(output)
	if err != nil {
		clear(raw)
		return nil, fmt.Errorf("read Apple Account secret: %w", err)
	}
	trimmed := bytes.TrimSpace(raw)
	result := append([]byte(nil), trimmed...)
	clear(raw)
	if len(result) == 0 {
		return nil, errors.New("apple account secret is empty")
	}
	return result, nil
}

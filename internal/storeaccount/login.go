package storeaccount

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var ErrAuthCodeRequired = errors.New("apple account verification code is required")

const (
	maximumResponseBytes = int64(1 << 20)
)

var (
	documentXMLPattern = regexp.MustCompile(`(?is)<Document\b[^>]*>(.*)</Document>`)
	plistXMLPattern    = regexp.MustCompile(`(?is)<plist\b[^>]*>.*?</plist>`)
	dictXMLPattern     = regexp.MustCompile(`(?is)<dict\b[^>]*>.*</dict>`)
)

// Login authenticates directly with the Apple Store using a SAP action
// signature produced by the ARM64 Unicorn runtime. It returns a standalone
// session and never reads the host operating system's account database.
func Login(ctx context.Context, email string, password []byte, authCode string, hardwareID []byte) (*Session, error) {
	if ctx == nil {
		return nil, errors.New("apple account login context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	email = strings.TrimSpace(email)
	if email == "" || len(email) > 1024 || len(password) == 0 || len(password) > 8192 {
		return nil, errors.New("apple account email and password are required")
	}
	if len(hardwareID) != 6 {
		return nil, errors.New("apple account login requires a six-byte machine identity")
	}
	return loginNativeStore(ctx, email, password, authCode, hardwareID)
}

func serializeHTTPCookies(cookies []*http.Cookie) []sessionCookie {
	result := make([]sessionCookie, 0, len(cookies))
	for _, cookie := range cookies {
		if cookie == nil || cookie.Name == "" || cookie.Value == "" {
			continue
		}
		expires := cookie.Expires.Unix()
		if cookie.Expires.IsZero() {
			expires = time.Now().Add(24 * time.Hour).Unix()
		}
		result = append(result, sessionCookie{
			name: cookie.Name, value: []byte(cookie.Value), domain: cookie.Domain,
			expiresEpoch: expires,
		})
	}
	return result
}

func normalizePlist(body []byte) []byte {
	normalized := bytes.TrimSpace(body)
	if match := documentXMLPattern.FindSubmatch(normalized); len(match) >= 2 {
		normalized = bytes.TrimSpace(match[1])
	}
	if match := plistXMLPattern.Find(normalized); len(match) != 0 {
		normalized = bytes.TrimSpace(match)
	}
	if match := dictXMLPattern.Find(normalized); len(match) != 0 {
		return bytes.TrimSpace(match)
	}
	if bytes.Contains(normalized, []byte("<key>")) {
		return append(append([]byte("<dict>"), normalized...), []byte("</dict>")...)
	}
	return normalized
}

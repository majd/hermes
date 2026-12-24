package storeaccount

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/majd/hermes/internal/pins"
	"howett.net/plist"
)

// Session is an authenticated Apple Store session held only in memory.
type Session struct {
	dsid          uint64
	passwordToken []byte
	storefront    string
	pod           string
	cookies       []sessionCookie
}

type sessionCookie struct {
	name         string
	value        []byte
	domain       string
	expiresEpoch int64
}

func (session *Session) validate() error {
	if session == nil || session.dsid == 0 || len(session.passwordToken) == 0 ||
		session.storefront == "" || (session.pod != "" && !validPod(session.pod)) || len(session.cookies) > 64 {
		return errors.New("ephemeral Apple account session is incomplete")
	}
	return nil
}

// DSID returns the numeric account identifier used to verify IPA ownership.
func (session *Session) DSID() uint64 {
	if session == nil {
		return 0
	}
	return session.dsid
}

// Clear removes reusable account secrets from the in-memory session.
func (session *Session) Clear() {
	if session == nil {
		return
	}
	clear(session.passwordToken)
	for index := range session.cookies {
		clear(session.cookies[index].value)
	}
	clear(session.cookies)
	*session = Session{}
}

func validPod(value string) bool {
	if len(value) == 0 || len(value) > 3 || value[0] == '0' {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

// Authorize performs one macOS-style machine authorization. Nothing is
// persisted; callers own and must clear the returned key material.
func Authorize(ctx context.Context, session *Session, deviceGUID, token, kbsync []byte, version, build, machine string) ([]byte, error) {
	if err := validateAuthorization(ctx, session, deviceGUID, token, kbsync, version, build, machine); err != nil {
		return nil, err
	}
	request, payload, err := newAuthorizationRequest(ctx, session, deviceGUID, token, kbsync, version, build, machine)
	if err != nil {
		return nil, err
	}
	defer clear(payload)
	client := &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("apple account authorization redirect is not allowed")
	}}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("send Apple account authorization request: %w", err)
	}
	defer response.Body.Close()
	return decodeAuthorizationResponse(response)
}

func validateAuthorization(ctx context.Context, session *Session, deviceGUID, token, kbsync []byte, profile ...string) error {
	if ctx == nil {
		return errors.New("apple account authorization context is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(kbsync) == 0 || len(kbsync) > 1<<20 {
		return errors.New("apple account kbsync has an invalid size")
	}
	if len(deviceGUID) == 0 || len(deviceGUID) > 20 {
		return errors.New("apple account authorization requires a runtime device GUID of at most 20 bytes")
	}
	if len(token) != 4 {
		return errors.New("apple account authorization token must contain four bytes")
	}
	for _, value := range profile {
		if value == "" || len(value) > 64 || strings.ContainsAny(value, "\r\n") {
			return errors.New("apple account authorization has an invalid mobile profile")
		}
	}
	return session.validate()
}

func newAuthorizationRequest(ctx context.Context, session *Session, deviceGUID, token, kbsync []byte, version, build, machine string) (*http.Request, []byte, error) {
	machineName, err := os.Hostname()
	if err != nil || machineName == "" {
		machineName = "Hermes"
	}
	payload, err := plist.Marshal(map[string]any{
		"guid":        strings.ToUpper(hex.EncodeToString(deviceGUID)),
		"kbsync":      kbsync,
		"machineName": machineName,
		"ownerDsid":   session.dsid,
		"reason":      "refetch",
		"token":       token,
	}, plist.XMLFormat)
	if err != nil {
		return nil, nil, fmt.Errorf("encode Apple account authorization request: %w", err)
	}
	endpoint := authorizationEndpoint(session.pod)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		clear(payload)
		return nil, nil, fmt.Errorf("create Apple account authorization request: %w", err)
	}
	dsid := strconv.FormatUint(session.dsid, 10)
	request.Header.Set("Content-Type", "application/x-apple-plist")
	request.Header.Set("User-Agent", fmt.Sprintf("itunesstored/1.0 iOS/%s model/%s build/%s", version, machine, build))
	request.Header.Set("X-Apple-Connection-Type", "WiFi")
	request.Header.Set("X-Apple-I-Locale", "en_US")
	request.Header.Set("X-Apple-Partner", "origin.0")
	request.Header.Set("X-Apple-Store-Front", session.storefront)
	request.Header.Set("X-Dsid", dsid)
	request.Header.Set("iCloud-DSID", dsid)
	request.Header.Set("X-Token", string(session.passwordToken))
	requestURL, _ := url.Parse(endpoint)
	for _, cookie := range session.cookies {
		if cookie.name == "" || len(cookie.value) == 0 || cookie.expiresEpoch <= time.Now().Unix() {
			continue
		}
		domain := strings.TrimPrefix(strings.ToLower(cookie.domain), ".")
		if domain != "" && requestURL.Hostname() != domain && !strings.HasSuffix(requestURL.Hostname(), "."+domain) {
			continue
		}
		request.AddCookie(&http.Cookie{Name: cookie.name, Value: string(cookie.value)})
	}
	return request, payload, nil
}

func decodeAuthorizationResponse(response *http.Response) ([]byte, error) {
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("apple account authorization returned HTTP %d", response.StatusCode)
	}
	var result struct {
		FailureType  any    `plist:"failureType"`
		Keybag       []byte `plist:"keybag"`
		DiversityBag []byte `plist:"diversitybag"`
	}
	responseData, err := io.ReadAll(io.LimitReader(response.Body, maximumResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read Apple account authorization response: %w", err)
	}
	defer clear(responseData)
	if int64(len(responseData)) > maximumResponseBytes {
		return nil, errors.New("apple account authorization response is too large")
	}
	if _, err := plist.Unmarshal(normalizePlist(responseData), &result); err != nil {
		return nil, fmt.Errorf("decode Apple account authorization response: %w", err)
	}
	if result.FailureType != nil {
		clear(result.Keybag)
		clear(result.DiversityBag)
		return nil, errors.New("apple account machine authorization was rejected")
	}
	if len(result.Keybag) == 0 || len(result.Keybag) > 1<<20 || len(result.DiversityBag) > 1<<20 {
		clear(result.Keybag)
		clear(result.DiversityBag)
		return nil, errors.New("apple account authorization returned no usable keybag")
	}
	clear(result.DiversityBag)
	return result.Keybag, nil
}

func authorizationEndpoint(pod string) string {
	host := pins.PrivateAppStoreAPIDomain
	if validPod(pod) {
		host = "p" + pod + pins.PodAppStoreDomainSuffix
	}
	return "https://" + host + pins.MachineAuthorizationPath
}

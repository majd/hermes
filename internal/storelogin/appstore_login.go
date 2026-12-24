package storelogin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	gohttp "net/http"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/majd/hermes/internal/storelogin/runtime/http"
)

var (
	ErrAuthCodeRequired = errors.New("auth code is required")
)

type authenticationMachineActionError struct {
	action string
	data   string
}

func (e *authenticationMachineActionError) Error() string {
	return "apple requested an authentication machine action: " + e.action
}

const (
	maxAuthenticationRequestAttempts = 3
	maxAuthenticationRedirects       = 4
	authenticationRetryDelay         = 10 * time.Second
	maxAuthenticationRetryDelay      = 30 * time.Second
)

type LoginInput struct {
	Email    string
	Password string
	AuthCode string
}

type LoginOutput struct {
	Account Account
}

func (t *appstore) Login(input LoginInput) (LoginOutput, error) {
	return t.nativeLogin(input)
}

func (t *appstore) legacyLogin(input LoginInput) (LoginOutput, error) {
	authCode, err := normalizeAuthCode(input.AuthCode)
	if err != nil {
		return LoginOutput{}, err
	}
	if countryCode := phoneNumberStorefrontCountryCode(input.Email); countryCode != "" {
		if _, err = t.discoverStorefrontID(countryCode); err != nil {
			return LoginOutput{}, fmt.Errorf("failed to discover storefronts: %w", err)
		}
	}
	macAddr, err := t.machine.MacAddress()
	if err != nil {
		return LoginOutput{}, fmt.Errorf("failed to get mac address: %w", err)
	}
	guid, machineID, err := machineIdentity(macAddr)
	if err != nil {
		return LoginOutput{}, err
	}
	bag, err := t.bag(guid)
	if err != nil {
		return LoginOutput{}, fmt.Errorf("failed to get bag: %w", err)
	}
	if t.actionSignerFactory == nil {
		return LoginOutput{}, errors.New("SAP action signer is not configured")
	}
	signer, err := t.actionSignerFactory(bag.SAPConfig, machineID)
	if err != nil {
		return LoginOutput{}, fmt.Errorf("failed to initialize SAP action signer: %w", err)
	}
	if signer == nil {
		return LoginOutput{}, errors.New("SAP action signer factory returned nil")
	}
	acc, loginErr := t.login(input.Email, input.Password, authCode, guid, bag.SAPConfig.AuthEndpoint, signer)
	closeErr := signer.Close()
	if closeErr != nil {
		closeErr = fmt.Errorf("failed to close SAP action signer: %w", closeErr)
	}
	if loginErr != nil {
		if closeErr != nil {
			return LoginOutput{}, errors.Join(loginErr, closeErr)
		}
		return LoginOutput{}, loginErr
	}
	output := LoginOutput{Account: acc}
	if closeErr != nil {
		return output, closeErr
	}
	return output, nil
}

func normalizeAuthCode(code string) (string, error) {
	if code == "" {
		return "", nil
	}
	code = strings.TrimSpace(code)
	if strings.HasPrefix(code, "\x1b[200~") && strings.HasSuffix(code, "\x1b[201~") {
		code = strings.TrimSuffix(strings.TrimPrefix(code, "\x1b[200~"), "\x1b[201~")
	}
	code = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, code)
	if len(code) != 6 || strings.IndexFunc(code, func(r rune) bool { return r < '0' || r > '9' }) != -1 {
		return "", errors.New("2FA code must contain exactly six digits")
	}
	return code, nil
}

type loginDialogActionResult struct {
	Kind string `plist:"kind,omitempty"`
	URL  string `plist:"url,omitempty"`
}

type loginDialogResult struct {
	Message            string                  `plist:"message,omitempty"`
	Explanation        string                  `plist:"explanation,omitempty"`
	OKButtonString     string                  `plist:"okButtonString,omitempty"`
	OKButtonAction     loginDialogActionResult `plist:"okButtonAction,omitempty"`
	CancelButtonString string                  `plist:"cancelButtonString,omitempty"`
}

type loginResult struct {
	FailureType         string            `plist:"failureType,omitempty"`
	CustomerMessage     string            `plist:"customerMessage,omitempty"`
	Dialog              loginDialogResult `plist:"dialog,omitempty"`
	DirectoryServicesID string            `plist:"dsPersonId,omitempty"`
	PasswordToken       string            `plist:"passwordToken,omitempty"`
}

var storeCookieDSIDPattern = regexp.MustCompile(`(?:^|[ ,])mz_at(?:0|_ssl)-([0-9]+)=`)

func (t *appstore) login(email, password, authCode, guid, endpoint string, signer ActionSigner) (Account, error) {
	request := t.loginRequest(email, password, authCode, guid, endpoint, 1, signer)
	redirects := 0
	var (
		err error
		res http.Result[loginResult]
	)
	for attempt := 1; ; {
		res, err = t.sendAuthenticationRequest(request)
		if err != nil {
			stage := "sign-in"
			if authCode != "" {
				stage = "2FA verification"
			}
			if redirects > 0 {
				stage += " at Store pod"
			}
			return Account{}, fmt.Errorf("%s request failed: %w", stage, err)
		}
		retry, redirect, err := t.parseLoginResponse(&res, attempt, authCode, request.URL)
		if err != nil {
			return Account{}, err
		}
		if !retry {
			break
		}
		if redirect != "" {
			if redirects == maxAuthenticationRedirects {
				return Account{}, authenticationRedirectError(errors.New("too many authentication redirects"), res.StatusCode, redirect)
			}
			redirects++
			request.URL = redirect
			continue
		}
		attempt++
		request = t.loginRequest(email, password, authCode, guid, request.URL, attempt, signer)
	}
	return accountFromLoginResult(res)
}

func accountFromLoginResult(res http.Result[loginResult]) (Account, error) {
	sf, err := res.GetHeader(HTTPHeaderStoreFront)
	if errors.Is(err, http.ErrHeaderNotFound) {
		sf, err = res.GetHeader(HTTPHeaderRequestStoreFront)
	}
	if err != nil {
		return Account{}, NewErrorWithMetadata(fmt.Errorf("failed to get storefront header: %w", err), res)
	}
	pod, err := res.GetHeader(HTTPHeaderPod)
	if err != nil && !errors.Is(err, http.ErrHeaderNotFound) {
		return Account{}, NewErrorWithMetadata(fmt.Errorf("failed to get pod header: %w", err), res)
	}
	directoryServicesID := res.Data.DirectoryServicesID
	if directoryServicesID == "" {
		directoryServicesID = authenticationResponseDSID(res.Headers)
	}
	if directoryServicesID == "" {
		return Account{}, NewErrorWithMetadata(errors.New("apple returned no directory services identifier"), res)
	}
	return Account{
		PasswordToken:       res.Data.PasswordToken,
		DirectoryServicesID: directoryServicesID,
		StoreFront:          sf,
		Pod:                 pod,
	}, nil
}

func (t *appstore) sendAuthenticationRequest(request http.Request) (http.Result[loginResult], error) {
	statuses := make([]string, 0, maxAuthenticationRequestAttempts)
	onlyHTTP := true
	sleep := t.authRetrySleep
	if sleep == nil {
		sleep = time.Sleep
	}
	for attempt := 1; ; attempt++ {
		result, err := t.loginClient.Send(request)
		status, retry := retryableAuthenticationError(err)
		if !retry {
			if err != nil {
				return result, authenticationRequestError(err)
			}
			return result, nil
		}
		outcome := fmt.Sprintf("HTTP %d", status)
		if status == 0 {
			outcome = "transport error"
			onlyHTTP = false
		}
		statuses = append(statuses, outcome)
		if attempt == maxAuthenticationRequestAttempts {
			summary := strings.Join(statuses, ", ")
			if onlyHTTP {
				summary = strings.ReplaceAll(summary, ", HTTP ", ", ")
			}
			return result, fmt.Errorf(
				"authentication request failed after %d attempts (%s): %w",
				maxAuthenticationRequestAttempts, summary, authenticationRequestError(err),
			)
		}
		delay := min(authenticationRetryDelay<<(attempt-1), maxAuthenticationRetryDelay)
		var (
			responseErr  *http.UnexpectedResponseError
			transportErr *http.TransportError
			retryAfter   string
		)
		if errors.As(err, &responseErr) {
			retryAfter = responseErr.RetryAfter
		} else if errors.As(err, &transportErr) {
			retryAfter = transportErr.RetryAfter
		}
		if requested, ok := authenticationRetryAfter(retryAfter, time.Now()); ok {
			if requested > maxAuthenticationRetryDelay {
				return result, fmt.Errorf("apple requested a wait longer than %s; try again later: %w", maxAuthenticationRetryDelay, err)
			}
			delay = max(requested, time.Second)
		}
		sleep(delay)
	}
}

func retryableAuthenticationError(err error) (int, bool) {
	var responseErr *http.UnexpectedResponseError
	if !errors.As(err, &responseErr) {
		var transportErr *http.TransportError
		if !errors.As(err, &transportErr) || errors.Is(err, context.Canceled) {
			return 0, false
		}
		for cause := transportErr.Err; cause != nil; cause = errors.Unwrap(cause) {
			if networkErr, ok := cause.(net.Error); ok && networkErr.Timeout() {
				return 0, true
			}
		}
		return 0, errors.Is(transportErr, io.EOF) || errors.Is(transportErr, io.ErrUnexpectedEOF) ||
			errors.Is(transportErr, syscall.ECONNRESET) || errors.Is(transportErr, syscall.EPIPE)
	}
	status := responseErr.StatusCode
	retry := status == gohttp.StatusNoContent ||
		status == gohttp.StatusForbidden ||
		status == gohttp.StatusNotFound ||
		status == gohttp.StatusTooManyRequests ||
		status/100 == 5
	return status, retry
}

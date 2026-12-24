package storelogin

import (
	"errors"
	"fmt"
	gohttp "net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/majd/hermes/internal/pins"
	"github.com/majd/hermes/internal/storelogin/runtime/http"
)

func (t *appstore) parseLoginResponse(res *http.Result[loginResult], attempt int, authCode, endpoint string) (bool, string, error) {
	var (
		retry    bool
		redirect string
		err      error
	)
	switch action, dialogErr := authenticationMachineAction(res.Headers), authenticationDialogError(res.Data); {
	case action != nil:
		err = action
	case dialogErr != nil:
		err = NewErrorWithMetadata(dialogErr, res)
	case res.StatusCode >= gohttp.StatusMultipleChoices && res.StatusCode < gohttp.StatusBadRequest:
		redirect, err = authenticationRedirect(res, endpoint)
		if err != nil {
			location, _ := res.GetHeader("location")
			return false, "", authenticationRedirectError(err, res.StatusCode, location)
		}
		retry = true
	case attempt == 1 && res.Data.FailureType == FailureTypeInvalidCredentials:
		retry = true
	case res.Data.FailureType == "" && res.Data.CustomerMessage == CustomerMessageBadLogin:
		err = verificationError(authCode)
	case res.Data.FailureType == "" && res.Data.CustomerMessage == CustomerMessageAccountDisabled:
		err = NewErrorWithMetadata(errors.New("account is disabled"), res)
	case res.Data.FailureType != "":
		err = loginFailureError(res)
	case res.StatusCode != gohttp.StatusOK || res.Data.PasswordToken == "":
		err = fmt.Errorf("apple returned no usable authentication response (HTTP %d): missing account credentials or unexpected status; try again later or from another network", res.StatusCode)
	}
	return retry, redirect, err
}

func verificationError(authCode string) error {
	if authCode == "" {
		return ErrAuthCodeRequired
	}
	return errors.New("apple did not complete verification; try a fresh 2FA code")
}

func authenticationRedirect(res *http.Result[loginResult], endpoint string) (string, error) {
	redirect, err := res.GetHeader("location")
	if err != nil {
		return "", fmt.Errorf("failed to retrieve redirect location: %w", err)
	}
	if !http.IsAuthenticationRedirect(res.StatusCode) {
		return "", errors.New("unsupported authentication redirect status")
	}
	return resolveAuthenticationRedirect(endpoint, redirect)
}

func loginFailureError(res *http.Result[loginResult]) error {
	message := res.Data.CustomerMessage
	if message == "" {
		message = "something went wrong"
	}
	return NewErrorWithMetadata(errors.New(message), res)
}

func authenticationDialogError(result loginResult) error {
	dialog := result.Dialog
	if !hasAuthenticationDialog(dialog) {
		return nil
	}
	message := strings.TrimSpace(dialog.Message)
	explanation := strings.TrimSpace(dialog.Explanation)
	if message == "" {
		message = strings.TrimSpace(result.CustomerMessage)
	}
	actionURL := trustedAuthenticationDialogURL(dialog.OKButtonAction)
	if message == "" && explanation == "" && actionURL == "" {
		return nil
	}
	parts := make([]string, 0, 2)
	if message != "" {
		parts = append(parts, message)
	}
	if explanation != "" && explanation != message {
		parts = append(parts, explanation)
	}
	detail := strings.Join(parts, ": ")
	if detail == "" {
		detail = "Apple requires action before sign-in can continue"
	}
	if actionURL != "" {
		label := strings.TrimSpace(dialog.OKButtonString)
		if label == "" {
			label = "Continue"
		}
		detail += fmt.Sprintf(" (%s: %s)", label, actionURL)
	}
	return errors.New(detail)
}

func hasAuthenticationDialog(dialog loginDialogResult) bool {
	values := []string{dialog.Message, dialog.Explanation, dialog.OKButtonString, dialog.CancelButtonString, dialog.OKButtonAction.Kind, dialog.OKButtonAction.URL}
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

func trustedAuthenticationDialogURL(action loginDialogActionResult) string {
	if !strings.EqualFold(strings.TrimSpace(action.Kind), "OpenURL") {
		return ""
	}
	value, err := url.Parse(strings.TrimSpace(action.URL))
	if err != nil || value.Scheme != "https" || value.User != nil || value.Fragment != "" || value.Port() != "" && value.Port() != "443" {
		return ""
	}
	host := strings.ToLower(value.Hostname())
	if host != pins.AppleDomain && !strings.HasSuffix(host, "."+pins.AppleDomain) {
		return ""
	}
	return value.String()
}

func authenticationMachineAction(headers map[string]string) *authenticationMachineActionError {
	var action, data string
	for key, value := range headers {
		switch {
		case strings.EqualFold(key, "X-Apple-AMD-Action"):
			action = strings.TrimSpace(value)
		case strings.EqualFold(key, "X-Apple-AMD-Data"):
			data = strings.TrimSpace(value)
		}
	}
	if action == "" {
		return nil
	}
	return &authenticationMachineActionError{action: action, data: data}
}

func authenticationResponseDSID(headers map[string]string) string {
	for key, value := range headers {
		if strings.EqualFold(key, "X-Dsid") {
			return strings.TrimSpace(value)
		}
	}
	for key, value := range headers {
		if !strings.EqualFold(key, "Set-Cookie") {
			continue
		}
		match := storeCookieDSIDPattern.FindStringSubmatch(value)
		if len(match) == 2 {
			return match[1]
		}
	}
	return ""
}

func resolveAuthenticationRedirect(endpoint, location string) (string, error) {
	base, err := url.Parse(endpoint)
	if err != nil {
		return "", errors.New("invalid authentication redirect base URL")
	}
	reference, err := url.Parse(strings.TrimSpace(location))
	if err != nil || strings.TrimSpace(location) == "" {
		return "", errors.New("invalid authentication redirect location")
	}
	destination := base.ResolveReference(reference).String()
	if err := validateAuthenticationEndpoint(destination); err != nil {
		return "", fmt.Errorf("invalid authentication redirect: %w", err)
	}
	return destination, nil
}

func authenticationRedirectError(err error, status int, location string) error {
	destination := "invalid URL"
	if parsed, parseErr := url.Parse(location); parseErr == nil {
		destination = (&url.URL{Scheme: parsed.Scheme, Host: parsed.Host, Path: parsed.Path}).String()
	}
	return NewErrorWithMetadata(fmt.Errorf("%w (HTTP %d)", err, status), map[string]any{
		"statusCode":  status,
		"destination": destination,
	})
}

func (t *appstore) loginRequest(email, password, authCode, guid, endpoint string, attempt int, signer ActionSigner) http.Request {
	headers := map[string]string{
		"Content-Type": "application/x-apple-plist",
		"User-Agent":   storeAuthenticationUserAgent,
	}
	for key, values := range t.authenticationHeaders {
		if strings.EqualFold(key, "X-Apple-I-MD") || strings.EqualFold(key, "X-Apple-I-MD-M") {
			continue
		}
		headers[key] = strings.Join(values, ", ")
	}
	if value := t.authenticationHeaders.Get("X-Apple-I-MD"); value != "" {
		headers["X-Apple-AMD"] = value
	}
	if value := t.authenticationHeaders.Get("X-Apple-I-MD-M"); value != "" {
		headers["X-Apple-AMD-M"] = value
	}
	request := http.Request{
		Method:         http.MethodPOST,
		URL:            endpoint,
		ResponseFormat: http.ResponseFormatXML,
		ActionSigner:   signer,
		NoRedirects:    true,
		Headers:        headers,
		Payload: &http.XMLPayload{
			Content: map[string]any{
				"appleId":  email,
				"attempt":  strconv.Itoa(attempt),
				"guid":     guid,
				"password": fmt.Sprintf("%s%s", password, strings.ReplaceAll(authCode, " ", "")),
				"rmp":      "0",
				"why":      "signIn",
			},
		},
	}
	if storefront := t.storefrontID(phoneNumberStorefrontCountryCode(email)); storefront != "" {
		request.Headers["X-Apple-Store-Front"] = storefront
	}
	return request
}

func authenticationRequestError(err error) error {
	var responseErr *http.UnexpectedResponseError
	if !errors.As(err, &responseErr) {
		return err
	}
	if responseErr.StatusCode == gohttp.StatusTooManyRequests {
		return fmt.Errorf("apple rate limited authentication; try again later: %w", err)
	}
	return fmt.Errorf("apple returned no usable authentication response; try again later or from another network: %w", err)
}

func authenticationRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil {
		if seconds > uint64(maxAuthenticationRetryDelay/time.Second) {
			return maxAuthenticationRetryDelay + time.Second, true
		}
		return time.Duration(seconds) * time.Second, true
	}
	if date, err := gohttp.ParseTime(value); err == nil {
		return max(time.Duration(0), date.Sub(now)), true
	}
	return 0, false
}

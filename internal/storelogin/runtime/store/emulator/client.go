package emulator

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/majd/hermes/internal/pins"
	"howett.net/plist"
)

// Request keeps caller session storage and package assembly outside the guest.
// Encoding, protocol handling and response interpretation execute in Apple code.
type Request struct {
	Timeout                        time.Duration
	URL, Method, Operation, Format string
	Headers                        http.Header
	Parameters                     map[string]any
	Body, HardwareID               []byte
	Bag                            map[string]any
	Sign                           func([]byte) ([]byte, error)
	Transport                      func(*http.Request) (*http.Response, error)
	Stream, Raw, NoRedirects       bool
}

func (r *Runtime) Execute(input Request) (response *http.Response, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = recoveredError("Store request preparation", failure)
		}
		if err != nil && r.lastResponse != nil && r.streamResponse {
			_ = r.lastResponse.Body.Close()
		}
	}()
	if err := r.configureExecution(input); err != nil {
		return nil, err
	}
	account, bag, session, parameters, err := r.requestContext(input)
	if err != nil {
		return nil, err
	}
	request, err := r.buildRequest(account, bag, input, parameters)
	if err != nil {
		return nil, err
	}
	if err := r.prepareRequest(request, account, bag, input); err != nil {
		return nil, err
	}
	result, requestErr := r.sendRequest(session, request)
	return r.finishRequest(input, result, requestErr)
}

func (r *Runtime) configureExecution(input Request) error {
	if input.Transport == nil {
		return errors.New("store transport is not configured")
	}
	if len(input.HardwareID) != 6 {
		return errors.New("invalid Store hardware identity")
	}
	r.hardwareID = append([]byte(nil), input.HardwareID...)
	r.transport, r.streamResponse, r.noRedirects = input.Transport, input.Stream, input.NoRedirects
	r.authRequest = input.Operation == "authenticate"
	return nil
}

func (r *Runtime) requestContext(input Request) (uint64, uint64, uint64, map[string]any, error) {
	var saved map[string]any
	if dsid := input.Headers.Get("X-Dsid"); dsid != "" {
		saved = map[string]any{"directoryServicesIdentifier": dsid, "passwordToken": input.Headers.Get("X-Token"), "storeFront": input.Headers.Get("X-Apple-Store-Front"), "email": ""}
	}
	account, err := r.ephemeralAccount(saved)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	bag, err := r.requestBag(input)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	session, err := r.newSession()
	if err != nil {
		return 0, 0, 0, nil, err
	}
	parameters, err := r.requestParameters(input, account, bag, session)
	return account, bag, session, parameters, err
}

func (r *Runtime) requestBag(input Request) (uint64, error) {
	if len(input.Bag) == 0 {
		return 0, nil
	}
	values := map[string]any{}
	maps.Copy(values, input.Bag)
	if nested, ok := values["urlBag"].(map[string]any); ok {
		maps.Copy(values, nested)
	}
	if input.Operation == "purchase" {
		values["buyProduct"] = input.URL
	}
	return r.frozenBagFromValues(values)
}

func (r *Runtime) requestParameters(input Request, account, bag, session uint64) (map[string]any, error) {
	if input.Operation != "authenticate" {
		_, err := r.Invoke(session, "setDelegate:", r.interactiveDelegate())
		return input.Parameters, err
	}
	if input.Sign == nil {
		return nil, errors.New("authentication requires a SAP signer")
	}
	if _, err := r.Invoke(account, "setUsername:", r.importValue(input.Parameters["appleId"])); err != nil {
		return nil, err
	}
	task, err := r.newCredentialTask(account, bag, fmt.Sprint(input.Parameters["password"]), 0)
	if err != nil {
		return nil, err
	}
	value, err := r.Invoke(task, "_createAuthenticateRequestParametersForAccount:", account)
	if err != nil {
		return nil, err
	}
	built, err := r.Export(value)
	if err != nil {
		return nil, err
	}
	parameters := built.(map[string]any)
	if !strings.EqualFold(fmt.Sprint(parameters["guid"]), hex.EncodeToString(input.HardwareID)) {
		return nil, errors.New("authentication hardware identity mismatch")
	}
	for _, key := range []string{"attempt", "why"} {
		if value, ok := input.Parameters[key]; ok {
			parameters[key] = value
		}
	}
	_, err = r.Invoke(session, "setDelegate:", task)
	return parameters, err
}

func (r *Runtime) buildRequest(account, bag uint64, input Request, parameters map[string]any) (uint64, error) {
	if input.Operation == "purchase" {
		return r.purchaseRequest(account, bag, input)
	}
	if parameters != nil {
		return r.encodeRequest(account, bag, input.Method, input.URL, parameters)
	}
	request, err := r.Invoke(r.New("AMSURLRequest", nil), "initWithURL:cachePolicy:timeoutInterval:", r.New("NSURL", input.URL), 0)
	if err == nil {
		_, err = r.Invoke(request, "setHTTPMethod:", r.New("NSString", input.Method))
	}
	if err == nil && input.Body != nil {
		_, err = r.Invoke(request, "setHTTPBody:", r.New("NSData", input.Body))
	}
	return request, err
}

func (r *Runtime) prepareRequest(request, account, bag uint64, input Request) error {
	if err := r.configureRequest(request, account, bag, input.Stream || input.Raw); err != nil {
		return err
	}
	for key, values := range input.Headers {
		if strings.EqualFold(key, "Content-Length") {
			continue
		}
		if _, err := r.Invoke(request, "setValue:forHTTPHeaderField:", r.New("NSString", strings.Join(values, ", ")), r.New("NSString", key)); err != nil {
			return err
		}
	}
	if input.Sign == nil {
		return nil
	}
	body, err := r.Invoke(request, "HTTPBody")
	if err != nil {
		return err
	}
	if body == 0 {
		return errors.New("signed request has no body")
	}
	signature, err := input.Sign(r.objects[body].Value.([]byte))
	if err != nil {
		return fmt.Errorf("sign Store request: %w", err)
	}
	_, err = r.Invoke(request, "setValue:forHTTPHeaderField:", r.New("NSString", base64.StdEncoding.EncodeToString(signature)), r.New("NSString", "X-Apple-ActionSignature"))
	return err
}

func (r *Runtime) finishRequest(input Request, result uint64, requestErr error) (*http.Response, error) {
	if r.transportError != nil {
		return nil, r.transportError
	}
	if requestErr != nil {
		var finance *FrameworkError
		if errors.As(requestErr, &finance) && r.lastResponse != nil && !input.Stream {
			return r.lastResponse, nil
		}
		return nil, requestErr
	}
	if r.lastResponse == nil {
		return nil, errors.New("store session returned no HTTP response")
	}
	if input.Stream || input.Raw {
		return r.lastResponse, nil
	}
	object, err := r.Invoke(result, "object")
	if err != nil {
		return nil, err
	}
	if object != 0 {
		value, err := r.Export(object)
		if err != nil {
			return nil, err
		}
		var encoded []byte
		if input.Format == "json" || strings.Contains(strings.ToLower(r.lastResponse.Header.Get("Content-Type")), "json") {
			encoded, err = json.Marshal(value)
		} else {
			encoded, err = plist.Marshal(value, plist.XMLFormat)
		}
		if err != nil {
			return nil, fmt.Errorf("copy decoded Store response: %w", err)
		}
		r.lastResponse.Body = io.NopCloser(bytes.NewReader(encoded))
		r.lastResponse.ContentLength = int64(len(encoded))
		r.lastResponse.Header.Del("Content-Encoding")
		r.lastResponse.Header.Del("Content-Length")
	}
	return r.lastResponse, nil
}

func (r *Runtime) encodeRequest(account, bag uint64, method, endpoint string, parameters map[string]any) (uint64, error) {
	encoder, err := r.Invoke(r.New("AMSURLRequestEncoder", nil), "initWithBag:", bag)
	if err != nil {
		return 0, err
	}
	for selector, value := range map[string]uint64{"setAccount:": account, "setRequestEncoding:": 2, "setAnisetteType:": 0, "setMescalType:": 0, "setEnableRemoteSecuritySigning:": 0, "setUrlKnownToBeTrusted:": 1, "setShouldSetCookieHeader:": 0, "setShouldSetStorefrontHeader:": 0, "setDisableLoadURLMetrics:": 1} {
		if _, err = r.Invoke(encoder, selector, value); err != nil {
			return 0, err
		}
	}
	methodID := map[string]uint64{"GET": 2, "POST": 4, "PUT": 5}[method]
	if methodID == 0 {
		return 0, errors.New("unsupported encoded Store request method")
	}
	promise, err := r.Invoke(encoder, "requestWithMethod:URL:parameters:", methodID, r.New("NSURL", endpoint), r.importValue(parameters))
	if err != nil {
		return 0, err
	}
	return r.resolveAddress(promise)
}

func (r *Runtime) purchaseRequest(account, bag uint64, input Request) (uint64, error) {
	if bag == 0 {
		return 0, errors.New("purchase requires a Store bag")
	}
	if fmt.Sprint(input.Parameters["price"]) != "0" || input.Parameters["productType"] != "C" {
		return 0, errors.New("purchasing paid apps is not supported")
	}
	info, err := r.purchaseInfo(account, input.Parameters)
	if err != nil {
		return 0, err
	}
	encoder, err := r.configuredPurchaseEncoder(info, bag)
	if err != nil {
		return 0, err
	}
	for selector, value := range map[string]uint64{"setAnisetteType:": 0, "setMescalType:": 0, "setUrlKnownToBeTrusted:": 1, "setEnableRemoteSecuritySigning:": 0, "setDisableLoadURLMetrics:": 1, "setCompressRequestBody:": 0, "setShouldSetStorefrontHeader:": 0, "setShouldSetCookieHeader:": 0} {
		if _, err = r.Invoke(encoder, selector, value); err != nil {
			return 0, err
		}
	}
	promise, err := r.Invoke(encoder, "encodeRequest")
	if err != nil {
		return 0, err
	}
	request, err := r.resolveAddress(promise)
	if err != nil {
		return 0, err
	}
	if err := r.validatePurchaseRequest(request, input.Parameters); err != nil {
		return 0, err
	}
	return request, nil
}

func (r *Runtime) purchaseInfo(account uint64, parameters map[string]any) (uint64, error) {
	params, err := r.Invoke(r.New("AMSBuyParams", nil), "init")
	if err != nil {
		return 0, err
	}
	for key, value := range parameters {
		if _, err = r.Invoke(params, "setParameter:forKey:", r.importValue(value), r.New("NSString", key)); err != nil {
			return 0, err
		}
	}
	purchase, err := r.Invoke(r.New("AMSPurchase", nil), "initWithPurchaseType:buyParams:", 0, params)
	if err != nil {
		return 0, err
	}
	if _, err = r.Invoke(purchase, "setAccount:", account); err != nil {
		return 0, err
	}
	info, err := r.Invoke(r.New("AMSPurchaseInfo", nil), "initWithPurchase:", purchase)
	if err != nil {
		return 0, err
	}
	for selector, value := range map[string]uint64{"setAddKBSync:": 0, "setHasBeenAuthedForBuy:": 1} {
		if _, err = r.Invoke(info, selector, value); err != nil {
			return 0, err
		}
	}
	return info, nil
}

func (r *Runtime) validatePurchaseRequest(request uint64, parameters map[string]any) error {
	body, err := r.Invoke(request, "HTTPBody")
	if err != nil {
		return err
	}
	if body == 0 {
		return errors.New("purchase encoder returned no body")
	}
	var encoded map[string]any
	if _, err = plist.Unmarshal(r.objects[body].Value.([]byte), &encoded); err != nil {
		return errors.New("invalid encoded purchase")
	}
	for _, key := range []string{"price", "salableAdamId", "pricingParameters", "productType"} {
		if fmt.Sprint(encoded[key]) != fmt.Sprint(parameters[key]) {
			return errors.New("purchase encoder changed product or price")
		}
	}
	return nil
}

func allowedURL(value *url.URL, authenticated bool) bool {
	if value == nil || value.User != nil || value.Fragment != "" {
		return false
	}
	host := strings.ToLower(value.Hostname())
	if !authenticated {
		return host != "" && (value.Scheme == "https" || value.Scheme == "http")
	}
	apple := host == pins.AppleDomain || strings.HasSuffix(host, "."+pins.AppleDomain) || strings.HasSuffix(host, pins.MZStaticDomainSuffix) || strings.HasSuffix(host, pins.AppleCDNDomainSuffix)
	return apple && value.Scheme == "https"
}

type FrameworkError struct {
	Domain, Message string
	Code            int64
}

func (e *FrameworkError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s (%s/%d)", e.Message, e.Domain, e.Code)
	}
	return fmt.Sprintf("Store framework error %s/%d", e.Domain, e.Code)
}

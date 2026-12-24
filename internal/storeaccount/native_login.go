package storeaccount

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/majd/hermes/internal/sap"
	"github.com/majd/hermes/internal/storelogin"
)

var errEphemeralValueNotFound = errors.New("ephemeral authentication value not found")

var nativeLoginStates = struct {
	sync.Mutex
	states map[string]*nativeLoginState
}{states: make(map[string]*nativeLoginState)}

type nativeLoginState struct {
	sync.Mutex
	keychain *ephemeralKeychain
	jar      *ephemeralCookieJar
}

type ephemeralKeychain struct {
	values map[string][]byte
}

func (keychain *ephemeralKeychain) Get(key string) ([]byte, error) {
	value, ok := keychain.values[key]
	if !ok {
		return nil, errEphemeralValueNotFound
	}
	return append([]byte(nil), value...), nil
}

func (keychain *ephemeralKeychain) Set(key string, value []byte) error {
	if previous := keychain.values[key]; previous != nil {
		clear(previous)
	}
	keychain.values[key] = append([]byte(nil), value...)
	return nil
}

func (keychain *ephemeralKeychain) Remove(key string) error {
	if value := keychain.values[key]; value != nil {
		clear(value)
	}
	delete(keychain.values, key)
	return nil
}

func (keychain *ephemeralKeychain) clear() {
	for key, value := range keychain.values {
		clear(value)
		delete(keychain.values, key)
	}
}

type ephemeralCookieJar struct{ *cookiejar.Jar }

func (*ephemeralCookieJar) Save() error { return nil }

type fixedMachine struct{ hardwareID []byte }

func (machine fixedMachine) MacAddress() (string, error) {
	return net.HardwareAddr(machine.hardwareID).String(), nil
}

func loginNativeStore(ctx context.Context, email string, password []byte, authCode string, hardwareID []byte) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	accountKey := sha256.Sum256([]byte(strings.ToLower(email)))
	stateKey := hex.EncodeToString(hardwareID) + ":" + hex.EncodeToString(accountKey[:])
	state, err := nativeState(stateKey)
	if err != nil {
		return nil, err
	}
	state.Lock()
	defer state.Unlock()
	machineID := append([]byte(nil), hardwareID...)
	defer clear(machineID)
	store := storelogin.New(storelogin.Args{
		State:               state.keychain,
		CookieJar:           state.jar,
		Machine:             fixedMachine{hardwareID: machineID},
		ActionSignerFactory: nativeSignerFactory(ctx),
	})
	output, err := store.Login(storelogin.LoginInput{
		Email: email, Password: string(password), AuthCode: authCode,
	})
	if err != nil {
		if errors.Is(err, storelogin.ErrAuthCodeRequired) {
			return nil, ErrAuthCodeRequired
		}
		return nil, err
	}
	session, err := nativeSession(output.Account, state.jar)
	if err != nil {
		return nil, err
	}
	removeNativeState(stateKey, state)
	state.keychain.clear()
	return session, nil
}

func nativeSignerFactory(ctx context.Context) storelogin.ActionSignerFactory {
	return func(config storelogin.SAPConfig, identity []byte) (storelogin.ActionSigner, error) {
		signer, err := sap.NewSigner(ctx, sap.Config{SetupURL: config.SetupURL, CertificateURL: config.CertificateURL, Version: config.Version, HardwareID: identity})
		if err != nil {
			return nil, fmt.Errorf("initialize emulated SAP signer: %w", err)
		}
		return signer, nil
	}
}

func nativeSession(account storelogin.Account, jar *ephemeralCookieJar) (*Session, error) {
	dsid, err := strconv.ParseUint(account.DirectoryServicesID, 10, 64)
	if err != nil || dsid == 0 || account.PasswordToken == "" || account.StoreFront == "" {
		return nil, errors.New("apple returned an incomplete account session")
	}
	authorizationURL, err := url.Parse(authorizationEndpoint(account.Pod))
	if err != nil {
		return nil, fmt.Errorf("create Apple authorization URL: %w", err)
	}
	session := &Session{dsid: dsid, passwordToken: []byte(account.PasswordToken), storefront: account.StoreFront, pod: account.Pod, cookies: serializeHTTPCookies(jar.Cookies(authorizationURL))}
	if err := session.validate(); err != nil {
		session.Clear()
		return nil, err
	}
	return session, nil
}

func nativeState(key string) (*nativeLoginState, error) {
	nativeLoginStates.Lock()
	defer nativeLoginStates.Unlock()
	if state := nativeLoginStates.states[key]; state != nil {
		return state, nil
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("create Apple account cookie jar: %w", err)
	}
	state := &nativeLoginState{
		keychain: &ephemeralKeychain{values: make(map[string][]byte)},
		jar:      &ephemeralCookieJar{Jar: jar},
	}
	nativeLoginStates.states[key] = state
	return state, nil
}

func removeNativeState(key string, state *nativeLoginState) {
	nativeLoginStates.Lock()
	defer nativeLoginStates.Unlock()
	if nativeLoginStates.states[key] == state {
		delete(nativeLoginStates.states, key)
	}
}

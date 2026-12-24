package storelogin

import (
	"context"
	gohttp "net/http"
	"sync"
	"time"

	storehttp "github.com/majd/hermes/internal/storelogin/runtime/http"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
	"github.com/majd/hermes/internal/storelogin/runtime/sap/machine"
	"github.com/majd/hermes/internal/storelogin/runtime/store"
	"github.com/majd/hermes/internal/storelogin/runtime/storeauth"
)

type StateStore interface {
	Get(string) ([]byte, error)
	Set(string, []byte) error
}

type Machine interface {
	MacAddress() (string, error)
}

type Args struct {
	State               StateStore
	CookieJar           storehttp.CookieJar
	Machine             Machine
	ActionSignerFactory ActionSignerFactory
}

type appstore struct {
	keychain               StateStore
	loginClient            storehttp.Client[loginResult]
	bagClient              storehttp.Client[bagResult]
	storefrontClient       storehttp.Client[[]byte]
	storefrontsMu          sync.Mutex
	storefrontCountryCodes map[string]string
	actionSignerFactory    ActionSignerFactory
	authRetrySleep         func(time.Duration)
	machine                Machine
	authHTTP               *gohttp.Client
	authStateMu            sync.Mutex
	anisetteState          []byte
	authenticationHeaders  gohttp.Header
}

func New(args Args) *appstore {
	backend := store.New(args.CookieJar, args.Machine.MacAddress)
	clientArgs := storehttp.Args{CookieJar: args.CookieJar, Executor: backend.Client("request")}
	return &appstore{
		keychain:            args.State,
		loginClient:         storehttp.NewClient[loginResult](storehttp.Args{CookieJar: args.CookieJar, Authentication: true, Executor: backend.Client("authenticate")}),
		bagClient:           storehttp.NewClient[bagResult](storehttp.Args{CookieJar: args.CookieJar, Timeout: storehttp.DefaultAuthenticationTimeout, Executor: backend.Client("bag-direct")}),
		storefrontClient:    storehttp.NewClient[[]byte](clientArgs),
		actionSignerFactory: args.ActionSignerFactory,
		authRetrySleep:      time.Sleep,
		machine:             args.Machine,
		authHTTP:            storeauth.NewHTTPClient(args.CookieJar),
	}
}

func (t *appstore) generateKBSync(ctx context.Context, hardwareID []byte, dsid uint64) (string, error) {
	bundle, err := assets.Load(ctx)
	if err != nil {
		return "", err
	}
	data, err := machine.GenerateKBSync(ctx, bundle, hardwareID, dsid)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

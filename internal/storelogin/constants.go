package storelogin

import (
	"github.com/majd/hermes/internal/pins"
	storeprofile "github.com/majd/hermes/internal/storelogin/runtime/store/profile"
)

const (
	FailureTypeInvalidCredentials       = "-5000"
	FailureTypePasswordTokenExpired     = "2034"
	FailureTypeSignInRequired           = "2042"
	FailureTypeLicenseNotFound          = "9610"
	FailureTypeTemporarilyUnavailable   = "2059"
	FailureTypeLicenseAlreadyExists     = "5002"
	FailureTypeDeviceVerificationFailed = "1008"

	CustomerMessageBadLogin             = "MZFinance.BadLogin.Configurator_message"
	CustomerMessageAccountDisabled      = "Your account is disabled."
	CustomerMessageSubscriptionRequired = "Subscription Required"
	CustomerMessagePasswordChanged      = "Your password has changed."

	PrivateInitDomain = pins.PrivateInitDomain
	PrivateInitPath   = pins.PrivateInitPath

	PrivateAppStoreAPIDomain       = pins.PrivateAppStoreAPIDomain
	PrivateAppStoreAPIPathAuth     = pins.PrivateAppStoreAuthPath
	PrivateAppStoreNativeDomain    = pins.PrivateAppStoreNativeDomain
	PrivateAppStoreNativePath      = pins.PrivateAppStoreNativePath
	privateAppStoreProvisioningURL = pins.PrivateProvisioningURL
	PrivateAppStoreAPIPathPurchase = pins.PrivatePurchasePath
	PrivateAppStoreAPIPathDownload = pins.PrivateDownloadPath

	PrivatePurchaseDAAPBaseURL = pins.PrivatePurchaseDAAPBaseURL

	HTTPHeaderStoreFront        = "X-Set-Apple-Store-Front"
	HTTPHeaderRequestStoreFront = "X-Apple-Request-Store-Front"
	HTTPHeaderPod               = "pod"

	PricingParameterAppStore    = "STDQ"
	PricingParameterAppleArcade = "GAME"
)

var storeAuthenticationUserAgent = storeprofile.ConfiguratorUserAgent(pins.ConfiguratorLoginVersion, pins.ConfiguratorLoginWebKit)

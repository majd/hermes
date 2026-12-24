package http

import (
	"github.com/majd/hermes/internal/pins"
	storeprofile "github.com/majd/hermes/internal/storelogin/runtime/store/profile"
)

type ResponseFormat string

const (
	ResponseFormatJSON ResponseFormat = "json"
	ResponseFormatRaw  ResponseFormat = "raw"
	ResponseFormatXML  ResponseFormat = "xml"
)

var DefaultUserAgent = storeprofile.ConfiguratorUserAgent(pins.ConfiguratorDefaultVersion, pins.ConfiguratorDefaultWebKit)

func ConfiguratorUserAgent(version, webKit string) string {
	return storeprofile.ConfiguratorUserAgent(version, webKit)
}

package store

import (
	"net/http"
	"testing"
)

func TestRequestHeadersSetsUserAgent(t *testing.T) {
	source := http.Header{"X": {"1"}}
	result := requestHeaders(source, "op")
	if result.Get("User-Agent") == "" || source.Get("User-Agent") == "" {
		t.Error("user agent was not set")
	}
}

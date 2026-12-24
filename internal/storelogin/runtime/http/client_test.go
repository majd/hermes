package http

import "testing"

func TestAuthenticationRedirectStatus(t *testing.T) {
	if !IsAuthenticationRedirect(302) || IsAuthenticationRedirect(200) {
		t.Error("redirect status misclassified")
	}
}

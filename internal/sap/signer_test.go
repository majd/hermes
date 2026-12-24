package sap

import "testing"

func TestValidateConfigRejectsEmptyConfig(t *testing.T) {
	if err := validateConfig(Config{}); err == nil {
		t.Error("empty config accepted")
	}
}

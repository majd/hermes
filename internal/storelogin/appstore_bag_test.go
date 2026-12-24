package storelogin

import "testing"

func TestValidateSAPConfigRejectsEmptyConfig(t *testing.T) {
	if err := validateSAPConfig(SAPConfig{}); err == nil {
		t.Error("empty SAP config accepted")
	}
}

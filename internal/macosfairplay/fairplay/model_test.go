package fairplay

import "testing"

func TestAESCBCDecryptRejectsInvalidGeometry(t *testing.T) {
	if _, err := aesCBCDecrypt(nil, nil, nil); err == nil {
		t.Error("invalid AES input accepted")
	}
}

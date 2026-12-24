package recovery

import "testing"

func TestCurrentSUPFCertificateBounds(t *testing.T) {
	if !validCurrentSUPFCertificate(1, 1, 5) || validCurrentSUPFCertificate(0, 1, 5) {
		t.Error("certificate bounds misclassified")
	}
}

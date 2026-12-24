package storeaccount

import "testing"

func TestValidPod(t *testing.T) {
	if !validPod("123") || validPod("0") || validPod("12x") || validPod("1234") {
		t.Error("pod validation returned an incorrect result")
	}
}

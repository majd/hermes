package fairplay

import "testing"

func TestMacOSSINFMember(t *testing.T) {
	if got, err := macOSSINFMember("Payload/A.app", "SC_Info/A.sinf"); err != nil || got != "Payload/A.app/SC_Info/A.sinf" {
		t.Fatalf("%q, %v", got, err)
	}
}

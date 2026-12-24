package storelogin

import "testing"

type testMachine struct{}

func (testMachine) MacAddress() (string, error) { return "00:11:22:33:44:55", nil }

func TestNewClient(t *testing.T) {
	if New(Args{Machine: testMachine{}}) == nil {
		t.Error("nil client")
	}
}

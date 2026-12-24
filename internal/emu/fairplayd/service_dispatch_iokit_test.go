package fairplayd

import "testing"

func TestIOKitDispatchGroupsRejectUnknownSymbol(t *testing.T) {
	call := &dispatchCall{name: "_unknown", daemon: &Daemon{}}
	groups := []func() (bool, error){call.handleGroup8, call.handleGroup9, call.handleGroup10, call.handleGroup11, call.handleGroup12, call.handleGroup13}
	for index, group := range groups {
		if handled, err := group(); handled || err != nil {
			t.Errorf("group %d handled unknown symbol: %v, %v", index+8, handled, err)
		}
	}
}

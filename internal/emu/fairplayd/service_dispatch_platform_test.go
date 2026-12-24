package fairplayd

import "testing"

func TestPlatformDispatchGroupsRejectUnknownSymbol(t *testing.T) {
	call := &dispatchCall{name: "_unknown", daemon: &Daemon{}}
	groups := []func() (bool, error){call.handleGroup14, call.handleGroup15, call.handleGroup16, call.handleGroup17, call.handleGroup18, call.handleGroup19}
	for index, group := range groups {
		if handled, err := group(); handled || err != nil {
			t.Errorf("group %d handled unknown symbol: %v, %v", index+14, handled, err)
		}
	}
}

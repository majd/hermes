package fairplayd

import "testing"

func TestCoreDispatchGroupsRejectUnknownSymbol(t *testing.T) {
	call := &dispatchCall{name: "_unknown", daemon: &Daemon{}}
	groups := []func() (bool, error){call.handleGroup1, call.handleGroup2, call.handleGroup3, call.handleGroup4, call.handleGroup5, call.handleGroup6, call.handleGroup7}
	for index, group := range groups {
		if handled, err := group(); handled || err != nil {
			t.Errorf("group %d handled unknown symbol: %v, %v", index+1, handled, err)
		}
	}
}

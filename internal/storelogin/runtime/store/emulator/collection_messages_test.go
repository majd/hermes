package emulator

import "testing"

func TestInitializeCollectionValue(t *testing.T) {
	object := &Object{}
	(&Runtime{}).initializeCollectionValue(object, "NSArray")
	if values, ok := object.Value.([]uint64); !ok || len(values) != 0 {
		t.Fatalf("value = %#v", object.Value)
	}
}

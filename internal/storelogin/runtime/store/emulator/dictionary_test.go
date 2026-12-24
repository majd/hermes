package emulator

import "testing"

func TestStoreSwiftAnyRejectsMissingObject(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("missing object did not panic")
		}
	}()
	runtime := &Runtime{objects: map[uint64]*Object{}}
	runtime.storeSwiftAny(0, 0)
}

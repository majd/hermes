package machine

import "testing"

func TestNewXPCObjectCopiesData(t *testing.T) {
	s := &shims{xpcObjects: map[uint64]*xpcObject{}}
	input := []byte{1}
	object := s.newXPCObject(input)
	input[0] = 2
	if s.xpcObjects[object].data[0] != 1 {
		t.Error("XPC data was aliased")
	}
}

package profileassets

import (
	"bytes"
	"encoding/asn1"
	"encoding/binary"
	"testing"
)

func TestParseDeviceTreeIdentity(t *testing.T) {
	productID := []byte("01234567890123456789")
	tree := treeNode([]treeProperty{
		{name: "name", value: []byte("device-tree\x00")},
		{name: "compatible", value: []byte("iPhone10,6\x00D221AP\x00")},
	}, treeNode([]treeProperty{
		{name: "name", value: []byte("product\x00")},
		{name: "product-id", value: productID},
	}))
	encoded, err := asn1.Marshal(im4pPayload{Tag: "IM4P", Type: "dtre", Version: "D221AP", Data: tree})
	if err != nil {
		t.Fatal(err)
	}
	machine, model, gotProductID, err := parseDeviceTreeIdentity(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if machine != "iPhone10,6" || model != "D221AP" || !bytes.Equal(gotProductID, productID) {
		t.Fatalf("identity = %q, %q, %x", machine, model, gotProductID)
	}
}

func TestParseDeviceTreeIdentityRejectsIncompleteTree(t *testing.T) {
	tree := treeNode([]treeProperty{{name: "name", value: []byte("device-tree\x00")}})
	encoded, err := asn1.Marshal(im4pPayload{Tag: "IM4P", Type: "dtre", Version: "test", Data: tree})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := parseDeviceTreeIdentity(encoded); err == nil {
		t.Fatal("incomplete identity was accepted")
	}
}

func TestUnsignedInteger(t *testing.T) {
	for _, value := range []any{uint64(1), uint(2), int64(3), int(4)} {
		if number, ok := unsignedInteger(value); !ok || number == 0 {
			t.Fatalf("unsignedInteger(%T(%v)) = %d, %t", value, value, number, ok)
		}
	}
	for _, value := range []any{int64(-1), int(-1), "1"} {
		if _, ok := unsignedInteger(value); ok {
			t.Fatalf("unsignedInteger accepted %T(%v)", value, value)
		}
	}
}

type treeProperty struct {
	name  string
	value []byte
}

func treeNode(properties []treeProperty, children ...[]byte) []byte {
	var output bytes.Buffer
	_ = binary.Write(&output, binary.LittleEndian, uint32(len(properties)))
	_ = binary.Write(&output, binary.LittleEndian, uint32(len(children)))
	for _, property := range properties {
		var name [32]byte
		copy(name[:], property.name)
		output.Write(name[:])
		_ = binary.Write(&output, binary.LittleEndian, uint32(len(property.value)))
		output.Write(property.value)
		for output.Len()%4 != 0 {
			output.WriteByte(0)
		}
	}
	for _, child := range children {
		output.Write(child)
	}
	return output.Bytes()
}

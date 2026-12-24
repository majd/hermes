package fairplayiokit

import (
	"encoding/binary"
	"testing"

	"github.com/blacktop/go-macho"
	"github.com/blacktop/go-macho/types"
)

func TestPrelinkedGOTImports(t *testing.T) {
	file := &macho.File{Sections: []*types.Section{{
		Name: "__got", Seg: "__DATA_CONST", Addr: 0x1000, Size: 16, Offset: 8,
	}}}
	image := make([]byte, 24)
	binary.LittleEndian.PutUint64(image[8:16], 0xfffffff007123000)
	binary.LittleEndian.PutUint64(image[16:24], 0xfffffff007124000)
	imports, err := prelinkedGOTImports(file, image)
	if err != nil {
		t.Fatal(err)
	}
	if len(imports) != 2 || imports[0] != (prelinkedImport{slot: 0x1000, target: 0xfffffff007123000, offset: 8}) ||
		imports[1] != (prelinkedImport{slot: 0x1008, target: 0xfffffff007124000, offset: 16}) {
		t.Fatalf("unexpected imports: %+v", imports)
	}
	binary.LittleEndian.PutUint64(image[8:16], 0x123000)
	if _, err := prelinkedGOTImports(file, image); err == nil {
		t.Fatal("non-kernel GOT target was accepted")
	}
}

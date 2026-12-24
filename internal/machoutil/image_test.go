package machoutil

import (
	"math"
	"strings"
	"testing"

	"github.com/blacktop/go-macho"
)

func TestSegmentBounds(t *testing.T) {
	for _, tc := range []struct {
		segment macho.SegmentHeader
		length  uint64
		want    string
	}{{macho.SegmentHeader{Memsz: 8, Filesz: 9}, 16, "file data exceeds its memory size"},
		{macho.SegmentHeader{Addr: math.MaxUint64, Memsz: 1}, 16, "address range overflows"},
		{macho.SegmentHeader{Memsz: 8, Offset: math.MaxUint64, Filesz: 8}, 16, "data exceeds"},
		{macho.SegmentHeader{Memsz: 8, Offset: 12, Filesz: 8}, 16, "data exceeds"},
		{macho.SegmentHeader{Memsz: 8, Offset: 8, Filesz: 8}, 16, ""}} {
		if err := ValidateSegments("test", tc.length, []*macho.Segment{{SegmentHeader: tc.segment}}); (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("ValidateSegments(%+v) = %v", tc.segment, err)
		}
	}
	segments := []*macho.Segment{{Name: "text", Memsz: 16, Offset: 4, Filesz: 8}}
	for _, tc := range []struct {
		name               string
		offset, size, want uint64
		fail               bool
	}{{"text", 0, 8, 4, false}, {"text", 8, 1, 0, true}, {"text", 16, 1, 0, true}, {"text", math.MaxUint64, 1, 0, true}, {"absent", 0, 1, 0, true}} {
		if got, err := SegmentFileOffset("test", 12, segments, tc.name, tc.offset, tc.size); got != tc.want || (err != nil) != tc.fail {
			t.Fatalf("SegmentFileOffset(%+v) = %d, %v", tc, got, err)
		}
	}
}

func TestSymbolAddress(t *testing.T) {
	file := &macho.File{Symtab: &macho.Symtab{Syms: []macho.Symbol{{Name: "symbol", Value: 8}}}}
	for _, tc := range []struct {
		base, load, want uint64
		fail             bool
	}{{4, 16, 20, false}, {9, 0, 0, true}, {0, math.MaxUint64, 0, true}} {
		if got, err := SymbolAddress(file, "test", "symbol", tc.base, tc.load); got != tc.want || (err != nil) != tc.fail {
			t.Fatalf("SymbolAddress(%+v) = %d, %v", tc, got, err)
		}
	}
	if _, err := SymbolAddress(&macho.File{}, "test", "missing", 0, 0); err == nil {
		t.Fatal("missing symbol table accepted")
	}
}

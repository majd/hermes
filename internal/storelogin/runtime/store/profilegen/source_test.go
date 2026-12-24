package profilegen

import (
	"github.com/blacktop/go-macho"
	"testing"
)

func TestDependencyKindsEmpty(t *testing.T) {
	weak, delayed := dependencyKinds(&macho.File{})
	if len(weak) != 0 || len(delayed) != 0 {
		t.Error("empty image had dependencies")
	}
}

func TestPointerLoadSlot(t *testing.T) {
	if address, ok := pointerLoadSlot(0xf01eae48, 0xf942e108, 0x1a2c55d18); !ok || address != 0x1e02205c0 {
		t.Fatalf("pointer slot = %#x, %t", address, ok)
	}
	if address, ok := pointerLoadSlot(0xd0229bd1, 0x91256231, 0x1a2c92328); !ok || address != 0x1e800c958 {
		t.Fatalf("authenticated pointer slot = %#x, %t", address, ok)
	}
	if _, ok := pointerLoadSlot(0xf01eae48, 0xf942e129, 0x1a2c55d18); ok {
		t.Fatal("mismatched registers accepted")
	}
}

func TestMatchingBindingName(t *testing.T) {
	names := map[string]string{"___chkstk_darwin": "___chkstk_darwin", "_strlen": "_strlen"}
	if got := matchingBindingName("thread_chkstk_darwin", names); got != "___chkstk_darwin" {
		t.Fatalf("binding name = %q", got)
	}
	if got := matchingBindingName("_platform_strlen", names); got != "_strlen" {
		t.Fatalf("platform binding name = %q", got)
	}
}

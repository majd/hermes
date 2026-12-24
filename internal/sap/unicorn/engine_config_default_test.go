//go:build !windows

package unicorn

import "testing"

func TestConfigureEngineDefault(t *testing.T) {
	called := false
	engine := &Engine{api: api{ctl: func(uintptr, uint32, uint32) int32 { called = true; return 0 }}}
	if err := configureEngine(engine); err != nil || !called {
		t.Fatalf("configureEngine() = %v, called=%v", err, called)
	}
}

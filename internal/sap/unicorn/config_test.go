package unicorn

import "testing"

func TestConfigureTCGBufferUsesRequestedSize(t *testing.T) {
	var configured uint32
	engine := &Engine{api: api{ctl: func(_ uintptr, _ uint32, size uint32) int32 {
		configured = size
		return 0
	}}}
	if err := configureTCGBuffer(engine, 1024); err != nil || configured != 1024 {
		t.Fatalf("configureTCGBuffer() = %v, size=%d", err, configured)
	}
}

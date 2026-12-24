package unicornruntime

import "testing"

func TestInterpreterUsesMusl(t *testing.T) {
	if !interpreterUsesMusl("/lib/ld-musl-aarch64.so.1") || interpreterUsesMusl("/lib/ld-linux.so") {
		t.Error("musl interpreter misclassified")
	}
}

package recovery

import "testing"

func TestOuterWriterSeedDomain(t *testing.T) {
	got := outerWriterSeedStep(0)
	if got < outerWriterSeedBase || got >= outerWriterSeedBase+outerWriterSeedStates {
		t.Fatalf("seed = %#x", got)
	}
}

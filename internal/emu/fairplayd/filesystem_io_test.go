package fairplayd

import (
	"math"
	"os"
	"testing"
)

func TestReadFileRejectsInvalidTransfer(t *testing.T) {
	daemon := &Daemon{files: map[uint64]*os.File{}}
	result, err := daemon.readFile(1, 0, 1)
	if err != nil || result != math.MaxUint64 {
		t.Fatalf("readFile() = %#x, %v", result, err)
	}
}

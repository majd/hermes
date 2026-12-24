package emulator

import "testing"

func TestWriteProfilePagesEmpty(t *testing.T) {
	if err := writeProfilePages(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
}

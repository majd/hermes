package assets

import "testing"

func TestDeriveAEAKeySize(t *testing.T) {
	if key, err := deriveAEAKey([]byte{1}, nil, nil, 16); err != nil || len(key) != 16 {
		t.Fatalf("key length = %d, err = %v", len(key), err)
	}
}

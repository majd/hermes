package assets

import "testing"

func TestReadDyldSlideArrayEmpty(t *testing.T) {
	if got, err := readDyldSlideArray(dyldCacheMapping{}, 0, 0); err != nil || got != nil {
		t.Fatalf("%v %v", got, err)
	}
}

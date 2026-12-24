package machimage

import "testing"

func TestImagePreparationCacheRoundTrip(t *testing.T) {
	cache := &imagePreparationCache{}
	var key [32]byte
	value := imagePreparation{}
	cache.put(key, value)
	if _, ok := cache.get(key); !ok {
		t.Error("cached preparation missing")
	}
}

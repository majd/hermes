package assets

import "testing"

func TestEmptyStoreCacheContainsNoRange(t *testing.T) {
	cache := &StoreCache{cache: &dyldCache{}}
	if cache.Contains(1, 1) {
		t.Error("empty cache contained range")
	}
}

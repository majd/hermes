package profilegen

import "testing"

func TestRealizeStoreClassesEmpty(t *testing.T) {
	if err := (&bootstrapVM{}).realizeStoreClasses(nil); err != nil {
		t.Fatal(err)
	}
}

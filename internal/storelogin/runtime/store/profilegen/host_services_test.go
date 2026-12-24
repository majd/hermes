package profilegen

import "testing"

func TestHostRejectsUnknownName(t *testing.T) {
	if (&bootstrapVM{}).host("unknown") {
		t.Error("unknown host accepted")
	}
}

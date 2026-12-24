package fairplay

import "testing"

func TestPathsAliasIdenticalNames(t *testing.T) {
	if !pathsAlias("same", "same") {
		t.Error("identical paths did not alias")
	}
}

package profilegen

import "testing"

func TestValidSymbolEntryRejectsShortEntry(t *testing.T) {
	if validSymbolEntry(nil, 0, 0, 0, "") {
		t.Error("short symbol accepted")
	}
}

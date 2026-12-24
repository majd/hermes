package profilegen

import "testing"

func TestReferenceSectionClassification(t *testing.T) {
	if !isReferenceSection("__got") || isReferenceSection("__text") {
		t.Error("section misclassified")
	}
}

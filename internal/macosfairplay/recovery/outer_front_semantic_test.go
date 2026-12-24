package recovery

import "testing"

func TestOuterFrontPolynomialConstant(t *testing.T) {
	if got := outerFrontPolynomial(nil, []outerFrontTerm{{mask: 7}}); got != 7 {
		t.Fatalf("polynomial = %#x", got)
	}
}

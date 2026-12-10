package fhirpath_test

import (
	"testing"

	"github.com/gofhir/fhirpath"
)

// Plan 031 (FP-33): a quantity pair is asked whether it is decidable before it
// is compared; these benchmarks measure what that costs for linear, affine and
// calendar pairs, through the operators that ask.
func benchmarkQuantityExpression(b *testing.B, expr string) {
	b.Helper()
	compiled := fhirpath.MustCompile(expr)
	input := []byte(`{"resourceType":"Patient"}`)
	if _, err := compiled.Evaluate(input); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := compiled.Evaluate(input); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkQuantityCompareLinearEqual(b *testing.B) {
	benchmarkQuantityExpression(b, "1 'm' = 100 'cm'")
}

func BenchmarkQuantityCompareLinearOrder(b *testing.B) {
	benchmarkQuantityExpression(b, "1 'm' < 200 'cm'")
}

func BenchmarkQuantityCompareLinearEquivalent(b *testing.B) {
	benchmarkQuantityExpression(b, "4 'g' ~ 4040 'mg'")
}

func BenchmarkQuantityCompareAffineEqual(b *testing.B) {
	benchmarkQuantityExpression(b, "37 'Cel' = 310.15 'K'")
}

func BenchmarkQuantityCompareAffineEquivalent(b *testing.B) {
	benchmarkQuantityExpression(b, "1.5 'Cel' ~ 274.6 'K'")
}

func BenchmarkQuantityCompareCalendarEqual(b *testing.B) {
	benchmarkQuantityExpression(b, "1 day = 24 hours")
}

func BenchmarkQuantityCompareCalendarEquivalent(b *testing.B) {
	benchmarkQuantityExpression(b, "1 year ~ 1 'a'")
}

func BenchmarkQuantityCompareUndecidedEqual(b *testing.B) {
	benchmarkQuantityExpression(b, "1 '[pH]' = 1 'mol/L'")
}

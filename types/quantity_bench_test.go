package types

import (
	"fmt"
	"testing"
)

// Plan 028, criterio 4 (A4): el costo de Quantity.Equal y de Distinct sobre
// cantidades, para medir con benchstat contra a9cbfa7. BenchmarkDistinctQuantities1K
// y 20 (money_bench_test.go) quedan como están.

var benchEqualSink bool

func benchmarkEqual(b *testing.B, x, y Value) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		benchEqualSink = x.Equal(y)
	}
}

func BenchmarkQuantityEqualSameUnit(b *testing.B) {
	benchmarkEqual(b, mustQuantity("5 'mg'"), mustQuantity("5 'mg'"))
}

func BenchmarkQuantityEqualAcrossUnits(b *testing.B) {
	benchmarkEqual(b, mustQuantity("1 'g'"), mustQuantity("1000 'mg'"))
}

func BenchmarkQuantityEqualAffine(b *testing.B) {
	benchmarkEqual(b, mustQuantity("37 'Cel'"), mustQuantity("310.15 'K'"))
}

func BenchmarkQuantityEqualCalendar(b *testing.B) {
	benchmarkEqual(b, mustQuantity("1 hour"), mustQuantity("60 minutes"))
}

func BenchmarkQuantityEqualDimensionlessAgainstNumber(b *testing.B) {
	benchmarkEqual(b, mustQuantity("500 '%'"), NewInteger(5))
}

func BenchmarkQuantityEqualFHIRObjects(b *testing.B) {
	benchmarkEqual(b, object(`{"value":1,"code":"g","system":"http://unitsofmeasure.org"}`), object(`{"value":1000,"code":"mg","system":"http://unitsofmeasure.org"}`))
}

// mixedUnitQuantities son n cantidades en unidades de masa, longitud, tiempo y
// temperatura, casi todas distintas entre sí.
func mixedUnitQuantities(n int) Collection {
	units := []string{"mg", "g", "kg", "cm", "m", "mm", "s", "min", "h", "d", "Cel", "K", "10*3/uL", "%"}
	c := make(Collection, n)
	for i := range c {
		c[i] = mustQuantity(fmt.Sprintf("%d.5 '%s'", i, units[i%len(units)]))
	}
	return c
}

// repeatedQuantities son n cantidades con cinco valores distintos, cada uno
// escrito en g, mg, ug y kg: iguales entre sí en cuatro unidades.
func repeatedQuantities(n int) Collection {
	scales := []struct{ zeros, unit string }{{"", "g"}, {"000", "mg"}, {"000000", "ug"}, {"", "kg"}}
	c := make(Collection, n)
	for i := range c {
		k := i/len(scales)%5 + 1
		s := scales[i%len(scales)]
		text := fmt.Sprintf("%d%s '%s'", k, s.zeros, s.unit)
		if s.unit == "kg" {
			text = fmt.Sprintf("0.00%d 'kg'", k)
		}
		c[i] = mustQuantity(text)
	}
	return c
}

func BenchmarkDistinctSystemQuantities20(b *testing.B) {
	benchmarkDistinct(b, mixedUnitQuantities(20))
}

func BenchmarkDistinctMixedUnitQuantities1K(b *testing.B) {
	benchmarkDistinct(b, mixedUnitQuantities(1000))
}

func BenchmarkDistinctRepeatedQuantitiesInOtherUnits1K(b *testing.B) {
	benchmarkDistinct(b, repeatedQuantities(1000))
}

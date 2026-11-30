package types

import (
	"fmt"
	"testing"
)

// 1,000 Money que difieren en el monto, y 1,000 del mismo monto con ids
// distintos: el Money tiene clave de igualdad por monto y moneda (027).
func moneyCollection(n int, sameAmount bool) Collection {
	items := make(Collection, n)
	for i := range items {
		amount := i
		if sameAmount {
			amount = 30
		}
		items[i] = NewObjectValue([]byte(fmt.Sprintf(`{"id":"m%d","value":%d,"currency":"USD"}`, i, amount)))
	}
	return items
}

func BenchmarkDistinctMoneyDifferent1K(b *testing.B) {
	items := moneyCollection(1_000, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = items.Distinct()
	}
}

func BenchmarkDistinctMoneyEqualAmounts1K(b *testing.B) {
	items := moneyCollection(1_000, true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = items.Distinct()
	}
}

// Costo de distinct() sobre objetos que no son cantidades (recursos e
// Identifier, que tienen un "value" de texto) y sobre cantidades, medido contra
// main (027, ronda 1).
func distinctQuantities(n int) Collection {
	c := make(Collection, n)
	for i := range c {
		c[i] = NewObjectValue([]byte(fmt.Sprintf(`{"value":%d.5,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}`, i)))
	}
	return c
}

func distinctIdentifiers(n int) Collection {
	c := make(Collection, n)
	for i := range c {
		c[i] = NewObjectValue([]byte(fmt.Sprintf(`{"system":"http://example.org/mrn","value":"%d","use":"official"}`, i)))
	}
	return c
}

func distinctPatients(n int) Collection {
	c := make(Collection, n)
	for i := range c {
		c[i] = NewObjectValue([]byte(fmt.Sprintf(`{"resourceType":"Patient","id":"p%d","text":{"status":"generated","div":"<div xmlns=\"http://www.w3.org/1999/xhtml\">Patient %d</div>"},"identifier":[{"system":"http://example.org/mrn","value":"%d"}],"name":[{"family":"Smith","given":["John"]}],"birthDate":"1970-01-01"}`, i, i, i)))
	}
	return c
}

func benchmarkDistinct(b *testing.B, items Collection) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = items.Distinct()
	}
}

func BenchmarkDistinctPatients20(b *testing.B)    { benchmarkDistinct(b, distinctPatients(20)) }
func BenchmarkDistinctPatients1K(b *testing.B)    { benchmarkDistinct(b, distinctPatients(1000)) }
func BenchmarkDistinctIdentifiers1K(b *testing.B) { benchmarkDistinct(b, distinctIdentifiers(1000)) }
func BenchmarkDistinctQuantities20(b *testing.B)  { benchmarkDistinct(b, distinctQuantities(20)) }
func BenchmarkDistinctQuantities1K(b *testing.B)  { benchmarkDistinct(b, distinctQuantities(1000)) }

// benchmarkDistinctPrivate crea los objetos de nuevo en cada vuelta, marcados
// privados como los deja una evaluación: lo que un objeto guarda de sí mismo
// empieza vacío, y crearlos cuesta lo mismo en cualquier versión.
func benchmarkDistinctPrivate(b *testing.B, items Collection) {
	data := make([][]byte, len(items))
	for i, item := range items {
		data[i] = item.(*ObjectValue).data
	}
	fresh := make(Collection, len(items))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for i, d := range data {
			o := NewObjectValue(d)
			o.MarkPrivate()
			fresh[i] = o
		}
		_ = fresh.Distinct()
	}
}

func BenchmarkDistinctPrivatePatients20(b *testing.B) {
	benchmarkDistinctPrivate(b, distinctPatients(20))
}

func BenchmarkDistinctPrivatePatients1K(b *testing.B) {
	benchmarkDistinctPrivate(b, distinctPatients(1000))
}

func BenchmarkDistinctPrivateIdentifiers1K(b *testing.B) {
	benchmarkDistinctPrivate(b, distinctIdentifiers(1000))
}

func BenchmarkDistinctPrivateQuantities1K(b *testing.B) {
	benchmarkDistinctPrivate(b, distinctQuantities(1000))
}

package types

import (
	"testing"

	"github.com/shopspring/decimal"
)

// Plan 042 (T5): el costo de convertir una duración de calendario, para medir
// con benchstat contra main (el mismo archivo corre en los dos árboles: solo usa
// la API que ya existía). El plan pide la rama a no más de 1.5 veces main en
// tiempo y asignaciones, o el exceso justificado.

var (
	benchConvertSink Quantity
	benchBoolSink    bool
)

func benchmarkConvertTo(b *testing.B, q Quantity, unit string) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		benchConvertSink, benchBoolSink = q.ConvertTo(unit)
	}
}

// una unidad más larga a una más corta: multiplicar por un entero
func BenchmarkCalendarConvertLongToShort(b *testing.B) {
	benchmarkConvertTo(b, mustQuantity("1.5 minute"), "second")
}

// de una más corta a una más larga: un cociente, que repite; 2 y no 1, que la
// razón guarda ya escrito (revisión de código 1, hallazgo 6)
func BenchmarkCalendarConvertShortToLong(b *testing.B) {
	benchmarkConvertTo(b, mustQuantity("2 seconds"), "minute")
}

func BenchmarkCalendarConvertYearToMonth(b *testing.B) {
	benchmarkConvertTo(b, mustQuantity("18 months"), "year")
}

func BenchmarkUCUMConvertShortToLong(b *testing.B) {
	benchmarkConvertTo(b, mustQuantity("1 's'"), "min")
}

func BenchmarkCalendarEquivalent(b *testing.B) {
	for _, c := range []struct{ name, left, right string }{
		{"hour-minutes", "1 hour", "60 minutes"},
		{"second-minute", "30 seconds", "1 minute"},
		{"year-days", "1 year", "365 days"},
	} {
		left, right := mustQuantity(c.left), mustQuantity(c.right)
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				benchBoolSink = left.Equivalent(right)
			}
		})
	}
}

func BenchmarkCalendarAdd(b *testing.B) {
	left, right := mustQuantity("1.5 minute"), mustQuantity("1 second")
	b.ReportAllocs()
	for range b.N {
		benchConvertSink, _ = left.Add(right)
	}
}

// tenThousand arma 10,000 duraciones en minutos y en segundos, con decimales.
func tenThousand() []Quantity {
	quantities := make([]Quantity, 10000)
	for i := range quantities {
		unit := "minute"
		if i%2 == 1 {
			unit = "second"
		}
		quantities[i] = NewQuantityFromDecimal(decimal.New(int64(i%97+1), -1), unit)
	}
	return quantities
}

func BenchmarkCalendarSum10000(b *testing.B) {
	quantities := tenThousand()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		benchConvertSink, benchBoolSink = SumQuantities(quantities)
	}
}

// avg() es la suma entre la cuenta
func BenchmarkCalendarAverage10000(b *testing.B) {
	quantities := tenThousand()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		total, _ := SumQuantities(quantities)
		benchConvertSink, _ = total.Divide(decimal.NewFromInt(int64(len(quantities))))
	}
}

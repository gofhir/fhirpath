package types

import (
	"errors"
	"math/big"
	"testing"

	"github.com/shopspring/decimal"
)

// Plan 041 (revisión de código 1, hallazgo 3): el costo de una división
// ordinaria. La referencia es la división de main, DivRound a 16 lugares.
func BenchmarkDecimalDivide(b *testing.B) {
	for _, c := range []struct {
		name string
		a, d Decimal
	}{
		{"1.50 / 2", MustDecimal("1.50"), MustDecimal("2")},
		{"1 / 3", MustDecimal("1"), MustDecimal("3")},
		{"4 / 2", MustDecimal("4"), MustDecimal("2")},
		{"12345.6789 / 0.0025", MustDecimal("12345.6789"), MustDecimal("0.0025")},
		{"exponent gap 1999", NewDecimalFromDecimal(decimal.New(1, 999)), NewDecimalFromDecimal(decimal.New(1, -1000))},
		// revisión de código 2: el divisor 5^1400, dentro del rango, y el rechazo de un
		// coeficiente de 10 millones de bits
		{"1 / 5^1400", MustDecimal("1"), NewDecimalFromDecimal(decimal.NewFromBigInt(new(big.Int).Exp(big.NewInt(5), big.NewInt(1400), nil), 0))},
		{"1 / 2^10000000 (rejected)", MustDecimal("1"), NewDecimalFromDecimal(decimal.NewFromBigInt(new(big.Int).Lsh(big.NewInt(1), 10_000_000), 0))},
		// revisión de código 3 (R5): 10^1999 x 10^-1000 entre 1, sin ceros que contar
		{"10^1999e-1000 / 1", NewDecimalFromDecimal(decimal.NewFromBigInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(1999), nil), -1000)), MustDecimal("1")},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				if _, err := c.a.Divide(c.d); err != nil && !errors.Is(err, ErrDecimalRange) {
					b.Fatal(err)
				}
			}
		})
	}
}

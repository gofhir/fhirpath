// Package decimals writes and scales shopspring decimals without reading the
// library's process-wide settings, which a program embedding the engine may
// change (#237). Both give what the library gives under its defaults.
package decimals

import (
	"math/big"
	"strings"

	"github.com/shopspring/decimal"
)

// Format writes d as String() does under the library's defaults: no
// exponent, and the trailing zeros of the fraction dropped. StringFixed
// writes every digit at the value's own places and reads no setting.
func Format(d decimal.Decimal) string {
	if d.Exponent() >= 0 {
		return d.StringFixed(0)
	}
	text := strings.TrimRight(d.StringFixed(-d.Exponent()), "0")
	return strings.TrimSuffix(text, ".")
}

// Computed is the result of a computation as the engine holds it: at the
// units or finer. A positive exponent there is the computation's, 1e4 for
// NewFromFloat(10000) and 30e1 for 15e1 × 2, not a digit written left of the
// point, which only a value read from text has, 1.5e2 (#246). The value is
// unchanged.
func Computed(d decimal.Decimal) decimal.Decimal {
	if d.Exponent() > 0 {
		return d.Round(0)
	}
	return d
}

// Natural is d at its natural scale, as reading back its String() gives it:
// the trailing zeros of the coefficient dropped, down to the units, and a
// positive exponent written out, 3000 rather than 3E3.
func Natural(d decimal.Decimal) decimal.Decimal {
	if d.Exponent() < 0 {
		d = d.Normalize()
	}
	return Computed(d)
}

const (
	// ExactPlaces es lo más que se escribe exacto en una conversión: la cota del
	// motor, types.DecimalDigits. Un valor que termina más allá no se escribe
	// exacto.
	ExactPlaces = 1000

	// RepeatingPlaces son los lugares con que se escribe un valor que no termina:
	// 34, los que una conversión por UCUM siempre ha guardado.
	RepeatingPlaces = 34
)

// maxDenominatorBits es el largo en bits de 10^ExactPlaces, el mayor divisor que
// tiene, reducido, un valor que termina en ExactPlaces lugares.
var maxDenominatorBits = new(big.Int).Exp(big.NewInt(10), big.NewInt(ExactPlaces), nil).BitLen()

// FromRat escribe un racional exacto como decimal (plan 042).
//
//   - Un valor que termina en a lo más ExactPlaces lugares es exacto, a su escala
//     natural (3.0.0, toQuantity: "There is no expectation to perform rounding on
//     the result of applying the UCUM conversion factor ... Applying rounding too
//     early can result in un-intended inaccuracies");
//   - uno que no termina se escribe a RepeatingPlaces lugares, empates lejos del
//     cero y sin el relleno, para que presente los lugares que lleva.
//
// ok es falso para un valor distinto de cero por debajo del menor decimal que
// guarda el motor, 10^-ExactPlaces: desborda por abajo y no tiene decimal. Uno
// entre esa cota y lo que escriben RepeatingPlaces lugares, que no termina, se
// escribe como cero, como siempre se escribió un valor que se repite.
func FromRat(r *big.Rat) (d decimal.Decimal, ok bool) {
	d = FromRatStep(r)
	return d, d.Sign() != 0 || r.Sign() == 0 || !belowSmallest(r)
}

// FromRatStep es FromRat sin la cota inferior: un valor por debajo de
// 10^-ExactPlaces se escribe como cero, el de una unidad de otra mucho menor,
// que ordena unidades y da la precisión de un valor, y no es el valor de nadie
// (plan 042, revisión de código 1, hallazgo 1).
func FromRatStep(r *big.Rat) decimal.Decimal {
	if r.IsInt() {
		return decimal.NewFromBigInt(r.Num(), 0)
	}
	if places, ends := endsWithin(r.Denom()); ends {
		// El divisor divide a 10^places: el cociente es un entero
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
		scale.Quo(scale, r.Denom())
		return decimal.NewFromBigInt(scale.Mul(scale, r.Num()), -int32(places)) //nolint:gosec // places is at most ExactPlaces
	}
	return Natural(decimal.NewFromBigRat(r, RepeatingPlaces))
}

// endsWithin da los lugares de una fracción con este divisor, reducida, cuando
// termina en ExactPlaces: si el divisor es 2^x·5^y, en max(x, y) lugares. La
// prueba está acotada, como la del índice de igualdad: un divisor más largo que
// 10^ExactPlaces no divide a ninguna potencia de diez dentro de la cota.
func endsWithin(denominator *big.Int) (places int, ok bool) {
	if denominator.BitLen() > maxDenominatorBits {
		return 0, false
	}
	twos := int(denominator.TrailingZeroBits())
	rest := new(big.Int).Rsh(denominator, uint(twos))
	fives := 0
	if rest.IsUint64() {
		n := rest.Uint64()
		for n%5 == 0 {
			n /= 5
			fives++
		}
		if n != 1 {
			return 0, false
		}
	} else {
		five, remainder := big.NewInt(5), new(big.Int)
		for {
			quotient, r := new(big.Int).QuoRem(rest, five, remainder)
			if r.Sign() != 0 {
				break
			}
			rest = quotient
			fives++
		}
		if rest.Cmp(big.NewInt(1)) != 0 {
			return 0, false
		}
	}
	places = max(twos, fives)
	return places, places <= ExactPlaces
}

// belowSmallest dice si un racional no es cero y es menor en magnitud que
// 10^-ExactPlaces.
func belowSmallest(r *big.Rat) bool {
	if r.Sign() == 0 {
		return false
	}
	scaled := new(big.Int).Exp(big.NewInt(10), big.NewInt(ExactPlaces), nil)
	scaled.Mul(scaled, new(big.Int).Abs(r.Num()))
	return scaled.Cmp(r.Denom()) < 0
}

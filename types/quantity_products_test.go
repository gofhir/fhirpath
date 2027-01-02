package types

import (
	"errors"
	"math/big"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"

	"github.com/shopspring/decimal"
)

// productPair es un par de unidades con lo que debe dar, escrito a mano: la
// unidad del resultado y el factor entre los valores y ella.
type productPair struct {
	left, right string
	divide      bool
	unit        string
	num, den    int64
}

// productPairs: the factors come from UCUM's definitions (prefixes, 1 h =
// 3600 s), never from the code under test.
var productPairs = []productPair{
	{"cm", "m", false, "cm2", 100, 1},
	{"g", "mg", false, "mg2", 1000, 1},
	{"mg", "g", false, "mg2", 1000, 1},
	{"kg", "g", false, "g2", 1000, 1},
	{"L", "mL", false, "mL2", 1000, 1},
	{"mg", "h", false, "mg.h", 1, 1},
	{"h", "/d", false, "h/d", 1, 1},
	{"/min", "s", false, "s/min", 1, 1},
	{"g", "mg", true, "1", 1000, 1},
	{"mg", "g", true, "1", 1, 1000},
	{"m", "cm", true, "1", 100, 1},
	// Commensurable: converted to the finer, min and h
	{"h", "min", true, "1", 60, 1},
	{"h", "d", true, "1", 1, 24},
	{"km", "h", true, "km/h", 1, 1},
	{"mg", "mL", true, "mg/mL", 1, 1},
	// A tie keeps the left unit
	{"L", "dm3", false, "L2", 1, 1},
	{"dm3", "L", false, "dm6", 1, 1},
	// Arbitrary units are not commensurable (UCUM §24)
	{"[IU]", "[iU]", true, "[IU]/[iU]", 1, 1},
	// Una anotación no cambia el valor
	{"mg{a}", "g{b}", false, "mg2", 1000, 1},
	{"g{a}", "mg", true, "1", 1000, 1},
}

func (p productPair) apply(a, b Quantity) (Quantity, error) {
	if p.divide {
		return a.DivideQuantity(b)
	}
	return a.MultiplyQuantity(b)
}

// randomDecimal da un decimal distinto de cero, de hasta 25 dígitos y 8 lugares.
func randomDecimal(r *rand.Rand) decimal.Decimal {
	var digits strings.Builder
	if r.IntN(2) == 0 {
		digits.WriteByte('-')
	}
	digits.WriteByte(byte('1' + r.IntN(9)))
	for range r.IntN(25) {
		digits.WriteByte(byte('0' + r.IntN(10)))
	}
	return decimal.RequireFromString(digits.String()).Shift(-int32(r.IntN(9)))
}

// writtenByHand es como la prueba escribe un racional: exacto si termina, y si
// no a places lugares, empates lejos del cero (big.Rat.FloatString).
func writtenByHand(v *big.Rat, places int) decimal.Decimal {
	if exact, ok := v.FloatPrec(); ok {
		places = exact
	} else {
		for limit := big.NewRat(1, 10); new(big.Rat).Abs(v).Cmp(limit) < 0; limit.Quo(limit, big.NewRat(10, 1)) {
			places = max(places, len(limit.Denom().String())-1+16)
		}
	}
	return decimal.RequireFromString(v.FloatString(places))
}

func TestQuantityProductsAgainstRationals(t *testing.T) {
	r := rand.New(rand.NewPCG(48, 314))
	for _, p := range productPairs {
		places := 34
		if p.divide {
			places = 16
		}
		for range 300 {
			a, b := randomDecimal(r), randomDecimal(r)
			want := new(big.Rat)
			if p.divide {
				want.Quo(a.Rat(), b.Rat())
			} else {
				want.Mul(a.Rat(), b.Rat())
			}
			want.Mul(want, big.NewRat(p.num, p.den))
			got, err := p.apply(NewQuantityFromDecimal(a, p.left), NewQuantityFromDecimal(b, p.right))
			if err != nil {
				t.Fatalf("%s %s, %s %s: %v", a, p.left, b, p.right, err)
			}
			if expected := writtenByHand(want, places); !got.Value().Equal(expected) || got.Unit() != p.unit {
				t.Fatalf("%s '%s' (divide %v) %s '%s' = %s '%s', want %s '%s'",
					a, p.left, p.divide, b, p.right, got.Value(), got.Unit(), expected, p.unit)
			}
		}
	}
}

func TestQuantityProductsCommuteAndInvert(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, units := range [][2]string{{"cm", "m"}, {"g", "mg"}, {"mg", "h"}, {"L", "mL"}, {"km", "s"}} {
		for range 200 {
			a := NewQuantityFromDecimal(randomDecimal(r), units[0])
			b := NewQuantityFromDecimal(randomDecimal(r), units[1])
			ab, err := a.MultiplyQuantity(b)
			if err != nil {
				t.Fatal(err)
			}
			ba, err := b.MultiplyQuantity(a)
			if err != nil {
				t.Fatal(err)
			}
			if !ab.Equal(ba) {
				t.Fatalf("%s * %s = %s, reversed %s", a, b, ab, ba)
			}
			back, err := ab.DivideQuantity(b)
			if err != nil {
				t.Fatal(err)
			}
			if !back.Equal(a) {
				t.Fatalf("(%s * %s) / %s = %s, want %s", a, b, b, back, a)
			}
		}
	}
}

func TestQuantityProductsAtTheBounds(t *testing.T) {
	quantity := func(value, unit string) Quantity {
		return NewQuantityFromDecimal(decimal.RequireFromString(value), unit)
	}
	// Fuera de lo que lee un texto
	huge, tiny := decimal.New(1, 8227822), decimal.New(1, -8227822)
	cases := []struct {
		a, b   Quantity
		divide bool
		want   string // "" es desborde
	}{
		{quantity("1e999", "m"), quantity("1e999", "m"), false, ""},
		{quantity("-1e999", "m"), quantity("1e999", "m"), false, ""},
		{quantity("1e999", "m"), quantity("1e-999", "s"), true, ""},
		{quantity("-1e999", "m"), quantity("1e-999", "s"), true, ""},
		{quantity("1e-999", "m"), quantity("1e-999", "m"), false, ""},
		{quantity("-1e-999", "m"), quantity("1e-999", "m"), false, ""},
		// Un operando fuera de lo que el motor guarda no se calcula
		{NewQuantityFromDecimal(huge, "m"), quantity("2", "s"), false, ""},
		{quantity("2", "m"), NewQuantityFromDecimal(tiny, "s"), true, ""},
		// Lo que float64 no guardaba y un decimal sí
		{quantity("1e200", "m"), quantity("1e200", "m"), false, "1e400"},
		{quantity("-1e200", "m"), quantity("1e200", "m"), false, "-1e400"},
		{quantity("1e-200", "m"), quantity("1e-200", "m"), false, "1e-400"},
		{quantity("1", "m"), quantity("1e-400", "s"), true, "1e400"},
		{quantity("-1e-400", "m"), quantity("1", "s"), true, "-1e-400"},
		// Uno que no termina llega al último lugar, 1000, y por debajo desborda
		{quantity("1e-999", "m"), quantity("3", "s"), true, "3e-1000"},
		{quantity("1e-999", "m"), quantity("30", "s"), true, ""},
		// Los empates van lejos del cero
		{quantity("3e-999", "m"), quantity("20", "s"), true, "2e-1000"},
		{quantity("5e-999", "m"), quantity("20", "s"), true, "3e-1000"},
		{quantity("-5e-999", "m"), quantity("20", "s"), true, "-3e-1000"},
	}
	for _, tc := range cases {
		operation := tc.a.MultiplyQuantity
		if tc.divide {
			operation = tc.a.DivideQuantity
		}
		got, err := operation(tc.b)
		if tc.want == "" {
			if !errors.Is(err, ErrDecimalRange) {
				t.Errorf("%s, %s (divide %v): %s, %v, want ErrDecimalRange", tc.a.Unit(), tc.b.Unit(), tc.divide, got.Unit(), err)
			}
			continue
		}
		if err != nil || !got.Value().Equal(decimal.RequireFromString(tc.want)) {
			t.Errorf("%s %s, %s (divide %v): %v, want %s", tc.a.Unit(), tc.b.Unit(), tc.want, tc.divide, err, tc.want)
		}
	}
}

// Las mismas unidades en los dos órdenes y las dos operaciones, a la vez
func TestQuantityProductsConcurrently(t *testing.T) {
	var wait sync.WaitGroup
	for i := range 16 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for _, p := range productPairs {
				a := NewQuantityFromDecimal(decimal.NewFromInt(int64(i+1)*24000), p.left)
				b := NewQuantityFromDecimal(decimal.NewFromInt(1), p.right)
				got, err := p.apply(a, b)
				places := 34
				if p.divide {
					places = 16
				}
				want := writtenByHand(big.NewRat(int64(i+1)*24000*p.num, p.den), places)
				if err != nil || !got.Value().Equal(want) {
					t.Errorf("%s %s: %s, %v, want %s", a, b, got, err, want)
				}
			}
		}()
	}
	wait.Wait()
}

func BenchmarkQuantityProducts(b *testing.B) {
	for _, bc := range []struct {
		name        string
		left, right Quantity
		divide      bool
	}{
		{"mg*h", NewQuantityFromDecimal(decimal.NewFromInt(2), "mg"), NewQuantityFromDecimal(decimal.NewFromInt(3), "h"), false},
		{"mg/(mg/mL)", NewQuantityFromDecimal(decimal.NewFromInt(10), "mg"), NewQuantityFromDecimal(decimal.NewFromInt(2), "mg/mL"), true},
	} {
		b.Run(bc.name, func(b *testing.B) {
			operation := bc.left.MultiplyQuantity
			if bc.divide {
				operation = bc.left.DivideQuantity
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := operation(bc.right); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Un valor pequeño que no termina conserva sus cifras: entre unidades de tamaños
// muy distintos, 16 lugares lo dejaban en cero. 1 mol son 6.02214076E23 (UCUM).
func TestSmallQuantityProductsKeepTheirDigits(t *testing.T) {
	avogadro := new(big.Rat).SetInt(new(big.Int).Mul(big.NewInt(602214076), new(big.Int).Exp(big.NewInt(10), big.NewInt(15), nil)))
	cases := []struct {
		a, left, b, right string
		divide            bool
		factor            *big.Rat
	}{
		// mol is 6.02214076E23 in UCUM, and % a hundredth: 1 mol is 6.02214076E25 %
		{"2", "%", "1", "mol", true, new(big.Rat).Inv(new(big.Rat).Mul(avogadro, big.NewRat(100, 1)))},
		{"-2", "%", "1", "mol", true, new(big.Rat).Inv(new(big.Rat).Mul(avogadro, big.NewRat(100, 1)))},
		{"1", "mg", "3", "kg", true, big.NewRat(1, 1000000)},
		{"1e-300", "mg", "3", "mL", true, big.NewRat(1, 1)},
	}
	for _, tc := range cases {
		a, b := decimal.RequireFromString(tc.a), decimal.RequireFromString(tc.b)
		want := new(big.Rat).Mul(a.Rat(), tc.factor)
		operation := NewQuantityFromDecimal(a, tc.left).MultiplyQuantity
		if tc.divide {
			operation = NewQuantityFromDecimal(a, tc.left).DivideQuantity
			want.Quo(want, b.Rat())
		} else {
			want.Mul(want, b.Rat())
		}
		got, err := operation(NewQuantityFromDecimal(b, tc.right))
		if err != nil {
			t.Fatal(err)
		}
		// El error relativo es menor que 10^-15
		off := new(big.Rat).Sub(got.Value().Rat(), want)
		off.Quo(off.Abs(off), new(big.Rat).Abs(want))
		if off.Cmp(big.NewRat(1, 1000000000000000)) >= 0 {
			t.Errorf("%s '%s', %s '%s' (divide %v) = %s '%s', want about %s",
				tc.a, tc.left, tc.b, tc.right, tc.divide, got.Value(), got.Unit(), want.FloatString(40))
		}
	}
}

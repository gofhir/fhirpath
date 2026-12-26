package decimals

import (
	"math/big"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

// Plan 042 (D1, D2, A3): FromRat da el decimal de un racional exacto.
//   - D1: si termina en a lo más 1000 lugares, es exacto, a su escala natural;
//   - D2: si no, 34 lugares, empates lejos del cero;
//   - A3: un valor distinto de cero por debajo de 10^-1000 no tiene decimal.
//
// Los esperados salen del texto de cada caso (la expansión escrita a mano o
// construida con big.Int, nunca de FromRat ni de la biblioteca de decimales).

func rat(t *testing.T, text string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("bad rational %q", text)
	}
	return r
}

func same(a, b decimal.Decimal) bool {
	return a.Coefficient().Cmp(b.Coefficient()) == 0 && a.Exponent() == b.Exponent()
}

func TestFromRatWritesWhatTerminatesExactly(t *testing.T) {
	for _, c := range []struct {
		rational string
		want     decimal.Decimal
		rule     string
	}{
		{"0", decimal.New(0, 0), "zero"},
		{"1", decimal.New(1, 0), "an integer"},
		{"-1", decimal.New(-1, 0), "a negative integer"},
		{"1000", decimal.New(1000, 0), "an integer keeps its zeros as an integer"},
		{"1/2", decimal.New(5, -1), "0.5"},
		{"-1/8", decimal.New(-125, -3), "-0.125"},
		{"127/50", decimal.New(254, -2), "2.54"},
		{"1/1000000", decimal.New(1, -6), "1e-6"},
		{"5/100000000000000000000000000000000000", decimal.New(5, -35), "D1: 5e-35 is exact, 35 places"},
		{"-5/100000000000000000000000000000000000", decimal.New(-5, -35), "D1: -5e-35"},
		{"1/2000000000000000000000000000000000000", decimal.New(5, -37), "D1: 5e-37, 37 places (old: 0)"},
		{"1/1000000000000000000000000000000000000", decimal.New(1, -36), "D1: 1e-36 (old: 0)"},
		{"3/50000000000000000000000000000000000000", decimal.New(6, -38), "D1: 6e-38"},
		{"1/1099511627776", decimal.RequireFromString("0." + strings.Repeat("0", 12) + "9094947017729282379150390625"), "2^-40 = 9.094947017729282379150390625e-13, 40 places"},
		{"123456789012345678901234567890/1", decimal.RequireFromString("123456789012345678901234567890"), "a large integer"},
	} {
		got, ok := FromRat(rat(t, c.rational))
		if !ok || !same(got, c.want) {
			t.Errorf("FromRat(%s) [%s] = %se%d (%v), want %se%d", c.rational, c.rule, got.Coefficient(), got.Exponent(), ok, c.want.Coefficient(), c.want.Exponent())
		}
	}
}

func TestFromRatRoundsARepeatingValueAt34PlacesAwayFromZero(t *testing.T) {
	for _, c := range []struct{ rational, want, rule string }{
		{"1/3", "0.3333333333333333333333333333333333", "1/3: the 35th digit is 3, down"},
		{"-1/3", "-0.3333333333333333333333333333333333", "negative, down"},
		{"2/3", "0.6666666666666666666666666666666667", "2/3: the 35th digit is 6, up"},
		{"-2/3", "-0.6666666666666666666666666666666667", "negative, up: away from zero"},
		{"1/60", "0.0166666666666666666666666666666667", "1/60 (a second in minutes)"},
		{"-1/60", "-0.0166666666666666666666666666666667", "negative 1/60"},
		{"5/6", "0.8333333333333333333333333333333333", "5/6"},
		{"1/6", "0.1666666666666666666666666666666667", "1/6"},
		{"22/7", "3.1428571428571428571428571428571429", "22/7 = 3.142857142857142857142857142857142857…"},
		{"365/7", "52.1428571428571428571428571428571429", "365/7, a year in weeks"},
		{"-821/7", "-117.2857142857142857142857142857142857", "-821/7 = -117.285714285714285714285714285714285714…, the 35th digit is 7: up"},
		{"1/3000000000000000000000000000000000000", "0", "a repeating value that 34 places write as zero (D2)"},
	} {
		got, ok := FromRat(rat(t, c.rational))
		want := decimal.RequireFromString(c.want)
		if !ok || !same(got, want) {
			t.Errorf("FromRat(%s) [%s] = %se%d (%v), want %s", c.rational, c.rule, got.Coefficient(), got.Exponent(), ok, c.want)
		}
	}
}

// Un valor que termina pero pide más de 1000 lugares no es exacto: 34 lugares.
func TestFromRatBoundsTheExactExpansionAt1000Places(t *testing.T) {
	// 2^-1000 tiene 1000 lugares: 5^1000 por 10^-1000
	denominator := new(big.Int).Lsh(big.NewInt(1), 1000)
	got, ok := FromRat(new(big.Rat).SetFrac(big.NewInt(1), denominator))
	wantCoefficient := new(big.Int).Exp(big.NewInt(5), big.NewInt(1000), nil)
	if !ok || got.Exponent() != -1000 || got.Coefficient().Cmp(wantCoefficient) != 0 {
		t.Errorf("FromRat(2^-1000) = %se%d (%v), want 5^1000e-1000", got.Coefficient(), got.Exponent(), ok)
	}

	// 2^-1001 tiene 1001: se redondea a 34 lugares, que lo escriben como cero
	beyond, ok := FromRat(new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Lsh(big.NewInt(1), 1001)))
	if !ok || !beyond.IsZero() {
		t.Errorf("FromRat(2^-1001) = %se%d (%v), want 0 at 34 places", beyond.Coefficient(), beyond.Exponent(), ok)
	}

	// y uno corto, 3/2^8, termina con 8 lugares
	small, ok := FromRat(rat(t, "3/256"))
	if !ok || !same(small, decimal.New(1171875, -8)) {
		t.Errorf("FromRat(3/256) = %se%d (%v), want 0.01171875", small.Coefficient(), small.Exponent(), ok)
	}
}

// A3: el menor decimal positivo es 10^-1000.
func TestFromRatHasNoDecimalBelowTheSmallest(t *testing.T) {
	zeros := func(n int) string { return strings.Repeat("0", n) }
	for _, c := range []struct {
		rational string
		want     decimal.Decimal
		ok       bool
		rule     string
	}{
		{"1/1" + zeros(1000), decimal.New(1, -1000), true, "10^-1000, the smallest"},
		{"-1/1" + zeros(1000), decimal.New(-1, -1000), true, "-10^-1000"},
		{"1/1" + zeros(1001), decimal.Decimal{}, false, "10^-1001 is below it"},
		{"-1/1" + zeros(1001), decimal.Decimal{}, false, "-10^-1001 is below it"},
		{"6/1" + zeros(1003), decimal.Decimal{}, false, "6e-1003"},
		{"1/3" + zeros(1001), decimal.Decimal{}, false, "a repeating value below it"},
	} {
		got, ok := FromRat(rat(t, c.rational))
		if ok != c.ok || (ok && !same(got, c.want)) {
			t.Errorf("FromRat(%.20s…) [%s] = %se%d (%v), want %se%d (%v)", c.rational, c.rule, got.Coefficient(), got.Exponent(), ok, c.want.Coefficient(), c.want.Exponent(), c.ok)
		}
	}
}

// expand es la expansión decimal de num/den (den > 0, num >= 0) por división
// larga, sin big.Rat ni la biblioteca de decimales: la parte entera y los
// dígitos del resto hasta que termina o llega a limit.
func expand(num, den int64, limit int) (whole string, fraction []byte, terminates bool) {
	d := big.NewInt(den)
	quotient, remainder := new(big.Int).QuoRem(big.NewInt(num), d, new(big.Int))
	whole = quotient.String()
	ten := big.NewInt(10)
	for len(fraction) < limit && remainder.Sign() != 0 {
		remainder.Mul(remainder, ten)
		digit := new(big.Int)
		remainder.QuoRem(remainder, d, digit)
		fraction = append(fraction, byte('0'+remainder.Int64()))
		remainder = digit
	}
	return whole, fraction, remainder.Sign() == 0
}

// oracle escribe num/denom como lo manda el plan: exacto si termina en a lo más
// 1000 lugares, 34 lugares con empates lejos del cero si no. Cero es "0".
func oracle(num, denom int64) string {
	sign := ""
	if (num < 0) != (denom < 0) {
		sign = "-"
	}
	if num < 0 {
		num = -num
	}
	if denom < 0 {
		denom = -denom
	}
	whole, fraction, terminates := expand(num, denom, 1001)
	if terminates && len(fraction) <= 1000 {
		text := strings.TrimRight(string(fraction), "0")
		if text != "" {
			text = "." + text
		}
		if whole == "0" && text == "" {
			return "0"
		}
		return sign + whole + text
	}
	// 34 lugares y el redondeo que dice el 35.º dígito
	digits := whole + string(fraction[:34])
	rounded := new(big.Int)
	rounded.SetString(digits, 10)
	if fraction[34] >= '5' {
		rounded.Add(rounded, big.NewInt(1))
	}
	text := rounded.String()
	for len(text) < 35 {
		text = "0" + text
	}
	point := len(text) - 34
	frac := strings.TrimRight(text[point:], "0")
	if frac != "" {
		frac = "." + frac
	}
	if text[:point] == "0" && frac == "" {
		return "0"
	}
	return sign + text[:point] + frac
}

func FuzzFromRat(f *testing.F) {
	for _, seed := range [][2]int64{{1, 3}, {-5, 100}, {254, 100}, {1, 1 << 40}, {2, 3}, {-22, 7}, {1, 60}, {365, 7}, {5, 1}, {0, 9}, {1, 1 << 62}} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, num, denom int64) {
		// el valor absoluto de math.MinInt64 no cabe en un int64
		if denom == 0 || num == -1<<63 || denom == -1<<63 {
			return
		}
		got, ok := FromRat(big.NewRat(num, denom))
		want := oracle(num, denom)
		if !ok {
			t.Fatalf("FromRat(%d/%d) has no decimal, want %s", num, denom, want)
		}
		wantDecimal := decimal.RequireFromString(want)
		if !same(got, wantDecimal) {
			t.Fatalf("FromRat(%d/%d) = %se%d, want %s", num, denom, got.Coefficient(), got.Exponent(), want)
		}
	})
}

// El oráculo contra sus propias semillas, para que una corrida sin fuzz lo ejerza.
func TestFromRatAgainstTheIndependentExpansion(t *testing.T) {
	for num := int64(-40); num <= 40; num++ {
		for denom := int64(1); denom <= 130; denom++ {
			got, ok := FromRat(big.NewRat(num, denom))
			want := decimal.RequireFromString(oracle(num, denom))
			if !ok || !same(got, want) {
				t.Fatalf("FromRat(%d/%d) = %se%d (%v), want %s", num, denom, got.Coefficient(), got.Exponent(), ok, oracle(num, denom))
			}
		}
	}
	for _, c := range [][2]int64{{1, 1 << 40}, {3, 1 << 45}, {7, 1 << 62}, {1, 5000000000000}, {123456789, 1 << 33}, {-1, 1 << 50}} {
		got, ok := FromRat(big.NewRat(c[0], c[1]))
		want := decimal.RequireFromString(oracle(c[0], c[1]))
		if !ok || !same(got, want) {
			t.Fatalf("FromRat(%d/%d) = %se%d (%v), want %s", c[0], c[1], got.Coefficient(), got.Exponent(), ok, oracle(c[0], c[1]))
		}
	}
}

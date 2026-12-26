package ucum

import (
	"math/big"
	"testing"

	"github.com/shopspring/decimal"
)

func sameDecimal(a, b decimal.Decimal) bool {
	return a.Coefficient().Cmp(b.Coefficient()) == 0 && a.Exponent() == b.Exponent()
}

func rational(t *testing.T, text string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("bad rational %s", text)
	}
	return r
}

// Plan 042 (D1, D2, A4): Scale y Unscale dan el valor exacto cuando termina en
// a lo más 1000 lugares, a su escala natural, y 34 lugares con empates lejos del
// cero cuando no. Los esperados se escriben a mano de la aritmética: antes de
// 042 un valor que terminaba se escribía también a 34 lugares (1e-36 daba 0,
// 5e-35 daba 1e-34).
func TestScaleAndUnscaleAreExactWhereTheValueEnds(t *testing.T) {
	one := decimal.NewFromInt(1)
	for _, c := range []struct {
		value   decimal.Decimal
		factor  string
		unscale bool
		want    decimal.Decimal
		rule    string
	}{
		{one, "1/2000000000000000000000000000000000000", false, decimal.New(5, -37), "D1: 1 * 5e-37 (was 0)"},
		{one, "5/100000000000000000000000000000000000", false, decimal.New(5, -35), "D1: 5e-35 (was 1e-34)"},
		{decimal.NewFromInt(-1), "5/100000000000000000000000000000000000", false, decimal.New(-5, -35), "D1: -5e-35 (was -1e-34)"},
		{one, "1/1000000000000000000000000000000000000", false, decimal.New(1, -36), "D1: 1e-36 (was 0)"},
		{decimal.NewFromInt(127), "1/50", false, decimal.New(254, -2), "127/50"},
		{one, "1/2000000000000000000000000000000000000", true, decimal.RequireFromString("2000000000000000000000000000000000000"), "an integer past 34 digits"},
		{decimal.NewFromInt(3), "3/1000", true, decimal.NewFromInt(1000), "3 / 0.003"},
	} {
		var got decimal.Decimal
		var err error
		if c.unscale {
			got, _, err = Unscale(c.value, rational(t, c.factor))
		} else {
			got, _, err = Scale(c.value, rational(t, c.factor))
		}
		if err != nil || !sameDecimal(got, c.want) {
			t.Errorf("%s: got %se%d (%v), want %se%d", c.rule, got.Coefficient(), got.Exponent(), err, c.want.Coefficient(), c.want.Exponent())
		}
	}
}

func TestScaleAndUnscaleRoundARepeatingValueAt34PlacesAwayFromZero(t *testing.T) {
	for _, c := range []struct {
		value   int64
		factor  string
		unscale bool
		want    string
		rule    string
	}{
		{1, "1/3", false, "0.3333333333333333333333333333333333", "1/3, the 35th digit is 3"},
		{-1, "1/3", false, "-0.3333333333333333333333333333333333", "-1/3"},
		{2, "1/3", false, "0.6666666666666666666666666666666667", "2/3, up"},
		{-2, "1/3", false, "-0.6666666666666666666666666666666667", "-2/3, away from zero"},
		{1, "60", true, "0.0166666666666666666666666666666667", "1 / 60"},
		{22, "1/7", false, "3.1428571428571428571428571428571429", "22/7"},
	} {
		var got decimal.Decimal
		var err error
		if c.unscale {
			got, _, err = Unscale(decimal.NewFromInt(c.value), rational(t, c.factor))
		} else {
			got, _, err = Scale(decimal.NewFromInt(c.value), rational(t, c.factor))
		}
		if err != nil || !sameDecimal(got, decimal.RequireFromString(c.want)) {
			t.Errorf("%s: got %se%d (%v), want %s", c.rule, got.Coefficient(), got.Exponent(), err, c.want)
		}
	}
}

// A3: por debajo de 10^-1000 no hay decimal.
func TestScaleHasNoDecimalBelowTheSmallest(t *testing.T) {
	zeros := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = '0'
		}
		return string(b)
	}
	one := decimal.NewFromInt(1)
	if got, _, err := Scale(one, rational(t, "1/1"+zeros(1000))); err != nil || !sameDecimal(got, decimal.New(1, -1000)) {
		t.Errorf("1e-1000 = %se%d (%v), want it kept", got.Coefficient(), got.Exponent(), err)
	}
	if got, _, err := Scale(one, rational(t, "1/1"+zeros(1001))); err == nil {
		t.Errorf("1e-1001 = %se%d, want an error", got.Coefficient(), got.Exponent())
	}
	if got, _, err := Unscale(one, rational(t, "1"+zeros(1001))); err == nil {
		t.Errorf("1 / 1e1001 = %se%d, want an error", got.Coefficient(), got.Exponent())
	}
}

// A4: 180 'deg' en 'rad' lleva el factor completo de la biblioteca, 64 lugares
// (la esencia de UCUM 4.3.0), y 1e-36 'min' en 's' es 6e-35.
func TestConvertIsExactWhereTheValueEnds(t *testing.T) {
	for _, c := range []struct {
		value    string
		from, to string
		want     string
		rule     string
	}{
		{"180", "deg", "rad", "3.1415926535897932384626433832795028841971693993751058209749445923", "A4: the library's pi, 64 places"},
		{"0.000000000000000000000000000000000001", "min", "s", "0.00000000000000000000000000000000006", "D1: 1e-36 min is 6e-35 s (was 1e-34)"},
		{"0.000000000000000001", "min", "s", "0.00000000000000006", "1e-18 min is 6e-17 s"},
		{"1", "s", "min", "0.0166666666666666666666666666666667", "D2: 1/60"},
		{"-1", "s", "min", "-0.0166666666666666666666666666666667", "D2: -1/60"},
		{"1.5", "mo", "d", "45.65625", "1.5 * 30.4375 days"},
	} {
		got, err := Convert(decimal.RequireFromString(c.value), c.from, c.to)
		if err != nil || !sameDecimal(got, decimal.RequireFromString(c.want)) {
			t.Errorf("%s: %s %s in %s = %se%d (%v), want %s", c.rule, c.value, c.from, c.to, got.Coefficient(), got.Exponent(), err, c.want)
		}
	}
}

// toRat reads a decimal as it read its String() before #237, under the
// library's defaults.
func TestToRatReadsAsBefore(t *testing.T) {
	for _, d := range []decimal.Decimal{decimal.New(254, -2), decimal.New(-1, -30), decimal.New(15, 3), decimal.New(-7, 40), {}} {
		want, ok := new(big.Rat).SetString(d.String())
		if !ok {
			t.Fatalf("big.Rat refuses %s", d)
		}
		if got := toRat(d); got.Cmp(want) != 0 {
			t.Errorf("toRat(%s) = %s, want %s", d, got, want)
		}
	}
}

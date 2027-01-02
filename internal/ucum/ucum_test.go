package ucum

import (
	"errors"
	"math/big"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

	ucumlib "github.com/gofhir/ucum/v4"
)

// forgetFactors empties what Factor and Step remember, so that a test sees
// neither what another found nor the bound it filled.
func forgetFactors(t *testing.T) {
	t.Helper()
	forget := func() {
		factors.Range(func(key, _ any) bool {
			factors.Delete(key)
			return true
		})
		factorCount.Store(0)
	}
	forget()
	t.Cleanup(forget)
}

func TestFactor(t *testing.T) {
	forgetFactors(t)
	factor, err := Factor("L", "mL")
	if err != nil || factor.Cmp(big.NewRat(1000, 1)) != 0 {
		t.Fatalf("Factor(L, mL) = %v, %v; want 1000", factor, err)
	}
	// Found once: the same factor comes back
	again, err := Factor("L", "mL")
	if err != nil || again != factor {
		t.Errorf("Factor(L, mL) again = %p, %v; want the factor found before, %p", again, err, factor)
	}
	// The pair is ordered
	if inverse, err := Factor("mL", "L"); err != nil || inverse.Cmp(big.NewRat(1, 1000)) != 0 {
		t.Errorf("Factor(mL, L) = %v, %v; want 1/1000", inverse, err)
	}
}

func TestFactorOfScalesWithoutOne(t *testing.T) {
	// An offset, prefixed or not, and a logarithm have no factor; NotLinear
	// says so, every time
	for _, pair := range [][2]string{{"Cel", "K"}, {"mCel", "K"}, {"[degF]", "Cel"}, {"[pH]", "mol/L"}} {
		for range 2 {
			if _, err := Factor(pair[0], pair[1]); !NotLinear(err) {
				t.Errorf("Factor(%s, %s) error = %v, want one NotLinear reports", pair[0], pair[1], err)
			}
		}
	}
	// Units that do not convert are another error
	if _, err := Factor("m", "s"); err == nil || NotLinear(err) {
		t.Errorf("Factor(m, s) error = %v, want one NotLinear does not report", err)
	}
}

func TestFactorKeepsPairsApart(t *testing.T) {
	// "a" with "b0" and "a0" with "b" would share a key without a separator
	if _, err := Factor("m", "km"); err != nil {
		t.Fatal(err)
	}
	if factor, err := Factor("mk", "m"); err == nil {
		t.Errorf("Factor(mk, m) = %v, want an error for an unknown unit", factor)
	}
}

func TestFactorBound(t *testing.T) {
	forgetFactors(t)
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 100 {
				// Only the count of pairs kept matters here
				_, _ = Factor("m", decimal.NewFromInt(int64(i*100+j)).String()+".m")
			}
		}()
	}
	wg.Wait()
	if n := factorCount.Load(); n > maxFactors {
		t.Errorf("%d pairs kept, more than %d", n, maxFactors)
	}
}

func TestScaleAndUnscale(t *testing.T) {
	third := big.NewRat(1, 3)
	if got, _, err := Scale(decimal.NewFromInt(3), third); err != nil || !got.Equal(decimal.NewFromInt(1)) {
		t.Errorf("Scale(3, 1/3) = %v, %v; want 1", got, err)
	}
	if got, _, err := Unscale(decimal.NewFromInt(1), third); err != nil || !got.Equal(decimal.NewFromInt(3)) {
		t.Errorf("Unscale(1, 1/3) = %v, %v; want 3", got, err)
	}
	if _, _, err := Unscale(decimal.NewFromInt(1), new(big.Rat)); err == nil {
		t.Error("Unscale by zero: want an error")
	}
	// The factor given is not changed
	if third.Cmp(big.NewRat(1, 3)) != 0 {
		t.Errorf("factor changed to %v", third)
	}
}

func TestConvertWithoutFiniteValue(t *testing.T) {
	// Zero on a logarithmic scale is minus infinity
	if got, err := Convert(decimal.Zero, "1", "B"); err == nil {
		t.Errorf("Convert(0, 1, B) = %v, want an error", got)
	}
}

func TestStep(t *testing.T) {
	forgetFactors(t)
	// A degree Celsius is a kelvin; a degree Fahrenheit 5/9 of one
	if step, err := Step("Cel", "K"); err != nil || step.Cmp(big.NewRat(1, 1)) != 0 {
		t.Errorf("Step(Cel, K) = %v, %v; want 1", step, err)
	}
	if step, err := Step("[degF]", "K"); err != nil || step.Cmp(big.NewRat(5, 9)) != 0 {
		t.Errorf("Step([degF], K) = %v, %v; want 5/9", step, err)
	}
	// Found once
	before := factorCount.Load()
	if _, err := Step("Cel", "K"); err != nil || factorCount.Load() != before {
		t.Errorf("Step(Cel, K) again: %v, %d pairs kept, want %d", err, factorCount.Load(), before)
	}
	// A logarithm has no step, either way round
	for _, pair := range [][2]string{{"B", "1"}, {"1", "B"}, {"[pH]", "mol/L"}} {
		if step, err := Step(pair[0], pair[1]); err == nil {
			t.Errorf("Step(%s, %s) = %v, want an error", pair[0], pair[1], step)
		}
	}
}

// Revisión de código 2, hallazgo 1: una escala logarítmica da el cero de float64
// donde el valor se pierde por abajo, y el cero de verdad en su punto de
// referencia. 10^-1000 es el menor decimal que el motor guarda; 10^-1001, no.
func TestALogarithmicConversionPastTheSmallestDecimalUnderflows(t *testing.T) {
	got, err := Convert(decimal.NewFromInt(-1000), "B", "1")
	if err != nil || !got.Equal(decimal.New(1, -1000)) {
		t.Errorf("-1000 B in 1 = %v, %v, want 1e-1000", got, err)
	}
	if _, err := Convert(decimal.NewFromInt(-1001), "B", "1"); !errors.Is(err, ErrUnderflow) {
		t.Errorf("-1001 B in 1: error %v, want ErrUnderflow (10^-1001 is below the smallest decimal)", err)
	}
	if got, err := Convert(decimal.NewFromInt(1), "1", "B"); err != nil || !got.IsZero() {
		t.Errorf("1 in B = %v, %v, want 0 (log10 of 1)", got, err)
	}
}

// A value float64 cannot hold is lost above or below. Above is ErrNotFinite, as
// an infinite value is: ~ reads ErrUnderflow as a small value. Below, and not
// resolved by the shift by powers of ten, is ErrUnderflow and never 0
func TestALogarithmicValueBeyondFloat64(t *testing.T) {
	for _, tc := range []struct {
		value    string
		from, to string
		want     error
	}{
		{"400", "B", "1", ErrNotFinite},
		{"4000", "dB", "1", ErrNotFinite},
		{"-400", "[pH]", "mol/L", ErrNotFinite},
		{"1e200", "[m/s2/Hz^(1/2)]", "m2/s4/Hz", ErrNotFinite},
		{"-4000", "dB", "1", ErrUnderflow},
		{"4000", "[pH]", "mol/L", ErrUnderflow},
		{"1e-200", "[m/s2/Hz^(1/2)]", "m2/s4/Hz", ErrUnderflow},
		// Nothing between the value and zero fits, and what does is farther away:
		// 10^309, 10^2999, and 10^-330 whose double, 10^-260, fits
		{"-1", "B", "10*-310", ErrNotFinite},
		{"1", "B", "10*-1000.10*-1000.10*-1000", ErrNotFinite},
		{"-1", "B", "10*-1000.10*-1000.10*-1000", ErrNotFinite},
		{"400", "B", "10*-310", ErrNotFinite},
		{"-70", "[pH]", "10*400.mol/L", ErrUnderflow},
		// Nor does the canonical unit hold it: 10^400 and 10^-600
		{"-400", "B", "10*-800", ErrNotFinite},
		{"400", "B", "10*1000", ErrUnderflow},
		// Into a special unit: 10^500 and 10^-500
		{"1", "10*1000.m2/s4/Hz", "[m/s2/Hz^(1/2)]", ErrNotFinite},
		{"1", "10*-1000.m2/s4/Hz", "[m/s2/Hz^(1/2)]", ErrUnderflow},
		// Zero, or infinite, already as a float64
		{"1e-400", "[m/s2/Hz^(1/2)]", "m2/s4/Hz", ErrUnderflow},
		{"1e-400", "dB", "B", ErrUnderflow},
		{"-1e400", "B", "1", ErrUnderflow},
		{"1e400", "B", "1", ErrNotFinite},
		// Told from its exponent: as a number it is an integer of 10^9 digits
		{"-1000000000", "B", "1", ErrUnderflow},
	} {
		got, err := Convert(decimal.RequireFromString(tc.value), tc.from, tc.to)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s %s in %s = %v, %v; want %v", tc.value, tc.from, tc.to, got, err, tc.want)
		}
	}
}

// countingService counts the conversions through float64 a question takes
type countingService struct {
	ucumlib.ExactService
	conversions int
}

func (c *countingService) Convert(value float64, from, to string) (float64, error) {
	c.conversions++
	return c.ExactService.Convert(value, from, to)
}

// The direction of a lost value is found in a few conversions whatever its
// magnitude: an expression can write 1e308 'B', and halving it took two thousand
func TestTheDirectionOfALostValueTakesFewConversions(t *testing.T) {
	svc, err := exact()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value    string
		from, to string
		below    bool
	}{
		{"1e308", "B", "1", false},
		{"-1e308", "B", "1", true},
		{"1e308", "[pH]", "mol/L", true},
		{"-1e308", "[pH]", "mol/L", false},
		{"1e308", "Np", "1", false},
		{"-1e308", "Np", "1", true},
		{"1e308", "[m/s2/Hz^(1/2)]", "m2/s4/Hz", false},
		{"1e-200", "[m/s2/Hz^(1/2)]", "m2/s4/Hz", true},
		{"5e-324", "[m/s2/Hz^(1/2)]", "m2/s4/Hz", true},
		// No point to read a direction from: out of the domain of a root, and zero
		// and infinite already as a float64
		{"-1e-200", "[m/s2/Hz^(1/2)]", "m2/s4/Hz", true},
		{"1e-400", "[m/s2/Hz^(1/2)]", "m2/s4/Hz", true},
		{"-1e400", "B", "1", true},
	} {
		counting := &countingService{ExactService: svc}
		if below := lostBelow(counting, decimal.RequireFromString(tc.value), tc.from, tc.to); below != tc.below {
			t.Errorf("%s %s in %s: lost below is %v, want %v", tc.value, tc.from, tc.to, below, tc.below)
		}
		if counting.conversions > 30 {
			t.Errorf("%s %s in %s took %d conversions, want at most 30", tc.value, tc.from, tc.to, counting.conversions)
		}
	}
}

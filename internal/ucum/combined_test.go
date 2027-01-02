package ucum

import (
	"errors"
	"fmt"
	"math/big"
	"testing"

	"github.com/shopspring/decimal"

	ucumlib "github.com/gofhir/ucum/v4"
)

func TestCombinedRefusesWhatHasNoFactor(t *testing.T) {
	one := decimal.NewFromInt(1)
	if _, _, err := Divide(one, "m", decimal.Zero, "s", 16); err == nil {
		t.Error("1 'm' / 0 's': no error")
	}
	for _, units := range [][2]string{{"Cel", "m"}, {"m", "Cel"}, {"[pH]", "m"}} {
		if _, _, err := Multiply(one, units[0], one, units[1]); !errors.Is(err, ucumlib.ErrNotComposable) {
			t.Errorf("%v multiplied: %v, want ErrNotComposable", units, err)
		}
		if _, _, err := Divide(one, units[0], one, units[1], 16); !errors.Is(err, ucumlib.ErrNotComposable) {
			t.Errorf("%v divided: %v, want ErrNotComposable", units, err)
		}
	}
}

// Un factor enorme no se guarda, y las anotaciones de una unidad no pasan la cota
func TestCombinedKeepsABoundedCache(t *testing.T) {
	forgetFactors(t)
	one := decimal.NewFromInt(1)
	if _, _, err := Multiply(one, "[pi]300", one, "%"); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []pairKind{productKind, factorKind} {
		if _, ok := factors.Load(pairKey{kind: kind, from: "[pi]300", to: "%"}); ok {
			t.Errorf("a factor over maxFactorBits was kept (kind %d)", kind)
		}
	}
	if _, _, err := Multiply(one, "g", one, "mg"); err != nil {
		t.Fatal(err)
	}
	if _, ok := factors.Load(pairKey{kind: productKind, from: "g", to: "mg"}); !ok {
		t.Error("the factor of 'g' by 'mg' was not kept")
	}
	for i := range maxFactors + 100 {
		value, unit, err := Multiply(one, fmt.Sprintf("m{%d}", i), one, "s")
		if err != nil || unit != "m.s" || !value.Equal(one) {
			t.Fatalf("1 'm{%d}' * 1 's' = %s '%s', %v", i, value, unit, err)
		}
	}
	got := 0
	factors.Range(func(_, _ any) bool {
		got++
		return true
	})
	if got > maxFactors {
		t.Errorf("%d pairs kept, more than %d", got, maxFactors)
	}
}

// A pair with no factor has none to measure: its error is kept
func TestFactorKeepsTheErrorOfAPairWithNone(t *testing.T) {
	forgetFactors(t)
	if _, err := Factor("Cel", "K"); !NotLinear(err) {
		t.Fatalf("Factor(Cel, K) = %v, want ErrNotLinear", err)
	}
	found, ok := factors.Load(pairKey{kind: factorKind, from: "Cel", to: "K"})
	if !ok || !NotLinear(found.(foundFactor).err) {
		t.Errorf("the error of Cel and K was not kept: %v, %v", found, ok)
	}
}

// The factor Factor shares is not the one a product inverts
func TestCombinedDoesNotChangeTheSharedFactor(t *testing.T) {
	forgetFactors(t)
	one := decimal.NewFromInt(1)
	// 1 mg is 0.001 g: a product in mg multiplies by 1000
	value, unit, err := Multiply(one, "mg", one, "g")
	if err != nil || unit != "mg2" || !value.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("1 'mg' * 1 'g' = %s '%s', %v; want 1000 'mg2'", value, unit, err)
	}
	if factor, err := Factor("mg", "g"); err != nil || factor.Cmp(big.NewRat(1, 1000)) != 0 {
		t.Errorf("Factor(mg, g) = %v, %v after a product; want 1/1000", factor, err)
	}
}

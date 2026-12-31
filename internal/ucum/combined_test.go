package ucum

import (
	"fmt"
	"testing"

	"github.com/shopspring/decimal"
)

func TestCombinedRefusesWhatHasNoFactor(t *testing.T) {
	one := decimal.NewFromInt(1)
	if _, _, err := Divide(one, "m", decimal.Zero, "s", 16); err == nil {
		t.Error("1 'm' / 0 's': no error")
	}
	for _, units := range [][2]string{{"Cel", "m"}, {"m", "Cel"}, {"[pH]", "m"}} {
		if _, _, err := Multiply(one, units[0], one, units[1]); !NotLinear(err) {
			t.Errorf("%v multiplied: %v, want ErrNotLinear", units, err)
		}
		if _, _, err := Divide(one, units[0], one, units[1], 16); !NotLinear(err) {
			t.Errorf("%v divided: %v, want ErrNotLinear", units, err)
		}
	}
}

// Un factor enorme no se guarda, y las anotaciones de una unidad no pasan la cota
func TestCombinedKeepsABoundedCache(t *testing.T) {
	forgetFactors(t)
	one := decimal.NewFromInt(1)
	if _, _, err := Multiply(one, "[pi]300", one, "[IU]"); err != nil {
		t.Fatal(err)
	}
	if _, ok := factors.Load(pairKey{kind: productKind, from: "[pi]300", to: "[IU]"}); ok {
		t.Error("a factor over maxFactorBits was kept")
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

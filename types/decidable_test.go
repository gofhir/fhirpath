package types

import "testing"

// Plan 031 (FP-33): Decidable es Comparable (la misma dimensión) menos los
// pares sin forma racional. Los valores esperados salen del plan §5 y §7.
func TestQuantityDecidable(t *testing.T) {
	q := func(s string) Quantity {
		t.Helper()
		v, err := NewQuantity(s)
		if err != nil {
			t.Fatalf("NewQuantity(%q): %v", s, err)
		}
		return v
	}
	tests := []struct {
		x, y       string
		comparable bool
		decidable  bool
	}{
		{"1 '[pH]'", "1 'mol/L'", true, false},
		{"1 'mol/L'", "1 '[pH]'", true, false},
		{"1 'B'", "10 'dB'", true, false},
		{"10 'dB'", "1 'B'", true, false},
		{"1 'B[W]'", "1 'B[kW]'", true, false},
		{"1 '[pH]'", "1 '[pH]'", true, true},
		{"1 '[pH]'", "2 '[pH]{x}'", true, true},
		{"1 'B{y}'", "1 'B'", true, true},
		{"1 'm'", "100 'cm'", true, true},
		{"1 'Cel'", "1 '[degF]'", true, true},
		{"1 'Cel'", "1 'K'", true, true},
		{"1 year", "1 'a'", false, false},
		{"1 day", "24 hours", true, true},
		{"1 'cm'", "1 's'", false, false},
		{"1 '[pH]'", "1 'cm'", false, false},
	}
	for _, tt := range tests {
		x, y := q(tt.x), q(tt.y)
		for _, dir := range [][2]Quantity{{x, y}, {y, x}} {
			if got := dir[0].Comparable(dir[1]); got != tt.comparable {
				t.Errorf("%s Comparable %s = %v, want %v", dir[0], dir[1], got, tt.comparable)
			}
			if got := dir[0].Decidable(dir[1]); got != tt.decidable {
				t.Errorf("%s Decidable %s = %v, want %v", dir[0], dir[1], got, tt.decidable)
			}
		}
	}
}

// Una pareja sin decidir ni es igual, ni se ordena, ni es equivalente, en las
// dos direcciones; la misma escala anotada se compara por valor.
func TestQuantityUndecidedPairs(t *testing.T) {
	q := func(s string) Quantity {
		v, err := NewQuantity(s)
		if err != nil {
			t.Fatalf("NewQuantity(%q): %v", s, err)
		}
		return v
	}
	for _, p := range [][2]string{{"1 '[pH]'", "1 'mol/L'"}, {"1 'B'", "10 'dB'"}, {"1 'Np'", "1 'B'"}, {"1 'B[W]'", "10 'W'"}} {
		x, y := q(p[0]), q(p[1])
		for _, dir := range [][2]Quantity{{x, y}, {y, x}} {
			if dir[0].Equal(dir[1]) {
				t.Errorf("%s Equal %s = true, want false", dir[0], dir[1])
			}
			if dir[0].Equivalent(dir[1]) {
				t.Errorf("%s Equivalent %s = true, want false", dir[0], dir[1])
			}
			if _, err := dir[0].Compare(dir[1]); err == nil {
				t.Errorf("%s Compare %s: no error, want ErrIncompatibleUnits", dir[0], dir[1])
			}
		}
	}
	a, b := q("1 '[pH]'"), q("1 '[pH]{x}'")
	if !a.Equal(b) || !b.Equal(a) || !a.Equivalent(b) || !b.Equivalent(a) {
		t.Error("1 '[pH]' and 1 '[pH]{x}' are not equal and equivalent")
	}
	if order, err := a.Compare(q("2 '[pH]{x}'")); err != nil || order != -1 {
		t.Errorf("1 '[pH]' Compare 2 '[pH]{x}' = %d, %v, want -1", order, err)
	}
}

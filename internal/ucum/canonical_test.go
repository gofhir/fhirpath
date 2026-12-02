package ucum

import (
	"errors"
	"math/big"
	"strings"
	"testing"
)

// TestCanonicalAgreesWithTheLibrary: Canonical guarda la recta de cada unidad,
// y su resultado tiene que ser el de CanonicalRat de la biblioteca para todo
// valor, en escalas de razón y con desplazamiento (plan 028, code review ronda 2).
func TestCanonicalAgreesWithTheLibrary(t *testing.T) {
	units := []string{"mg", "kg", "[lb_av]", "mL/min/{1.73_m2}", "10*3/uL", "Cel", "[degF]", "[degRe]", "K", "%", "[pi].rad", "h", "mo", "[iU]"}
	values := []*big.Rat{big.NewRat(0, 1), big.NewRat(1, 1), big.NewRat(-7, 3), big.NewRat(37, 1), big.NewRat(31015, 100), big.NewRat(1, 1000000007)}
	for _, unit := range units {
		for _, value := range values {
			// Dos veces: la segunda sale de la recta guardada
			for range 2 {
				got, gotUnit, err := Canonical(value, unit)
				want, wantUnit, wantErr := CanonicalRat(value, unit)
				if (err != nil) != (wantErr != nil) || err == nil && (got.Cmp(want) != 0 || gotUnit != wantUnit) {
					t.Errorf("Canonical(%v, %s) = %v %s %v, the library gives %v %s %v", value, unit, got, gotUnit, err, want, wantUnit, wantErr)
				}
			}
		}
	}
	for _, unit := range []string{"[pH]", "B", "[p'diop]", "[m/s2/Hz^(1/2)]"} {
		if _, _, err := Canonical(big.NewRat(3, 1), unit); !NotRational(err) {
			t.Errorf("Canonical(3, %s) errs %v, want the error NotRational reports", unit, err)
		}
	}
}

// TestCanonicalRefusesAHugeLine: [pi]99 repetido es una recta de cientos de
// miles de bits, y aplicarla a cada valor cuesta milisegundos (code review 028,
// ronda 2): Canonical no la aplica.
func TestCanonicalRefusesAHugeLine(t *testing.T) {
	for _, unit := range []string{strings.Repeat("[pi]99.", 8) + "[pi]99", "[pi]999"} {
		if _, _, err := Canonical(big.NewRat(1, 1), unit); !errors.Is(err, ErrLineTooLarge) {
			t.Errorf("Canonical(1, %.20s…) errs %v, want ErrLineTooLarge", unit, err)
		}
	}
}

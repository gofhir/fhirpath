package types

import (
	"math/big"
	"math/rand/v2"
	"testing"

	ucumfhir "github.com/gofhir/ucum/v4/fhir"

	"github.com/gofhir/fhirpath/internal/decimals"
	"github.com/gofhir/fhirpath/internal/ucum"
)

// Plan 053: whatever unit a product or a quotient is written in, it is worth the
// product or quotient of the operands' canonical values, computed here with
// CanonicalRat, which the code under test does not use for the factor. Over the
// ucum-common codes, sampled, with commensurable pairs among them.
func TestQuantityProductUnitsKeepTheCanonicalValue(t *testing.T) {
	codes := ucumfhir.CommonCodes()
	canonical := func(value *big.Rat, unit string) *big.Rat {
		t.Helper()
		got, _, err := ucum.CanonicalRat(value, unit)
		if err != nil {
			t.Fatalf("the unit %q does not read back: %v", unit, err)
		}
		return got
	}
	dimension := func(unit string) string {
		t.Helper()
		_, got, err := ucum.CanonicalRat(big.NewRat(1, 1), unit)
		if err != nil {
			t.Fatalf("the unit %q does not read: %v", unit, err)
		}
		return got
	}
	r := rand.New(rand.NewPCG(50, 319))
	partner := func(code string) string {
		var partners []string
		for _, other := range codes {
			if other != code && ucum.Comparable(code, other) {
				partners = append(partners, other)
			}
		}
		if len(partners) == 0 {
			return code
		}
		return partners[r.IntN(len(partners))]
	}

	written, commensurable := 0, 0
	const samples = 300
	for range samples {
		left := codes[r.IntN(len(codes))]
		for _, right := range []string{codes[r.IntN(len(codes))], partner(left)} {
			// A unit '1' is a number that scales, and the value is rounded as
			// one: its cases are written by hand
			if left == DefaultQuantityUnit || right == DefaultQuantityUnit {
				continue
			}
			a, b := randomDecimal(r), randomDecimal(r)
			for _, divide := range []bool{false, true} {
				operation := NewQuantityFromDecimal(a, left).MultiplyQuantity
				places := 34
				if divide {
					operation = NewQuantityFromDecimal(a, left).DivideQuantity
					places = 16
				}
				got, err := operation(NewQuantityFromDecimal(b, right))
				if ucum.Special(left) || ucum.Special(right) {
					if err == nil {
						t.Errorf("'%s', '%s' (divide %v) = %s, want an error: a special unit", left, right, divide, got)
					}
					continue
				}
				if err != nil {
					t.Errorf("%s '%s', %s '%s' (divide %v): %v", a, left, b, right, divide, err)
					continue
				}
				// Its dimension is the one of the two units, read by the library as
				// one code, which it does not compose
				pair := "(" + left + ").(" + right + ")"
				if divide {
					pair = "(" + left + ")/(" + right + ")"
				}
				if got, want := dimension(got.Unit()), dimension(pair); got != want {
					t.Errorf("'%s', '%s' (divide %v) is of dimension %s, want %s", left, right, divide, got, want)
				}
				want := canonical(a.Rat(), left)
				if divide {
					want.Quo(want, canonical(b.Rat(), right))
				} else {
					want.Mul(want, canonical(b.Rat(), right))
				}
				want.Quo(want, canonical(big.NewRat(1, 1), got.Unit()))
				if exact, ends := want.FloatPrec(); ends && exact > decimals.ExactPlaces {
					continue
				}
				written++
				if expected := writtenByHand(want, places); !got.Value().Equal(expected) {
					t.Errorf("%s '%s', %s '%s' (divide %v) = %s '%s', want %s",
						a, left, b, right, divide, got.Value(), got.Unit(), expected)
				}
				if !ucum.Comparable(left, right) {
					continue
				}
				commensurable++
				// Both operands are read in one of the two units, and nothing else is
				if !madeOf(got.Unit(), left, divide) && !madeOf(got.Unit(), right, divide) {
					t.Errorf("'%s', '%s' (divide %v) is in '%s', made of neither", left, right, divide, got.Unit())
				}
			}
		}
	}
	// The sample answers: most of it is not special and fits
	if written < samples*3 || commensurable < samples {
		t.Errorf("%d values compared, %d commensurable: the sample is not exercising the rule", written, commensurable)
	}
}

// madeOf reports whether unit is the one of code times, or over, itself, or '1',
// where its atoms cancel or only a number is left.
func madeOf(unit, code string, divide bool) bool {
	if unit == DefaultQuantityUnit {
		return true
	}
	if divide {
		return false
	}
	square, err := NewQuantityFromDecimal(oneDecimal, code).MultiplyQuantity(NewQuantityFromDecimal(oneDecimal, code))
	return err == nil && square.Unit() == unit
}

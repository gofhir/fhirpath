package conformance

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/types"
)

// Plan 027 (FP-28): la pertenencia y las operaciones de conjunto deciden dos
// elementos como lo hace =. Los valores esperados salen de FHIRPath 3.0.0 (la cita
// de cada caso), de las mediciones del plan §1 (Java 6.10.2 donde coincide con el
// texto) y de las elecciones D1 A y D2 A. Ninguno sale de correr este motor.

const (
	citeDistinct  = `FHIRPath 3.0.0 distinct(): "Items are considered to be equal when the equals (=) operator returns true"`
	citeUnion     = `FHIRPath 3.0.0 |: "items are considered duplicates if and only if the equals (=) operator returns true"`
	citeIn        = `FHIRPath 3.0.0 in: "returns true if the item is in the right operand using equality semantics"`
	citeEmptyDims = `FHIRPath 3.0.0 equals: quantities of different dimensions are not comparable, the result is empty; "false and empty both indicate that the items are not duplicates"`
)

// membershipPair es un par (x, y) de lecturas del recurso, y lo que el plan dice
// de él.
type membershipPair struct {
	name       string
	resource   string
	x, y       string
	eq         string // x = y: "true", "false" o "" para vacío
	member     bool   // x pertenece a y, y por tanto las siete expresiones del criterio 1
	overflow   bool   // D1 A: duplicados aunque = sea vacío
	needsModel bool   // solo se evalúa con modelo
	note       string
}

func membershipPairs() []membershipPair {
	return []membershipPair{
		{"id", qmObsFixture, qmLow(0), qmLow(1), "true", true, false, false, citeUnion + "; Java 6.10.2 decides the id pair as =, true"},
		{"unit mg and ug", qmObsFixture, qmLow(2), qmLow(3), "true", true, false, false, citeDistinct + "; 1 mg = 1000 ug is true, so they are duplicates"},
		{"display", qmObsFixture, qmLow(4), qmLow(5), "true", true, false, false, citeIn + "; the unit text is a display, the code decides"},
		{"key order", qmObsFixture, qmLow(5), qmLow(6), "true", true, false, false, citeIn + "; the order of the members is no property of the value"},
		{"dimension", qmObsFixture, qmLow(7), qmLow(8), "", false, false, false, citeEmptyDims},
		{"comparator", qmObsFixture, qmLow(2), qmLow(9), "true", true, false, false, citeUnion + "; CONFORMANCE.md: a quantity's comparator is not read, = is true (Java agrees)"},
		{"calendar a and mo", qmObsFixture, qmLow(10), qmLow(11), "true", true, false, false, citeUnion + "; UCUM 1 'a' = 12 'mo' is true here and in Java; both references say in is true"},
		{"overflow with different ids", qmObsFixture, qmLow(12), qmLow(13), "", true, true, false, "plan D1 A: an overflowing Quantity is a duplicate of one with the same value and unit, as both references say"},
		{"overflow against itself", qmObsFixture, qmLow(12), qmLow(12), "", true, true, false, "plan D1 A"},
		{"different value", qmObsFixture, qmLow(2), qmLow(14), "false", false, false, false, citeUnion + "; 1 mg and 2 mg are not equal"},
		{"Money by id", qmClaimFixture, qmNet(0), qmNet(1), "true", true, false, false, "plan D2 A and CONFORMANCE.md: Money by amount and currency; " + citeUnion},
		{"Money by escaped key", qmClaimFixture, qmNet(0), qmNet(2), "true", true, false, false, "plan A4: a key written \\u0063urrency is the key currency; " + citeUnion},
		{"Money by currency", qmClaimFixture, qmNet(0), qmNet(3), "false", false, false, false, "10 USD is not 10 EUR; " + citeUnion},
		{"Quantity against Money", qmClaimFixture, qmNet(0), "Claim.item[4].quantity", "false", false, false, false, "plan §3: a Money is no Quantity; " + citeUnion},
		{"adjudications by category", qmClaimResponseFixture, qmAdj + "[0]", qmAdj + "[1]", "false", false, false, true, "FP-29: with a model an adjudication is no Quantity, so the category tells them apart; " + citeUnion},
		{"adjudication against another beyond the bound", qmClaimResponseFixture, qmAdj + "[0]", qmAdj + "[2]", "false", false, false, true, "plan A6; " + citeUnion},
		{"adjudication beyond the bound against itself", qmClaimResponseFixture, qmAdj + "[2]", qmAdj + "[2]", "true", true, false, true, "plan A6: the type is checked before the range, so x = x is true, as in is"},
	}
}

// membershipCalls son las siete expresiones del criterio 1 de x contra y.
func membershipCalls(x, y string) []string {
	return []string{
		x + " in " + y,
		y + " contains " + x,
		"(" + y + " | " + x + ").count() = 1",
		y + ".combine(" + x + ").isDistinct().not()",
		x + ".intersect(" + y + ").exists()",
		x + ".exclude(" + y + ").empty()",
		x + ".subsetOf(" + y + ")",
	}
}

var compiledExpressions = map[string]*fhirpath.Expression{}

// evaluateMembership evalúa expr sobre el recurso, con el modelo o sin él. Las
// expresiones se compilan una vez.
func evaluateMembership(model fhirpath.Model, resource, expr string) (string, error) {
	c, ok := compiledExpressions[expr]
	if !ok {
		var err error
		if c, err = fhirpath.Compile(expr); err != nil {
			return "", err
		}
		compiledExpressions[expr] = c
	}
	var (
		result types.Collection
		err    error
	)
	if model == nil {
		result, err = c.Evaluate([]byte(resource))
	} else {
		result, err = c.EvaluateWithOptions([]byte(resource), fhirpath.WithModel(model))
	}
	if err != nil {
		return "", err
	}
	return result.String(), nil
}

func membershipModes() []struct {
	name  string
	model fhirpath.Model
} {
	modes := make([]struct {
		name  string
		model fhirpath.Model
	}, 0, len(symmetryModels)+1)
	for _, m := range symmetryModels {
		modes = append(modes, struct {
			name  string
			model fhirpath.Model
		}{m.name, m.model})
	}
	return append(modes, struct {
		name  string
		model fhirpath.Model
	}{"without a model", nil})
}

func boolWant(b bool) string { return fmt.Sprintf("[%v]", b) }

// TestMembershipDecidesAsEquals: la tabla del plan, escrita a mano.
func TestMembershipDecidesAsEquals(t *testing.T) {
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, p := range membershipPairs() {
				if p.needsModel && mode.model == nil {
					continue
				}
				check := func(expr, want string) {
					t.Helper()
					got, err := evaluateMembership(mode.model, p.resource, expr)
					if err != nil {
						t.Errorf("%s: %s: unexpected error %v", p.name, expr, err)
						return
					}
					if got != want {
						t.Errorf("%s: %s = %s, want %s (%s)", p.name, expr, got, want, p.note)
					}
				}
				wantEq := "[]"
				if p.eq != "" {
					wantEq = "[" + p.eq + "]"
				}
				check(p.x+" = "+p.y, wantEq)
				for _, expr := range membershipCalls(p.x, p.y) {
					check(expr, boolWant(p.member))
				}
				count := "[2]"
				if p.member {
					count = "[1]"
				}
				check("("+p.x+" | "+p.y+").count()", count)
				check(p.x+".union("+p.y+").count()", count)
				check("("+p.x+").combine("+p.y+").distinct().count()", count)
				check(p.y+".combine("+p.x+").isDistinct()", boolWant(!p.member))
				check(p.x+".combine("+p.y+").isDistinct()", boolWant(!p.member))
				check(p.y+".supersetOf("+p.x+")", boolWant(p.member))
			}
		})
	}
}

// crossPair es un par que sale de las lecturas de un recurso.
type crossPair struct {
	resource   string
	x, y       string
	overflow   bool
	needsModel bool
}

func crossPairs() []crossPair {
	out := make([]crossPair, 0, 16*16+25+9)
	for i := range 16 {
		for j := range 16 {
			sameOverflow := ((i == 12 || i == 13) && (j == 12 || j == 13)) || (i == 15 && j == 15)
			out = append(out, crossPair{qmObsFixture, qmLow(i), qmLow(j), sameOverflow, false})
		}
	}
	claim := []string{qmNet(0), qmNet(1), qmNet(2), qmNet(3), "Claim.item[4].quantity"}
	for _, x := range claim {
		for _, y := range claim {
			out = append(out, crossPair{qmClaimFixture, x, y, false, false})
		}
	}
	for i := range 3 {
		for j := range 3 {
			out = append(out, crossPair{qmClaimResponseFixture, fmt.Sprintf("%s[%d]", qmAdj, i), fmt.Sprintf("%s[%d]", qmAdj, j), i == 2 && j == 2, true})
		}
	}
	return out
}

// TestMembershipAgreesWithEqualsForEveryPair (criterio 1): las siete
// expresiones son verdaderas exactamente donde y = x lo es, o dos Quantity más
// allá de la cota con el mismo valor y unidad (D1). Desde el plan 028 (que
// cerró FP-21, las unidades de calendario, y FP-30, un número ante una unidad
// diminuta) = decide con valores exactos y es simétrica: y = x y x = y dan lo
// mismo en cada par, y las siete expresiones responden esa única respuesta.
func TestMembershipAgreesWithEqualsForEveryPair(t *testing.T) {
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			var pairs, failures int
			for _, p := range crossPairs() {
				if p.needsModel && mode.model == nil {
					continue
				}
				pairs++
				truth := func(expr string) bool {
					got, err := evaluateMembership(mode.model, p.resource, expr)
					if err != nil {
						t.Errorf("%s: unexpected error %v", expr, err)
						failures++
						return false
					}
					return got == "[true]"
				}
				// La simetría se mira en el resultado entero: [false] y [] no son
				// la misma respuesta, aunque ninguno sea verdadero
				raw := func(expr string) string {
					got, err := evaluateMembership(mode.model, p.resource, expr)
					if err != nil {
						return "error: " + err.Error()
					}
					return got
				}
				if yxRaw, xyRaw := raw(p.y+" = "+p.x), raw(p.x+" = "+p.y); yxRaw != xyRaw {
					failures++
					if failures <= 20 {
						t.Errorf("%s against %s: y = x is %s but x = y is %s, = is not symmetric", p.x, p.y, yxRaw, xyRaw)
					}
					continue
				}
				yx := truth(p.y + " = " + p.x)
				var verdicts []bool
				for _, expr := range membershipCalls(p.x, p.y) {
					verdicts = append(verdicts, truth(expr))
				}
				want := yx
				if p.overflow {
					want = true
				}
				if slices.ContainsFunc(verdicts, func(v bool) bool { return v != want }) {
					failures++
					if failures <= 20 {
						t.Errorf("%s against %s: = gives %v, overflow %v, but the seven expressions give %v", p.x, p.y, yx, p.overflow, verdicts)
					}
				}
			}
			t.Logf("%d pairs, %d failures", pairs, failures)
		})
	}
}

// TestEmptyEqualsStaysEmpty (criterio 3): un = vacío no pasa a falso. El plan
// cambia la pertenencia, no la respuesta de =.
func TestEmptyEqualsStaysEmpty(t *testing.T) {
	tests := []struct{ name, expr, note string }{
		{"dates of different precision", `@2012-01 = @2012-01-01`, "FHIRPath 3.0.0 Date equality: different precision, the result is empty"},
		{"times of different precision", `@T10:00 = @T10:00:00`, "FHIRPath 3.0.0 Time equality: different precision, the result is empty"},
		{"different dimensions", qmLow(7) + " = " + qmLow(8), "plan §1: quantities of different dimensions are unknown"},
		{"different dimensions, literals", `1 'cm' = 1 's'`, "plan §1"},
		{"a number against an overflow", qmLow(15) + " = 1", "CONFORMANCE.md, The range of a Decimal: a value beyond the bound has no quantity (#232)"},
		{"an overflow against a number", "1 = " + qmLow(15), "same, the other order"},
		{"two overflows with different ids", qmLow(12) + " = " + qmLow(13), "plan D1 A: = stays empty, only the set operations differ"},
		{"an overflow against itself", qmLow(12) + " = " + qmLow(12), "plan D1 A"},
	}
	for _, mode := range membershipModes() {
		for _, tt := range tests {
			t.Run(mode.name+"/"+tt.name, func(t *testing.T) {
				got, err := evaluateMembership(mode.model, qmObsFixture, tt.expr)
				if err != nil {
					t.Fatal(err)
				}
				if got != "[]" {
					t.Errorf("%s = %s, want [] (%s)", tt.expr, got, tt.note)
				}
			})
		}
	}
}

// TestRepeatKeepsTheFirstOfTwoEqualQuantities (criterio 4, A9): repeat() deduplica
// como =, así que de dos Quantity iguales con una extension cada una deja la
// primera y no llega a la extensión de la segunda. FHIRPath 3.0.0 repeat():
// "as long as the projection yields new items (as determined by the equals (=)
// operator)".
func TestRepeatKeepsTheFirstOfTwoEqualQuantities(t *testing.T) {
	const walk = `Observation.repeat(referenceRange.low | extension)`
	tests := []struct{ expr, want string }{
		{walk + `.where($this is Quantity).count()`, "[1]"},
		{walk + `.extension.url.count()`, "[1]"},
		{walk + `.extension.where(url.endsWith('second')).exists()`, "[false]"},
		{walk + `.extension.where(url.endsWith('first')).exists()`, "[true]"},
	}
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, tt := range tests {
				got, err := evaluateMembership(mode.model, qmRepeatFixture, tt.expr)
				if err != nil {
					t.Errorf("%s: %v", tt.expr, err)
					continue
				}
				if got != tt.want {
					t.Errorf("%s = %s, want %s", tt.expr, got, tt.want)
				}
			}
		})
	}
}

// repeatRangeFixture escribe n elementos con un texto cada uno, y al final dos
// lows más allá de la cota con ids distintos: repeat() junta n cadenas con
// clave de índice y las dos cantidades.
func repeatRangeFixture(n int) string {
	var b strings.Builder
	b.WriteString(`{"resourceType":"Observation","status":"final","code":{"text":"c"},"referenceRange":[`)
	for i := range n {
		fmt.Fprintf(&b, `{"text":"t%d"},`, i)
	}
	b.WriteString(`{"low":{"value":1e1000,"unit":"mg","id":"a"}},{"low":{"value":1e1000,"unit":"mg","id":"b"}}]}`)
	return b.String()
}

// repeatClaimFixture escribe n items con su sequence, y al final dos con Money
// de ids distintos.
func repeatClaimFixture(n int) string {
	var b strings.Builder
	b.WriteString(`{"resourceType":"Claim","status":"active","type":{"text":"c"},"use":"claim","patient":{"reference":"Patient/p"},"created":"2020-01-01","provider":{"reference":"Practitioner/p"},"priority":{"text":"c"},"insurance":[{"sequence":1,"focal":true,"coverage":{"reference":"Coverage/c"}}],"item":[`)
	for i := range n {
		fmt.Fprintf(&b, `{"sequence":%d,"productOrService":{"text":"p"}},`, i+100)
	}
	b.WriteString(`{"sequence":1,"productOrService":{"text":"p"},"net":{"value":10,"currency":"USD","id":"a"}},{"sequence":2,"productOrService":{"text":"p"},"net":{"value":10.0,"currency":"USD","id":"b"}}]}`)
	return b.String()
}

// TestRepeatDedupesThroughTheIndex (criterio 2, repeat): con el índice (40
// elementos) y bajo el umbral (20), las dos cantidades más allá de la cota y los
// dos Money son duplicados.
func TestRepeatDedupesThroughTheIndex(t *testing.T) {
	for _, mode := range membershipModes() {
		for _, n := range []int{20, 31, 40} {
			t.Run(fmt.Sprintf("%s/%d fillers", mode.name, n), func(t *testing.T) {
				// n textos y una sola Quantity beyond bound (D1 A)
				got, err := evaluateMembership(mode.model, repeatRangeFixture(n), `Observation.repeat(referenceRange.text | referenceRange.low).count()`)
				if err != nil {
					t.Fatal(err)
				}
				if want := fmt.Sprintf("[%d]", n+1); got != want {
					t.Errorf("overflowing Quantities: count = %s, want %s", got, want)
				}
				// n sequence y un solo Money (D2 A); los dos Money llevan sequence 1 y 2,
				// que se suman a los n
				got, err = evaluateMembership(mode.model, repeatClaimFixture(n), `Claim.repeat(item.net | item.sequence).count()`)
				if err != nil {
					t.Fatal(err)
				}
				if want := fmt.Sprintf("[%d]", n+2+1); got != want {
					t.Errorf("Money: count = %s, want %s", got, want)
				}
			})
		}
	}
}

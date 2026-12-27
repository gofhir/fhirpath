package conformance

import (
	"fmt"
	"testing"
)

// Plan 044 (FP-47, decidido): dos cantidades cuyas unidades no se convierten
// (inconmensurables o inválidas) no son equivalentes: ~ es false y !~ true,
// nunca vacío. Los valores esperados salen del texto, no de correr el motor:
//
//   - FHIRPath 2.0.0, normativa y la que citan R4 y R5, Quantity Equivalence:
//     "units of 'cm2' and 'cm' cannot [be compared] ... Attempting to operate
//     on quantities with invalid units will result in `false`";
//   - 3.0.0 lo cambia a vacío en un párrafo STU ("the result of the
//     equivalence comparison is empty"); fhirpath.js 5.2.0 y el validador
//     6.10.2 responden false y true (sonda probe044), y CONFORMANCE.md, "When
//     2.0.0 and 3.0.0 disagree", sigue la respuesta común de ambas librerías y,
//     si no la hay, la 2.0.0.
const citeFP47 = `FHIRPath 2.0.0 Quantity Equivalence: "invalid units will result in false"; both references agree; plan 044`

// incommensurablePairs son pares (x, y) cuya conversión no existe: otra
// dimensión, otra potencia de la misma, una unidad que UCUM no define, con
// valores cero y negativos.
var incommensurablePairs = [][2]string{
	{"1 'cm'", "1 's'"},
	{"1 'cm'", "1 'cm2'"},
	{"1 'cm'", "1 'xyz'"},
	{"1 'xyz'", "1 'abc'"},
	{"0 'g'", "0 'm'"},
	{"-2.5 'kg'", "-2.5 'L'"},
}

func incommensurableCases(x, y string) []luCase {
	return []luCase{
		{expr: fmt.Sprintf("(%s) ~ (%s)", x, y), want: "[false]", note: citeFP47},
		{expr: fmt.Sprintf("(%s) !~ (%s)", x, y), want: "[true]", note: citeFP47},
		{expr: fmt.Sprintf("((%s) ~ (%s)).empty()", x, y), want: "[false]", note: citeFP47 + ": never empty"},
		{expr: fmt.Sprintf("((%s) !~ (%s)).empty()", x, y), want: "[false]", note: citeFP47 + ": never empty"},
	}
}

func TestIncommensurableQuantitiesAreNotEquivalent(t *testing.T) {
	for _, p := range incommensurablePairs {
		for _, dir := range [][2]string{{p[0], p[1]}, {p[1], p[0]}} {
			x, y := dir[0], dir[1]
			t.Run(x+" against "+y, func(t *testing.T) {
				runLuCases(t, luObsFixture, incommensurableCases(x, y))
			})
		}
	}
}

// Los casos de control: la misma unidad, aunque UCUM no la defina, se compara por
// valor ("the dimensions of each quantity must be the same"), y en una
// colección el par inconmensurable hace false el todo, no vacío.
func TestIncommensurableEquivalenceControls(t *testing.T) {
	runLuCases(t, luObsFixture, []luCase{
		{expr: "1 'xyz' ~ 1 'xyz'", want: "[true]", note: "same unit, compared by value"},
		{expr: "1 'xyz' ~ 2 'xyz'", want: "[false]", note: "same unit, compared by value"},
		{expr: "1 'xyz' !~ 2 'xyz'", want: "[true]", note: "same unit, compared by value"},
		{expr: "(1 'cm' | 2 'cm') ~ (1 's' | 2 'cm')", want: "[false]", note: citeFP47 + ": an item with no equivalent"},
		{expr: "(1 'cm' | 2 'cm') ~ (2 'cm' | 10 'mm')", want: "[true]", note: "control: every item has an equivalent"},
	})
}

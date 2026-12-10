package conformance

import (
	"fmt"
	"strings"
	"testing"
)

// Plan 031 (FP-33), decisión D2: dos cantidades de unidades distintas, donde la
// biblioteca dice que una conversión no tiene forma racional (las escalas
// logarítmica, tan y raíz cuadrada), no se comparan: responden como unidades
// inconmensurables (1 'cm' contra 1 's'). Los valores esperados salen de la
// tabla del plan §5 y de FHIRPath 3.0.0, no de correr el motor:
//
//   - equals: "If the quantities have different units ... Implementations that
//     do NOT support UCUM unit conversion may return empty ({ }) for
//     calculations involving quantities with different units";
//   - equivalent: dos cantidades de unidades que no se convierten no son
//     equivalentes (false), como 1 'cm' ~ 1 's';
//   - comparison: "If the quantities cannot be compared ... the result is
//     empty";
//   - |, union, distinct, in, intersect, exclude, subsetOf, supersetOf: "items
//     are considered duplicates if and only if the equals (=) operator returns
//     true"; con = vacío, nunca son duplicados;
//   - sort(): como 1 'cm' contra 1 's', un error.

const (
	citeD2Equals  = `FHIRPath 3.0.0 equals: "Implementations that do NOT support UCUM unit conversion may return empty ({ }) for calculations involving quantities with different units"; plan 031 §5`
	citeD2Compare = `FHIRPath 3.0.0 comparison: quantities that cannot be compared give empty; plan 031 §5`
	citeD2Dup     = `FHIRPath 3.0.0 |: "items are considered duplicates if and only if the equals (=) operator returns true"; plan 031 §5`
)

type luCase struct {
	expr string
	want string // "" no se usa con wantErr
	err  bool
	note string
}

// d2Cases es la tabla del plan §5 para dos cantidades x e y de unidades que no
// se deciden.
func d2Cases(x, y string) []luCase {
	both := fmt.Sprintf("(%s).combine(%s)", x, y)
	cs := make([]luCase, 0, 22)
	for _, op := range []string{"=", "!=", "<", "<=", ">", ">="} {
		note := citeD2Equals
		if op != "=" && op != "!=" {
			note = citeD2Compare
		}
		cs = append(cs, luCase{expr: fmt.Sprintf("(%s) %s (%s)", x, op, y), want: "[]", note: note})
	}
	cs = append(cs,
		luCase{expr: fmt.Sprintf("(%s) ~ (%s)", x, y), want: "[false]", note: "equivalent: units that do not convert are not equivalent; plan 031 §5"},
		luCase{expr: fmt.Sprintf("(%s) !~ (%s)", x, y), want: "[true]", note: "plan 031 §5"},
		luCase{expr: fmt.Sprintf("((%s) | (%s)).count()", x, y), want: "[2]", note: citeD2Dup},
		luCase{expr: fmt.Sprintf("(%s).union(%s).count()", x, y), want: "[2]", note: citeD2Dup},
		luCase{expr: both + ".distinct().count()", want: "[2]", note: citeD2Dup},
		luCase{expr: both + ".isDistinct()", want: "[true]", note: citeD2Dup},
		luCase{expr: fmt.Sprintf("(%s) in (%s)", x, y), want: "[false]", note: citeD2Dup},
		luCase{expr: fmt.Sprintf("(%s) contains (%s)", y, x), want: "[false]", note: citeD2Dup},
		luCase{expr: fmt.Sprintf("(%s).intersect(%s).count()", x, y), want: "[0]", note: citeD2Dup},
		luCase{expr: fmt.Sprintf("(%s).exclude(%s).count()", x, y), want: "[1]", note: citeD2Dup},
		luCase{expr: fmt.Sprintf("(%s).subsetOf(%s)", x, y), want: "[false]", note: citeD2Dup},
		luCase{expr: fmt.Sprintf("(%s).supersetOf(%s)", x, y), want: "[false]", note: citeD2Dup},
		luCase{expr: both + ".min()", want: "[]", note: citeD2Compare},
		luCase{expr: both + ".max()", want: "[]", note: citeD2Compare},
		luCase{expr: both + ".sort()", err: true, note: "sort() of quantities that cannot be ordered is an error, as 1 'cm' against 1 's'"},
		luCase{expr: fmt.Sprintf("(%s).comparable(%s)", x, y), want: "[false]", note: "plan 031 §5: comparable() is false for a pair that is not decided"},
	)
	return cs
}

// orderCases es lo que una cantidad en la misma escala, con o sin anotación
// final, responde por valor: cmp es el orden de x contra y.
func orderCases(x, y string, cmp int) []luCase {
	b := func(v bool) string { return fmt.Sprintf("[%v]", v) }
	n := func(eq, ne int) string {
		if cmp == 0 {
			return fmt.Sprintf("[%d]", eq)
		}
		return fmt.Sprintf("[%d]", ne)
	}
	const note = "plan 031 §7: the same scale, one trailing annotation removed, compares by value; the annotation carries no meaning (UCUM 2.1 §6)"
	return []luCase{
		{expr: fmt.Sprintf("(%s) = (%s)", x, y), want: b(cmp == 0), note: note},
		{expr: fmt.Sprintf("(%s) != (%s)", x, y), want: b(cmp != 0), note: note},
		{expr: fmt.Sprintf("(%s) < (%s)", x, y), want: b(cmp < 0), note: note},
		{expr: fmt.Sprintf("(%s) <= (%s)", x, y), want: b(cmp <= 0), note: note},
		{expr: fmt.Sprintf("(%s) > (%s)", x, y), want: b(cmp > 0), note: note},
		{expr: fmt.Sprintf("(%s) >= (%s)", x, y), want: b(cmp >= 0), note: note},
		{expr: fmt.Sprintf("(%s) ~ (%s)", x, y), want: b(cmp == 0), note: note},
		{expr: fmt.Sprintf("(%s) !~ (%s)", x, y), want: b(cmp != 0), note: note},
		{expr: fmt.Sprintf("((%s) | (%s)).count()", x, y), want: n(1, 2), note: note},
		{expr: fmt.Sprintf("(%s).combine(%s).distinct().count()", x, y), want: n(1, 2), note: note},
		{expr: fmt.Sprintf("(%s) in (%s)", x, y), want: b(cmp == 0), note: note},
		{expr: fmt.Sprintf("(%s) contains (%s)", y, x), want: b(cmp == 0), note: note},
		{expr: fmt.Sprintf("(%s).intersect(%s).count()", x, y), want: n(1, 0), note: note},
		{expr: fmt.Sprintf("(%s).exclude(%s).count()", x, y), want: n(0, 1), note: note},
		{expr: fmt.Sprintf("(%s).subsetOf(%s)", x, y), want: b(cmp == 0), note: note},
		{expr: fmt.Sprintf("(%s).supersetOf(%s)", x, y), want: b(cmp == 0), note: note},
		{expr: fmt.Sprintf("(%s).combine(%s).sort().count()", x, y), want: "[2]", note: note},
		{expr: fmt.Sprintf("(%s).comparable(%s)", x, y), want: "[true]", note: note},
	}
}

func runLuCases(t *testing.T, resource string, cases []luCase) {
	t.Helper()
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, c := range cases {
				got, err := evaluateMembership(mode.model, resource, c.expr)
				switch {
				case c.err && err == nil:
					t.Errorf("%s = %s, want an error (%s)", c.expr, got, c.note)
				case !c.err && err != nil:
					t.Errorf("%s: unexpected error %v (%s)", c.expr, err, c.note)
				case !c.err && got != c.want:
					t.Errorf("%s = %s, want %s (%s)", c.expr, got, c.want, c.note)
				}
			}
		})
	}
}

// d2Literals are pairs (x, y) of different scales where the library gives one
// of the conversions no rational form: pH, bel, decibel, neper, bel watt,
// the prism diopter and percent of slope, the homeopathic scales and the
// square-root unit. Each is tried in both directions.
var d2Literals = [][2]string{
	{"1 '[pH]'", "1 'mol/L'"},
	{"1 '[pH]'", "0.1 'mol/L'"},
	{"7 '[pH]'", "100 'nmol/L'"},
	{"1 'B'", "10 '1'"},
	{"10 'dB'", "1 'B'"},
	{"1 'Np'", "1 'B'"},
	{"20 'dB[V]'", "10 'V'"},
	{"1 'B[W]'", "10 'W'"},
	{"1 'B[W]'", "1 'B[kW]'"},
	{"1 '[p\\'diop]'", "1 '%[slope]'"},
	{"100 '%[slope]'", "45 'deg'"},
	{"1 '[p\\'diop]'", "0.5729 'deg'"},
	{"1 '[hp\\'_X]'", "1 '[hp\\'_C]'"},
	{"1 '[hp\\'_M]'", "1 '[hp\\'_Q]'"},
	{"1 '[m/s2/Hz^(1/2)]'", "1 'm2/s3'"},
	// Una anotación con otra llave dentro no es la anotación final del §7: B{x{y}
	// y B{x{z} no se reducen a la misma escala (code review 031, R2)
	{"1 'B{x{y}'", "1 'B{x{z}'"},
}

func TestLogUnitPairsAreUndecided(t *testing.T) {
	for _, p := range d2Literals {
		for _, dir := range [][2]string{{p[0], p[1]}, {p[1], p[0]}} {
			x, y := dir[0], dir[1]
			t.Run(x+" against "+y, func(t *testing.T) {
				runLuCases(t, luObsFixture, d2Cases(x, y))
			})
		}
	}
}

// El orden de la escala anotada: la misma escala con una anotación final se
// compara por valor en cada operador, en cada dirección.
func TestLogUnitSameScaleWithAnnotation(t *testing.T) {
	pairs := []struct {
		x, y string
		cmp  int
	}{
		{"1 '[pH]'", "1 '[pH]{x}'", 0},
		{"1 '[pH]{x}'", "1 '[pH]'", 0},
		{"1 '[pH]'", "2 '[pH]{x}'", -1},
		{"2 '[pH]{x}'", "1 '[pH]'", 1},
		{"1 'B'", "1 'B{y}'", 0},
		{"1 'B{y}'", "1 'B'", 0},
		{"1 'B'", "2 'B{y}'", -1},
		{"3 'B{y}'", "1 'B'", 1},
		{"1 'B[W]'", "1 'B[W]{y}'", 0},
		{"1 '[pH]{x}'", "1 '[pH]{y}'", 0},
		{"1 '[pH]'", "2 '[pH]'", -1},
		// La escala de raíz cuadrada con valores negativos: comparar por valor no
		// pasa por la conversión, que pierde el signo (code review 031, R1)
		{"-1 '[m/s2/Hz^(1/2)]'", "-1 '[m/s2/Hz^(1/2)]{x}'", 0},
		{"1 '[m/s2/Hz^(1/2)]'", "-1 '[m/s2/Hz^(1/2)]{x}'", 1},
		{"-1 '[m/s2/Hz^(1/2)]{x}'", "1 '[m/s2/Hz^(1/2)]'", -1},
		{"-2 '[pH]'", "-2 '[pH]{x}'", 0},
		{"-1 'B{y}'", "1 'B'", -1},
		{"2 'B'", "1 'B'", 1},
	}
	for _, p := range pairs {
		t.Run(p.x+" against "+p.y, func(t *testing.T) {
			runLuCases(t, luObsFixture, orderCases(p.x, p.y, p.cmp))
		})
	}
}

// Los Quantity de un recurso, en R4, R4B, R5 y sin modelo: code, unit, sin
// code, un system que no es UCUM, un comparator y un SimpleQuantity.
func TestLogUnitFHIRQuantities(t *testing.T) {
	undecided := []struct {
		name string
		x, y string
		res  string
	}{
		{"code", luLow(luPH), luLow(luMol), luObsFixture},
		{"unit", luLow(luPHUnit), luLow(luMolUnit), luObsFixture},
		{"code against unit", luLow(luPH), luLow(luMolUnit), luObsFixture},
		{"system that is not UCUM", luLow(luPHOtherSystem), luLow(luMol), luObsFixture},
		{"without a code or a unit", luLow(luBare), luLow(luBel), luObsFixture},
		{"comparator", luLow(luPHComparator), luLow(luMol), luObsFixture},
		{"SimpleQuantity", "Claim.item[0].quantity", "Claim.item[1].quantity", luClaimFixture},
	}
	for _, p := range undecided {
		for _, dir := range [][2]string{{p.x, p.y}, {p.y, p.x}} {
			t.Run(p.name+" "+dir[0]+" against "+dir[1], func(t *testing.T) {
				runLuCases(t, p.res, d2Cases(dir[0], dir[1]))
			})
		}
	}
	annotated := []struct {
		name string
		x, y string
		cmp  int
	}{
		{"pH annotated", luLow(luPH), luLow(luPHNote), 0},
		{"pH annotated, reversed", luLow(luPHNote), luLow(luPH), 0},
		{"pH annotated and larger", luLow(luPHNote), luLow(luPHTwo), -1},
		{"bel annotated", luLow(luBel), luLow(luBelNote), 0},
		{"bel annotated and larger", luLow(luBelNote), luLow(luBelTwo), -1},
		{"same unit, larger", luLow(luPHTwo), luLow(luPH), 1},
	}
	for _, p := range annotated {
		t.Run(p.name, func(t *testing.T) {
			runLuCases(t, luObsFixture, orderCases(p.x, p.y, p.cmp))
		})
	}
}

// Pruebas de control: lo que no es un par sin decidir responde como en main. Linear,
// affine (Cel, [degF], K), calendar, 1 year ~ 1 'a' en ambas direcciones, el
// desbordamiento contra B.
func TestLogUnitControlsAreUnchanged(t *testing.T) {
	const (
		citeLinear   = "FHIRPath 3.0.0 equals: quantities in compatible units compare after conversion"
		citeAffine   = "UCUM: 37 Cel is 310.15 K and 98.6 [degF]"
		citeCalendar = `FHIRPath 3.0.0 equivalent: "convert the UCUM value to the UCUM unit that matches the calendar unit"; equals leaves a calendar year and a UCUM year undecided`
	)
	cases := []luCase{
		{"(1 'm') = (100 'cm')", "[true]", false, citeLinear},
		{"(1 'm') < (200 'cm')", "[true]", false, citeLinear},
		{"(1 'm') ~ (100 'cm')", "[true]", false, citeLinear},
		{"((1 'm') | (100 'cm')).count()", "[1]", false, citeLinear},
		{"(1 'm').comparable(1 'cm')", "[true]", false, citeLinear},
		{"(1 'm').combine(1 'cm').sort().count()", "[2]", false, citeLinear},
		{"(1 'm') in (100 'cm')", "[true]", false, citeLinear},
		{"(1 'm').intersect(100 'cm').count()", "[1]", false, citeLinear},
		{"(37 'Cel') = (310.15 'K')", "[true]", false, citeAffine},
		{"(310.15 'K') = (37 'Cel')", "[true]", false, citeAffine},
		{"(100 'Cel') = (212 '[degF]')", "[true]", false, citeAffine},
		{"(0 'Cel') < (32.1 '[degF]')", "[true]", false, citeAffine},
		{"(0 'Cel') ~ (32 '[degF]')", "[true]", false, citeAffine},
		{"((37 'Cel') | (310.15 'K')).count()", "[1]", false, citeAffine},
		{"(37 'Cel').comparable(310.15 'K')", "[true]", false, citeAffine},
		{"(37 'Cel').combine(98.6 '[degF]').sort().count()", "[2]", false, citeAffine},
		{"(1 year) ~ (1 'a')", "[true]", false, citeCalendar},
		{"(1 'a') ~ (1 year)", "[true]", false, citeCalendar},
		{"(1 year) = (1 'a')", "[]", false, citeCalendar},
		{"(1 'a') = (1 year)", "[]", false, citeCalendar},
		{"(1 day) = (24 hours)", "[true]", false, "FHIRPath 3.0.0: calendar durations convert within the calendar"},
		{"(1 week) = (7 days)", "[true]", false, "FHIRPath 3.0.0: calendar durations convert within the calendar"},
		{"(1 year) ~ (12 months)", "[true]", false, "FHIRPath 3.0.0: calendar durations convert within the calendar"},
		{"(1 'cm') = (1 's')", "[]", false, "different dimensions are undecided"},
		{"(1 '[pH]') = (2 '[pH]')", "[false]", false, "the same unit compares by value"},
		{"(1 '[pH]') < (2 '[pH]')", "[true]", false, "the same unit compares by value"},
		{"((1 '[pH]') + (1 '[pH]')) = (2 '[pH]')", "[true]", false, "plan 031 §5: arithmetic in the same unit is unchanged"},
		{"(1 '[pH]').toQuantity('mol/L').count()", "[1]", false, "plan 031 §5: toQuantity() keeps converting"},
		{"(1 'B') = (1 'B')", "[true]", false, "the same unit compares by value"},
		{"(1 'B') ~ (1 'B')", "[true]", false, "the same unit compares by value"},
	}
	runLuCases(t, luObsFixture, cases)
}

// El desbordamiento contra B: un número contra una cantidad más allá de la
// cota (#232) se clasifica por Comparable (la dimensión), no por Decidable. B
// no tiene dimensión, como un número: la pareja es desconocida, como en main;
// contra m, de otra dimensión, es falsa, como 2 = 2 'mg'.
func TestLogUnitOverflowAgainstBel(t *testing.T) {
	const res = `{"resourceType":"Observation","status":"final","code":{"text":"c"},"referenceRange":[` +
		`{"low":{"value":1e1000,"system":"` + luSystem + `","code":"B"}},` +
		`{"low":{"value":1e1000,"system":"` + luSystem + `","code":"m"}}]}`
	const cite = "plan 031 §7 control: an overflowing quantity against a number is unknown in its dimension, #232"
	cases := []luCase{
		{"Observation.referenceRange[0].low = 2", "[]", false, cite},
		{"2 = Observation.referenceRange[0].low", "[]", false, cite},
		{"Observation.referenceRange[0].low != 2", "[]", false, cite},
		{"Observation.referenceRange[1].low = 2", "[false]", false, "another dimension is unequal, #232"},
		{"2 = Observation.referenceRange[1].low", "[false]", false, "another dimension is unequal, #232"},
	}
	runLuCases(t, res, cases)
}

// Colecciones: con 2 elementos, y con 40 (el índice de igualdad entra desde
// 32). Las escalas sin clave no se mezclan con nada, y las pruebas lineales
// de control siguen uniéndose.
func TestLogUnitCollections(t *testing.T) {
	list := func(unit string, scale int) string {
		items := make([]string, 20)
		for i := range items {
			items[i] = fmt.Sprintf("%d '%s'", (i+1)*scale, unit)
		}
		return "(" + strings.Join(items, " | ") + ")"
	}
	ph, mol := list("[pH]", 1), list("mol/L", 1)
	m, cm := list("m", 1), list("cm", 100)
	cases := []luCase{
		{"(" + ph + " | " + mol + ").count()", "[40]", false, citeD2Dup},
		{ph + ".combine(" + mol + ").distinct().count()", "[40]", false, citeD2Dup},
		{ph + ".intersect(" + mol + ").count()", "[0]", false, citeD2Dup},
		{ph + ".exclude(" + mol + ").count()", "[20]", false, citeD2Dup},
		{ph + ".subsetOf(" + mol + ")", "[false]", false, citeD2Dup},
		{ph + ".supersetOf(" + mol + ")", "[false]", false, citeD2Dup},
		{"(1 '[pH]') in (" + ph + " | " + mol + ")", "[true]", false, citeD2Dup},
		{"(" + ph + " | " + mol + ") contains (1 'mol/L')", "[true]", false, citeD2Dup},
		{"(20 '[pH]') in " + mol, "[false]", false, citeD2Dup},
		{ph + ".combine(" + mol + ").isDistinct()", "[true]", false, citeD2Dup},
		{ph + ".combine(" + mol + ").sort()", "", true, "sort() of quantities that cannot be ordered is an error"},
		{ph + ".combine(" + mol + ").min()", "[]", false, citeD2Compare},
		{"(" + m + " | " + cm + ").count()", "[20]", false, "control: linear quantities are merged, FHIRPath 3.0.0 |"},
		{m + ".intersect(" + cm + ").count()", "[20]", false, "control: linear quantities intersect"},
		{m + ".exclude(" + cm + ").count()", "[0]", false, "control: linear quantities exclude"},
	}
	runLuCases(t, luObsFixture, cases)
}

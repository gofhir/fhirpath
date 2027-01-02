package conformance

import "testing"

// Plan 053: the unit of a Quantity product or quotient (FHIR-58137,
// HL7/FHIRPath#32, "Quantity multiplication and division").
const (
	citeUnitsExample = "FHIRPath, Quantity multiplication and division, example"
	citeUnitsRule    = "FHIRPath, Quantity multiplication and division, rules 1 to 3; plan 053"
	// Not the text: our decision on an operand in '1' beside a unit
	// commensurable with it, CONFORMANCE.md
	citeUnitsD1 = "plan 053, D1 (a): an operand in '1' is a number that scales"
)

const tooLargeUnit = "[pi]1000.[pi]1000.[pi]1000/[pi]1000/[pi]1000/[pi]1000"

func unitCases(note string, rows [][2]string) []luCase {
	cases := make([]luCase, len(rows))
	for i, row := range rows {
		cases[i] = luCase{expr: row[0], want: row[1], note: note}
	}
	return cases
}

func TestQuantityProductUnitsOfTheTextsExamples(t *testing.T) {
	runLuCases(t, luObsFixture, unitCases(citeUnitsExample, [][2]string{
		{"12 'cm' * 3 'cm'", "[36 'cm2']"},
		{"3 'cm' * 12 'cm2'", "[36 'cm3']"},
		{"10 'm/s' * 10 's'", "[100 'm']"},
		{"3 * 2 'cm'", "[6 'cm']"},
		{"42 * 1 'm'", "[42 'm']"},
		{"2 'cm' * 2", "[4 'cm']"},
		{"12 day * 45 'm'", "[]"},
		{"2 'm' * 3 'cm'", "[600 'cm2']"},
		{"1 '/m' * 1 '/cm'", "[100 '/m2']"},
		{"1 '/cm' * 1 '/m'", "[100 '/m2']"},
		{"1 'km/g' * 1 'm/mg'", "[1 'km2/g2']"},
		{"1 'm/mg' * 1 'km/g'", "[1 'm2/mg2']"},
		{"12 'cm2' / 3 'cm'", "[4 'cm']"},
		{"120 'm' / 60 's'", "[2 'm/s']"},
		{"60 / 1 's'", "[60 '/s']"},
		{"60 's' / 2", "[30 's']"},
		{"5 'mg' / 1 'd'", "[5 'mg/d']"},
		{"4 'm' / 2 'cm'", "[200 '1']"},
		{"1 '/m' / 1 '/cm'", "[0.01 '1']"},
		{"1 '/cm' / 1 '/m'", "[100 '1']"},
		{"1 'km/g' / 1 'm/mg'", "[1 '1']"},
		{"1 'm/mg' / 1 'km/g'", "[1 '1']"},
	}))
}

func TestQuantityProductUnitsByTheRules(t *testing.T) {
	runLuCases(t, luObsFixture, unitCases(citeUnitsRule, [][2]string{
		// Not commensurable as a whole: nothing is converted, mL and L stay apart
		{"10 'mg/mL' * 5 'L'", "[50 'mg.L/mL']"},
		{"1000 '[IU]' / 10 'mL'", "[100 '[IU]/mL']"},
		// 1 kcal is 4.184 kJ: 29.288 / 3, to 16 places
		{"7 'kcal' / 3 'kJ'", "[9.7626666666666667 '1']"},
		// Negative and zero values
		{"-2 'm' * 3 'cm'", "[-600 'cm2']"},
		{"0 'cm' * 3 'm'", "[0 'cm2']"},
		{"0 'mg' / 1 'g'", "[0 '1']"},
		{"-4 'm' / 2 'cm'", "[-200 '1']"},
		// A tie keeps the left unit, in both orders
		{"1 'L' * 1 'dm3'", "[1 'L2']"},
		{"1 'dm3' * 1 'L'", "[1 'dm6']"},
		// An arbitrary unit is commensurable with no other (UCUM §24), [iU]
		// with [IU] neither: composed as written
		{"2 '[IU]' * 3 '[iU]'", "[6 '[IU].[iU]']"},
		{"3 '[iU]' * 2 '[IU]'", "[6 '[iU].[IU]']"},
		{"6 '[IU]' / 2 '[iU]'", "[3 '[IU]/[iU]']"},
		{"1 'mg/kg' / 1 'd'", "[1 'mg/(kg.d)']"},
		// mol is a number in UCUM, 6.02214076E23, so it is commensurable with %,
		// and % is the finer: 2 mol is 2 x 6.02214076E25 %
		{"50 '%' * 2 'mol'", "[6022140760000000000000000000 '%2']"},
		{"2 'mol' * 50 '%'", "[6022140760000000000000000000 '%2']"},
		{"2 'mol' / 1 '%'", "[120442815200000000000000000 '1']"},
		// rad has a dimension of its own in UCUM
		{"2 'rad' * 3 '%'", "[6 'rad.%']"},
		{"2 'rad' / 4 '%'", "[0.5 'rad/%']"},
		// Annotations do not survive (plan 053, §4)
		{"10 '{score}' / 2 'h'", "[5 '/h']"},
		{"2 'mg{a}' * 3 'g{b}'", "[6000 'mg2']"},
		// Where no atom is left, a number of the unit goes into the value
		{"1 '2.m' * 1 '/m'", "[2 '1']"},
		{"1 '2.m' / 1 'm'", "[2 '1']"},
		{"1 'm' / 1 '100.m'", "[0.01 '1']"},
		{"1 '100.m' / 1 'm'", "[100 '1']"},
		{"1 '100.m' * 1 '/m'", "[100 '1']"},
		{"1 'm' * 1 '/(100.m)'", "[0.01 '1']"},
		// '/100.m' is a hundredth of a meter, the solidus taking only the 100: it
		// is the finer, and atoms are left with their number
		{"1 'm' * 1 '/100.m'", "[100 'm2/10000']"},
		// An exponent over UCUM's limit only in a canonical form is no obstacle
		{"2 'm1000.m1000' * 3 '/m1000'", "[6 'm1000']"},
	}))
}

func TestQuantityProductUnitsThatDoNotCombine(t *testing.T) {
	runLuCases(t, luObsFixture, unitCases(citeUnitsRule, [][2]string{
		// A special atom anywhere, looked at before a tie could replace it
		{"1 'K/min' / 1 'Cel/min'", "[]"},
		{"1 'Cel/min' / 1 'K/min'", "[]"},
		{"6 'Cel/min' * 2 'min'", "[]"},
		{"1 'K' * 1 'Cel'", "[]"},
		{"1 'Cel' * 1 'K'", "[]"},
		{"2 '1' / 3 'Cel'", "[]"},
		// A calendar unit beside any unit but through the '1' that scales
		{"2 '1' / 1 year", "[]"},
		{"2 'm' * 1 year", "[]"},
		// m1001 is past the largest exponent
		{"1 'm999' * 1 'm2'", "[]"},
		// KNOWN LOSS (UC-3): 10^24 '1' by rule 2, but gofhir/ucum reads back the
		// unit it composes, and a number in it that int does not hold does not read
		{"1 '1000000.1000000' * 1 '1000000.1000000'", "[]"},
		// A unit too large to expand (its pi's cancel, and the bound on its size
		// is a sum over its symbols), beside another and divided by itself
		{"1 '" + tooLargeUnit + "' / 1 'm'", "[]"},
		{"1 'm' * 1 '" + tooLargeUnit + "'", "[]"},
		{"1 '" + tooLargeUnit + "' / 1 '" + tooLargeUnit + "'", "[]"},
		{"2 'foo' * 1 'm'", "[]"},
		{"2 'm' / 3 'foo'", "[]"},
		{"2 'm' / 0 'cm'", "[]"},
	}))
}

func TestQuantityProductUnitsWithAnOperandInOne(t *testing.T) {
	runLuCases(t, luObsFixture, unitCases(citeUnitsD1, [][2]string{
		{"2 * 50 '%'", "[100 '%']"},
		{"50 '%' * 2", "[100 '%']"},
		{"50 '%' / 2", "[25 '%']"},
		{"2 '1' * 50 '%'", "[100 '%']"},
		{"50 '%' * 2 '1'", "[100 '%']"},
		{"50 '%' / 2 '1'", "[25 '%']"},
		{"1 / 4 'mmol'", "[0.25 '/mmol']"},
		{"2 '1' / 4 'mol'", "[0.5 '/mol']"},
		{"2 'mol' * 3 '1'", "[6 'mol']"},
		{"1 / 50 '%'", "[0.02 '/%']"},
		{"2 '1' * 1 year", "[2 year]"},
		{"1 year / 1 '1'", "[1 year]"},
		{"2 '1' * 3 'Cel'", "[6 'Cel']"},
		{"6 'Cel' / 2 '1'", "[3 'Cel']"},
		// As written, not reduced
		{"6 'm.s/s' / 2", "[3 'm.s/s']"},
	}))
}

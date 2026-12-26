package conformance

import (
	"bytes"
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/funcs"
	"github.com/gofhir/fhirpath/types"
)

// Plan 041 (FP-12, FP-15): los lugares de un decimal calculado. Ni 2.0.0 ni
// 3.0.0 dicen la escala de un valor calculado; el plan decide (H1-H4) y los
// esperados salen de esas reglas y de los lugares escritos de cada operando,
// nunca de una corrida del motor:
//   - H1: un Decimal calculado se escribe con la escala que lleva, como el valor
//     de un Quantity (039): suma = escala mayor, multiplicación = suma de escalas;
//   - H2: un cociente que termina es exacto, a la escala preferida de la
//     aritmética decimal general (scale(a) - scale(b), con piso 0), subida a los
//     lugares mínimos que lo contienen: política del motor, el texto calla;
//   - H3: un cociente que no termina se redondea a 16 lugares (DivisionPlaces),
//     empates lejos del cero; el ejemplo 1.2 / 1.8 = 0.67 // false de 3.0.0 lo
//     fija contra el validador, que contesta true;
//   - H4: cada función tiene su escala dicha en el plan (§4a).

const computedPatient = `{"resourceType":"Patient"}`

// dec escribe un Decimal tipado como lo imprime typedItems.
func dec(text string) string { return "[Decimal " + text + "]" }

// qty escribe un Quantity tipado.
func qty(text string) string { return "[Quantity " + text + "]" }

// integer escribe un Integer tipado.
func integer(n int) string { return fmt.Sprintf("[Integer %d]", n) }

type placesRow struct {
	rule string // la regla o la cita que da el esperado
	doc  string
	expr string
	want string
}

// valueRows arma las tres lecturas de un valor calculado: su tipo y texto, su
// toString() y su precision(). precision es -1 para un Quantity, que no la tiene.
func valueRows(rule, doc, expr, text string, precision int) []placesRow {
	kind, render := "Decimal", dec(text)
	rows := []placesRow{{rule, doc, expr, render}}
	if strings.Contains(text, "'") {
		kind, render = "Quantity", qty(text)
		rows[0].want = render
	}
	rows = append(rows, placesRow{rule + ", toString()", doc, "(" + expr + ").toString()", str(text)})
	if kind == "Quantity" {
		rows = append(rows, placesRow{rule + ", precision() of a Quantity", doc, "(" + expr + ").precision()", "[]"})
	} else {
		rows = append(rows, placesRow{rule + ", precision()", doc, "(" + expr + ").precision()", integer(precision)})
	}
	return rows
}

// twoDecimalsDoc pone dos decimales de un recurso, el uno tras el otro.
func twoDecimalsDoc(a, b string) string {
	return fmt.Sprintf(`{"resourceType":"Patient","extension":[{"url":"http://example.org/a","valueDecimal":%s},{"url":"http://example.org/b","valueDecimal":%s}]}`, a, b)
}

// quantityDoc pone cantidades en gramos donde un recurso las guarda, en los
// elementos de component de una Observation.
func quantityDoc(values ...string) string {
	components := make([]string, len(values))
	for i, v := range values {
		components[i] = fmt.Sprintf(`{"code":{"text":"c"},"valueQuantity":{"value":%s,"unit":"g","system":"http://unitsofmeasure.org","code":"g"}}`, v)
	}
	return `{"resourceType":"Observation","status":"final","code":{"text":"c"},"component":[` + strings.Join(components, ",") + `]}`
}

// placesRows son las filas de T1.
func placesRows() []placesRow {
	var rows []placesRow
	add := func(more ...placesRow) { rows = append(rows, more...) }

	// H1: suma, resta y multiplicación a la escala que llevan
	for _, c := range []struct {
		rule, expr, text string
		precision        int
	}{
		{"H1 product: scales add (2+0)", "1.50 * 2", "3.00", 2},
		{"H1 product", "2 * 1.50", "3.00", 2},
		{"H1 sum: larger scale", "1.0 + 2.00", "3.00", 2},
		{"H1 difference: zero keeps its places", "0.00 - 0.00", "0.00", 2},
		{"H1 negation of a computed zero (040 pin migrates)", "-(0.00 - 0.00)", "0.00", 2},
		{"H1 product: scales add (1+1)", "1.0 * 1.0", "1.00", 2},
		{"H1 product: scales add (1+1)", "1.5 * 2.0", "3.00", 2},
		{"H1 product", "0.5 * 0.5", "0.25", 2},
		{"H1 product by an Integer", "3 * 1.0", "3.0", 1},
		{"H1 product by an Integer", "100 * 1.5", "150.0", 1},
		{"H1 sum", "0.1 + 0.2", "0.3", 1},
		{"H1 difference", "2.5 - 0.5", "2.0", 1},
		{"H1 difference", "10.0 - 0.25", "9.75", 2},
		{"H1 sum of the same scale", "1.25 + 1.75", "3.00", 2},
		{"H1 negative product", "-1.50 * 2", "-3.00", 2},
		{"H1 sum with an Integer", "1.5 + 1", "2.5", 1},
		{"H1 difference to zero", "1.5 - 1.5", "0.0", 1},
		{"H1 the scale is 0 for Integers", "2 * 3.0 * 0.5", "3.00", 2},
	} {
		add(valueRows(c.rule, computedPatient, c.expr, c.text, c.precision)...)
	}
	// una escritura con signo y la reescritura de un valor escrito no cambian (H1)
	add(
		placesRow{"H1 a written value keeps its text", computedPatient, "1.50", dec("1.50")},
		placesRow{"H1 a written value keeps its text", computedPatient, "(1.50).toString()", str("1.50")},
		placesRow{"H1 a written value keeps its text", computedPatient, "(-1.50).toString()", str("-1.50")},
	)
	// H1 sobre el Quantity: ya escribía su escala
	for _, c := range []struct{ rule, expr, text string }{
		{"H1 Quantity product keeps the scale", "1.50 'mg' * 2", "3.00 'mg'"},
		{"H1 Quantity sum keeps the larger scale", "1.0 'mg' + 2.00 'mg'", "3.00 'mg'"},
	} {
		add(valueRows(c.rule, computedPatient, c.expr, c.text, -1)...)
	}

	// H2: un cociente que termina, exacto, a la escala preferida scale(a)-scale(b)
	for _, c := range []struct {
		rule, expr, text string
		precision        int
	}{
		{"H2 pref scale 2, places 2", "1.0 / 4", "0.25", 2},
		{"H2 pref scale 1 holds 1", "2.0 / 2", "1.0", 1},
		{"H2 pref scale 0", "4 / 2", "2", 0},
		{"H2 exact 1 place", "2 / 4", "0.5", 1},
		{"H2 exact 1 place", "10 / 4", "2.5", 1},
		{"H2 pref scale 2, places 2", "1.50 / 2", "0.75", 2},
		{"H2 denominator-dominant: pref floors at 0", "2 / 2.00", "1", 0},
		{"H2 denominator-dominant", "100 / 8.00", "12.5", 1},
		{"H2 denominator-dominant", "1 / 0.50", "2", 0},
		{"H2 pref scale 3 over 2 places", "1.000 / 4", "0.250", 3},
		{"H2 pref scale 1 holds 1", "3.0 / 2", "1.5", 1},
		{"H2 pref scale 2 holds 0", "6.00 / 3", "2.00", 2},
		{"H2 zero dividend", "0 / 5", "0", 0},
		{"H2 zero dividend keeps the scale", "0.00 / 5", "0.00", 2},
		{"H2 negative dividend", "-1 / 4", "-0.25", 2},
		{"H2 negative divisor", "1 / -4", "-0.25", 2},
		{"H2 both negative", "-4 / -2", "2", 0},
		{"H2 past 16 places: exact (2^-17, 17 places)", "1 / 131072", "0.00000762939453125", 17},
		{"H2 past 16 places: exact (2^-40, 40 places)", "1 / 1099511627776", "0.0000000000009094947017729282379150390625", 40},
		{"H2 an Integer quotient over a larger Integer", "1 / 8", "0.125", 3},
		{"H2 five-only denominator", "1 / 5", "0.2", 1},
		{"H2 five-only denominator", "3 / 125", "0.024", 3},
		{"H2 pref scale 3, quotient 0.15 has 2", "0.150 / 1", "0.150", 3},
		{"H2 denominator-dominant, an Integer dividend", "20 / 2.00", "10", 0},
		{"H2 an Integer result of Decimals", "7.5 / 2.5", "3", 0},
		{"H2 quotient 3, then H1 product by 1.0", "7.5 / 2.5 * 1.0", "3.0", 1},
	} {
		add(valueRows(c.rule, computedPatient, c.expr, c.text, c.precision)...)
	}

	// H3: un cociente que no termina, a 16 lugares, empates lejos del cero
	for _, c := range []struct{ rule, expr, text string }{
		{"H3 recurring, 16 places", "1 / 3", "0.3333333333333333"},
		{"H3 recurring, rounded up", "2 / 3", "0.6666666666666667"},
		{"H3 recurring over a Decimal operand", "1.0 / 3", "0.3333333333333333"},
		{"H3 3.0.0 Equals example 1.2 / 1.8", "1.2 / 1.8", "0.6666666666666667"},
		{"H3 whole part kept", "10 / 3", "3.3333333333333333"},
		{"H3 whole part kept, rounded up", "5 / 3", "1.6666666666666667"},
		{"H3 rounded up at the 16th place", "1 / 7", "0.1428571428571429"},
		{"H3 negative", "-1 / 3", "-0.3333333333333333"},
		{"H3 more places in the operand than 16", "1.00000000000000000 / 3", "0.3333333333333333"},
	} {
		add(valueRows(c.rule, computedPatient, c.expr, c.text, 16)...)
	}
	add(
		placesRow{"3.0.0 Equals: 1.2 / 1.8 = 0.67 // false", computedPatient, "1.2 / 1.8 = 0.67", "[Boolean false]"},
		placesRow{"3.0.0 Equivalent: 1.2 / 1.8 ~ 0.67", computedPatient, "1.2 / 1.8 ~ 0.67", "[Boolean true]"},
		placesRow{"2.0.0 example 4 / 2 // 2", computedPatient, "4 / 2 = 2", "[Boolean true]"},
		placesRow{"2.0.0 example 2 / 4 // 0.5", computedPatient, "2 / 4 = 0.5", "[Boolean true]"},
		placesRow{"value equality ignores the places", computedPatient, "(2.0 / 2) = 1", "[Boolean true]"},
		placesRow{"value equality ignores the places", computedPatient, "(1.50 * 2) = 3", "[Boolean true]"},
		placesRow{"value equivalence ignores the places", computedPatient, "(1.50 * 2) ~ 3", "[Boolean true]"},
		placesRow{"value equality ignores the places", computedPatient, "(1.50 * 2) = 3.0", "[Boolean true]"},
		placesRow{"the union treats 3.00 and 3 as one", computedPatient, "((1.50 * 2) | 3).count()", integer(1)},
		placesRow{"distinct treats 3.00 and 3 as one", computedPatient, "((1.50 * 2).combine(3)).distinct().count()", integer(1)},
		// un cociente exacto por su divisor da de nuevo el dividendo
		placesRow{"q * b = a for a terminating quotient", computedPatient, "((1 / 131072) * 131072) = 1", "[Boolean true]"},
		placesRow{"q * b = a for a terminating quotient", computedPatient, "((1 / 1099511627776) * 1099511627776) = 1", "[Boolean true]"},
		placesRow{"q * b = a", computedPatient, "((1.0 / 4) * 4) = 1", "[Boolean true]"},
		// el 10^-8 de 3.0.0 es una capacidad, no una escritura
		placesRow{"3.0.0 Decimal step 10^-8 holds", computedPatient, "(1 / 3) > 0.33333333", "[Boolean true]"},
	)

	// los límites siguen los lugares del cociente: x ± medio lugar, por valor
	for _, c := range []struct{ rule, expr, low, high string }{
		{"boundaries of 0.25 (2 places)", "1.0 / 4", "0.245", "0.255"},
		{"boundaries of 1.0 (1 place)", "2.0 / 2", "0.95", "1.05"},
		{"boundaries of 2 (0 places)", "4 / 2", "1.5", "2.5"},
		{"boundaries of 0.5 (1 place)", "2 / 4", "0.45", "0.55"},
		{"boundaries of 2.5 (1 place)", "10 / 4", "2.45", "2.55"},
		{"boundaries of 0.75 (2 places)", "1.50 / 2", "0.745", "0.755"},
		{"boundaries of 3.00 (2 places)", "1.50 * 2", "2.995", "3.005"},
		{"boundaries of 0.00 (2 places)", "0.00 - 0.00", "-0.005", "0.005"},
		{"boundaries of 1 (0 places)", "2 / 2.00", "0.5", "1.5"},
	} {
		add(
			placesRow{c.rule + ", low", computedPatient, "(" + c.expr + ").lowBoundary() = " + c.low, "[Boolean true]"},
			placesRow{c.rule + ", high", computedPatient, "(" + c.expr + ").highBoundary() = " + c.high, "[Boolean true]"},
		)
	}
	add(
		placesRow{"3.0.0 lowBoundary example text", computedPatient, "(1.50 * 2).lowBoundary().toString()", str("2.99500000")},
		placesRow{"3.0.0 lowBoundary example text", computedPatient, "(1.50 * 2).highBoundary().toString()", str("3.00500000")},
	)

	// H2/H3 sobre un Quantity dividido por un número: se aplica a su valor
	for _, c := range []struct{ rule, expr, text string }{
		{"FP-12 H2 on the Quantity value (pref 1)", "2.0 'mg' / 2", "1.0 'mg'"},
		{"H2 on the Quantity value", "1.50 'mg' / 2", "0.75 'mg'"},
		{"H2 on the Quantity value (pref 0)", "4 'mg' / 2", "2 'mg'"},
		{"H2 on the Quantity value (pref 2)", "6.00 'mg' / 3", "2.00 'mg'"},
		{"H2 denominator-dominant on the Quantity", "2.0 'mg' / 2.00", "1 'mg'"},
		{"H2 past 16 places on the Quantity", "1 'mg' / 131072", "0.00000762939453125 'mg'"},
		{"H2 divisor '1'", "2.0 'mg' / 2 '1'", "1.0 'mg'"},
		{"H3 on the Quantity value", "1 'mg' / 3", "0.3333333333333333 'mg'"},
		{"H3 on the Quantity value", "1.0 'mg' / 3", "0.3333333333333333 'mg'"},
		{"H2 Quantity negative", "-1 'mg' / 4", "-0.25 'mg'"},
		{"H2 Quantity by a negative divisor", "2.0 'mg' / -2", "-1.0 'mg'"},
		{"H2 Quantity, both negative", "-2.0 'mg' / -2", "1.0 'mg'"},
		{"H3 Quantity by a negative divisor", "1 'mg' / -3", "-0.3333333333333333 'mg'"},
		{"H2 Quantity by a negative divisor, places", "1.50 'mg' / -2", "-0.75 'mg'"},
	} {
		add(valueRows(c.rule, computedPatient, c.expr, c.text, -1)...)
	}

	// los límites de un Quantity cociente siguen sus lugares (FP-12): 1.0 'mg' lleva
	// un lugar, así que su límite es medio lugar de ahí, 0.95 y 1.05, y no 0.5 y 1.5
	// de un valor que perdió su cero
	add(
		placesRow{"FP-12 lowBoundary of a Quantity quotient, 1 place", computedPatient, "(2.0 'mg' / 2).lowBoundary().toString()", str("0.95000000 'mg'")},
		placesRow{"FP-12 highBoundary of a Quantity quotient, 1 place", computedPatient, "(2.0 'mg' / 2).highBoundary().toString()", str("1.05000000 'mg'")},
		placesRow{"FP-12 lowBoundary of a Quantity quotient, 2 places", computedPatient, "(1.50 'mg' / 2).lowBoundary().toString()", str("0.74500000 'mg'")},
		placesRow{"FP-12 highBoundary of a Quantity quotient, 2 places", computedPatient, "(1.50 'mg' / 2).highBoundary().toString()", str("0.75500000 'mg'")},
		placesRow{"FP-12 lowBoundary of a Quantity quotient by a negative divisor", computedPatient, "(2.0 'mg' / -2).lowBoundary().toString()", str("-1.05000000 'mg'")},
	)

	// decimales de un recurso: los lugares son los escritos, con exponente o sin él
	// (1.50e-1 tiene 3 lugares, 1.5e2 ninguno: el piso de H2)
	for _, c := range []struct {
		rule, written, expr, text string
		precision                 int
	}{
		{"H1 product keeps the 3 places of 1.50e-1", "1.50e-1", held + " * 2", "0.300", 3},
		{"H1 sum keeps the 3 places of 1.50e-1", "1.50e-1", held + " + 0", "0.150", 3},
		{"H2 pref scale 3 of 1.50e-1", "1.50e-1", held + " / 1", "0.150", 3},
		{"H2 pref scale 3 of 1.50e-1, quotient 0.075", "1.50e-1", held + " / 2", "0.075", 3},
		{"H2 pref scale 3 of 1.50e-1, quotient 0.0375", "1.50e-1", held + " / 4", "0.0375", 4},
		{"H1 1.5e2 is 150, no places", "1.5e2", held + " * 2", "300", 0},
		{"H1 1.5e2 is 150, no places", "1.5e2", held + " + 0", "150", 0},
		{"H2 1.5e2 is 150, no places", "1.5e2", held + " / 1", "150", 0},
		{"H2 1.5e2 / 4", "1.5e2", held + " / 4", "37.5", 1},
		{"H2 1.5e2 / 0.50 floors at 0", "1.5e2", held + " / 0.50", "300", 0},
		{"H2 adaptation: a divisor's exponent is no scale, 1.00 / 1e1 is 0.10 (GDA 0.100)", "1e1", "1.00 / " + held, "0.10", 2},
		{"H2 adaptation: 1.0 / 1e1 is 0.1", "1e1", "1.0 / " + held, "0.1", 1},
		{"H3 1.5e2 / 7 recurring", "1.5e2", held + " / 7", "21.4285714285714286", 16},
		{"H1 written 12.50 keeps its places", "12.50", held + " + 0", "12.50", 2},
		{"H2 written 12.50 / 5", "12.50", held + " / 5", "2.50", 2},
		{"H2 written 12.50 / 4: 3.125 has 3 places", "12.50", held + " / 4", "3.125", 3},
	} {
		add(valueRows(c.rule, expDoc(c.written), c.expr, c.text, c.precision)...)
	}

	// un cero tomado al borde del rango al leerse (ReadDecimal): lleva 1000 lugares
	clamped := "0." + zeros(1001)
	add(
		placesRow{"ReadDecimal clamps a zero to 1000 places: H1 product", expDoc(clamped), "(" + held + " * 1).precision()", integer(1000)},
		placesRow{"ReadDecimal clamps a zero to 1000 places: H1 sum", expDoc(clamped), "(" + held + " + 1).toString()", str("1." + zeros(1000))},
		placesRow{"ReadDecimal clamps a zero to 1000 places: H2 quotient", expDoc(clamped), "(" + held + " / 5).toString()", str("0." + zeros(1000))},
	)

	// C1: operandos con exponente, solo de un recurso; la razón de los coeficientes
	// (1 / 2^1001) no sirve para saber si el cociente termina: 1e1 / 2^1001 es
	// exacto a 1000 lugares (10 / 2^1001 = 5 / 2^1000 = 5^1001 / 10^1000)
	pow := new(big.Int).Lsh(big.NewInt(1), 1001).String()
	exact := twoDecimalsDoc("1e1", pow)
	a, b := "Patient.extension[0].value", "Patient.extension[1].value"
	add(
		placesRow{"C1 1e1 / 2^1001 is exact at 1000 places", exact, "(" + a + " / " + b + ").precision()", integer(1000)},
		placesRow{"C1 q * b = a (1e1 = 10)", exact, "((" + a + " / " + b + ") * " + b + ") = 10", "[Boolean true]"},
		placesRow{"C1 the quotient is no zero", exact, "(" + a + " / " + b + ") > 0", "[Boolean true]"},
		placesRow{"C1 1 / 2^1001 needs 1001 places, past the bound: 16 places", twoDecimalsDoc("1", pow), "(" + a + " / " + b + ").precision()", integer(16)},
		placesRow{"C1 1 / 2^1001 past the bound is numerically 0", twoDecimalsDoc("1", pow), "(" + a + " / " + b + ") = 0", "[Boolean true]"},
		// la cota se revisa antes de expandir el cociente: 1 / 2^3000 necesita 3000 lugares
		placesRow{"H2 the bound is checked before expanding: 1 / 2^3000 is 16 places", twoDecimalsDoc("1", new(big.Int).Lsh(big.NewInt(1), 3000).String()), "(" + a + " / " + b + ").precision()", integer(16)},
		// H5b: el desborde por abajo es 0 y no vacío (REQ-MATH-049): solo el valor
		placesRow{"H5b underflow answers 0 today, asserted numerically", expDoc("1e-1000"), "(" + held + " / 10) = 0", "[Boolean true]"},
		placesRow{"H5b round(-1) is not an error today", computedPatient, "(15.round(-1)) = 20", "[Boolean true]"},
	)

	// con signo y ceros: cero por un resultado no cero
	add(
		placesRow{"H2 negative zero dividend has no sign", computedPatient, "((-0.00) / 5).toString()", str("0.00")},
		placesRow{"H2 a divisor of zero is empty", computedPatient, "1.0 / 0", "[]"},
		placesRow{"H2 a divisor of zero is empty", computedPatient, "1.0 / 0.00", "[]"},
	)
	return rows
}

// T1: cada fila, en R4, R4B y R5.
func TestTheScaleOfAComputedDecimal(t *testing.T) {
	for _, row := range placesRows() {
		for _, v := range versionModels {
			result, err := fhirpath.MustCompile(row.expr).EvaluateWithOptions([]byte(row.doc), fhirpath.WithModel(v.model))
			if err != nil {
				t.Errorf("%s: %s [%s]: %v", v.name, row.expr, row.rule, err)
				continue
			}
			if got := typedItems(result); got != row.want {
				t.Errorf("%s: %s [%s] = %.120s, want %.120s", v.name, row.expr, row.rule, got, row.want)
			}
		}
	}
}

// T1, API: raíces y variables que un programa construye. El cociente de dos
// Decimal escritos por el programa sigue H2; la multiplicación, H1.
func TestTheScaleOfAComputedDecimalOverRootsAndVariables(t *testing.T) {
	one50 := types.MustDecimal("1.50")
	two := types.MustDecimal("2")
	zero := types.MustDecimal("0.00")
	for _, c := range []struct {
		rule, expr, want string
		root             types.Value
		variable         types.Value
	}{
		{"H1 product over a root", "$this * 2", dec("3.00"), one50, nil},
		{"H2 quotient over a root", "$this / 2", dec("0.75"), one50, nil},
		{"H2 quotient over a root, pref 0", "$this / 2", dec("2"), two.Multiply(two), nil},
		{"H1 difference of a zero root", "$this - 0.00", dec("0.00"), zero, nil},
		{"H1 product over a variable", "%x * 2", dec("3.00"), nil, one50},
		{"H2 quotient over a variable", "%x / 2", dec("0.75"), nil, one50},
		{"H2 quotient of a variable by itself", "%x / %x", dec("1"), nil, one50},
		{"H2 exact over a variable (pref 2, places 1)", "%x / 3", dec("0.50"), nil, one50},
		{"H3 recurring over a variable", "1 / (%x + 1.50)", dec("0.3333333333333333"), nil, one50},
	} {
		for _, v := range versionModels {
			var ctx *eval.Context
			if c.root != nil {
				ctx = eval.NewContextForRoot(types.Collection{c.root})
			} else {
				ctx = eval.NewContextForRoot(types.Collection{})
				ctx.SetVariable("x", types.Collection{c.variable})
			}
			ctx.SetModel(v.model)
			got, err := fhirpath.MustCompile(c.expr).EvaluateWithContext(ctx)
			if err != nil || typedItems(got) != c.want {
				t.Errorf("%s: %s [%s] = %v (%v), want %s", v.name, c.expr, c.rule, typedItems(got), err, c.want)
			}
		}
	}
}

// T5: las funciones, con la escala dicha en el plan (§4a) y los ejemplos de
// 3.0.0 que citan.
func TestTheScaleOfTheResultOfAFunction(t *testing.T) {
	nine := "9" + zeros(999)
	var rows []placesRow
	add := func(more ...placesRow) { rows = append(rows, more...) }
	for _, c := range []struct {
		rule, expr, text string
		precision        int
	}{
		{"3.0.0 avg() example // 5.0; H2 (15.0 / 3)", "(5.5 | 4.7 | 4.8).avg()", "5.0", 1},
		{"H2 (3.0 / 2)", "(1.0 | 2.0).avg()", "1.5", 1},
		{"H2 (Integers as Decimal, 3 / 2)", "(1 | 2).avg()", "1.5", 1},
		{"H3 (5 / 3), ties away from zero", "1.combine(2).combine(2).avg()", "1.6666666666666667", 16},
		{"C2 3.0.0 avg(): Integers converted to Decimal", "2147483647.combine(2147483647).avg()", "2147483647", 0},
		{"C2 two maximum Integers average to that Integer", "9223372036854775807.combine(9223372036854775807).avg()", "9223372036854775807", 0},
		{"H4 sum keeps the larger scale", "(1.0 | 2.00).sum()", "3.00", 2},
		{"H4 sum of equal scales", "(1.5 | 2.5).sum()", "4.0", 1},
		{"H4 round(n) has scale n", "(1.0).round(2)", "1.00", 2},
		{"3.0.0 round() example", "3.14159.round(3)", "3.142", 3},
		{"3.0.0 round() example", "1.round()", "1", 0},
		{"H4 round(n) has scale n, rounding down", "(3.14159).round(2)", "3.14", 2},
		{"H4 round(n) pads to n places", "(2.5).round(3)", "2.500", 3},
		{"H4 round(0)", "(2.5).round(0)", "3", 0},
		{"H4 abs() keeps the scale", "(2.00).abs()", "2.00", 2},
		{"3.0.0 abs() example", "(-5.5).abs()", "5.5", 1},
		{"H4 abs() keeps the scale of a negative", "(-2.50).abs()", "2.50", 2},
		{"H4 mod: larger of the operands' scales", "4.00 mod 2.0", "0.00", 2},
		{"3.0.0 mod example", "5.5 mod 0.7", "0.6", 1},
		{"H4 mod: larger of the operands' scales", "5.00 mod 3", "2.00", 2},
		{"H4 mod: larger of the operands' scales", "5 mod 3.00", "2.00", 2},
	} {
		add(valueRows(c.rule, computedPatient, c.expr, c.text, c.precision)...)
	}
	for _, c := range []struct{ rule, expr, text string }{
		{"3.0.0 avg() example // 5.0 'cm'", "(5.5 'cm' | 4.7 'cm' | 4.8 'cm').avg()", "5.0 'cm'"},
		{"H2 on the Quantity value (2.00 / 1)", "(2.00 'mg').avg()", "2.00 'mg'"},
		{"H4 sum of Quantities in the common unit, conversion drops its zeros", "(1.00 'g' | 1 'mg').sum()", "1001 'mg'"},
	} {
		add(valueRows(c.rule, computedPatient, c.expr, c.text, -1)...)
	}
	// la suma y el promedio deciden sobre toda la colección: cada permutación da lo
	// mismo, el valor o vacío (revisión de código 2, hallazgo 1). + de 1 year y 1 's'
	// es vacío, así que lo es la colección de los tres; las demás salen de las reglas
	// de la unidad final y de la conversión exacta (plan 041, §7)
	for _, c := range []struct {
		items            []string
		sum, avg         string // "[]" es vacío
		sumText, avgText string
	}{
		{[]string{"1 year", "1 day", "1 's'"}, "[]", "[]", "", ""},
		{[]string{"1 day", "1 's'"}, "", "", "86401 seconds", "43200.5 seconds"},
		{[]string{"1 'a'", "1 's'"}, "", "", "31557601 's'", "15778800.5 's'"},
		// year llega a second y no a 's' (que valen lo mismo): 31536000 + 1 + 1 en second, en
		// las seis órdenes (revisión de código 3, hallazgo R3)
		{[]string{"1 year", "1 's'", "1 second"}, "", "", "31536002 second", "10512000.6666666666666667 second"},
		{[]string{"1 'g'", "1 'mg'", "0.0015 'g'"}, "", "", "1002.5 'mg'", "334.1666666666666667 'mg'"},
		{[]string{"0.000000000000000001 minute", "1 's'"}, "", "", "1.00000000000000006 seconds", "0.50000000000000003 seconds"},
	} {
		for _, order := range permutations(c.items) {
			collection := "(" + order[0] + ")"
			for _, item := range order[1:] {
				collection += ".combine(" + item + ")"
			}
			if c.sum == "[]" {
				add(placesRow{"sum() of a collection is empty in any order", computedPatient, collection + ".sum()", "[]"},
					placesRow{"avg() of a collection is empty in any order", computedPatient, collection + ".avg()", "[]"})
				continue
			}
			add(placesRow{"sum() of a collection does not depend on the order", computedPatient, collection + ".sum().toString()", str(c.sumText)},
				placesRow{"avg() of a collection does not depend on the order", computedPatient, collection + ".avg().toString()", str(c.avgText)})
		}
	}
	// R1: el promedio de 1e999 y 1e-999 de un recurso es 5e998 + 5e-1000, en el rango: 999
	// dígitos enteros y 1000 decimales, aunque su suma lleve 1999 dígitos
	add(placesRow{"R1 avg() of 1e999 and 1e-999 is in the range", twoDecimalsDoc("1e999", "1e-999"), held + ".avg().toString()",
		str("5" + strings.Repeat("0", 998) + "." + strings.Repeat("0", 999) + "5")})
	// el promedio y la suma de Quantity no dependen del orden: (1.5 + 1.5 + 0 + 1) / 4
	// mg es 1.0 mg, pase lo que pase con la unidad en que se sumó cada par (hallazgo 1)
	for _, order := range []string{
		"(0.0015 'g').combine(0.0015 'g').combine(0 'mg').combine(1 'mg')",
		"(0 'mg').combine(1 'mg').combine(0.0015 'g').combine(0.0015 'g')",
		"(0.0015 'g').combine(0 'mg').combine(1 'mg').combine(0.0015 'g')",
		"(1 'mg').combine(0.0015 'g').combine(0 'mg').combine(0.0015 'g')",
	} {
		add(placesRow{"H4 avg() of Quantities does not depend on the order: (1.5 + 1.5 + 0 + 1) / 4", computedPatient, order + ".avg()", qty("1.0 'mg'")})
		add(placesRow{"H4 sum() of Quantities does not depend on the order: 1.5 + 1.5 + 0 + 1", computedPatient, order + ".sum()", qty("4.0 'mg'")})
	}
	add(
		placesRow{"H4 sum() converts each to the final unit: 1.5 + 0", computedPatient, "(0.0015 'g').combine(0 'mg').sum()", qty("1.5 'mg'")},
		placesRow{"H4 sum() converts each to the final unit: 0 + 1.5", computedPatient, "(0 'mg').combine(0.0015 'g').sum()", qty("1.5 'mg'")},
		placesRow{"H4 sum() 1000 + 1", computedPatient, "(1.00 'g').combine(1 'mg').sum()", qty("1001 'mg'")},
		placesRow{"H4 sum() 1 + 1000", computedPatient, "(1 'mg').combine(1.00 'g').sum()", qty("1001 'mg'")},
		// una cantidad de un recurso: dos 9e999 'g' no tienen suma, pero sí un promedio
		placesRow{"C2 the sum of two 9e999 'g' is past the bound", quantityDoc("9e999", "9e999"), "Observation.component.value.sum()", "[]"},
		placesRow{"C2 their average is 9e999 'g', in range", quantityDoc("9e999", "9e999"), "Observation.component.value.avg().toString()", str(nine + " 'g'")},
		// el promedio de 9e999 'g' y 1 'mg' es 4.5e1002 'mg': desborda, y es vacío (hallazgo 2)
		placesRow{"avg() past the bound is empty: 9e999 'g' and 1 'mg'", quantityDoc("9e999"), "Observation.component.value.combine(1 'mg').avg()", "[]"},
		placesRow{"avg() past the bound is empty: 1 'mg' and 9e999 'g'", quantityDoc("9e999"), "(1 'mg').combine(Observation.component.value).avg()", "[]"},
		placesRow{"sum() past the bound is empty: 9e999 'g' and 1 'mg'", quantityDoc("9e999"), "Observation.component.value.combine(1 'mg').sum()", "[]"},
		placesRow{"3.0.0 sum(): Integers stay Integer", computedPatient, "(1 | 2).sum()", integer(3)},
		// C2: dos 9e999 de un recurso no tienen suma, pero sí promedio dentro del rango
		placesRow{"C2 the sum of two 9e999 is past the bound", twoDecimalsDoc("9e999", "9e999"), "Patient.extension.value.sum()", "[]"},
		placesRow{"C2 their average is 9e999, in range", twoDecimalsDoc("9e999", "9e999"), "Patient.extension.value.avg() = Patient.extension.first().value", "[Boolean true]"},
		placesRow{"C2 their average is 9e999, as written plain", twoDecimalsDoc("9e999", "9e999"), "Patient.extension.value.avg().toString()", str(nine)},
		placesRow{"3.0.0 toQuantity: a conversion's zeros are the conversion's", computedPatient, "(18 months).toQuantity('a').toString()", str("1.5 'a'")},
		placesRow{"the scale is kept after a function", computedPatient, "(1.0).round(2).toString()", str("1.00")},
		// fuera de alcance: solo por valor, de los ejemplos de 3.0.0
		placesRow{"3.0.0 sqrt() example", computedPatient, "81.sqrt() = 9.0", "[Boolean true]"},
		placesRow{"3.0.0 ln() example", computedPatient, "1.ln() = 0.0", "[Boolean true]"},
		placesRow{"3.0.0 log() example", computedPatient, "16.log(2) = 4.0", "[Boolean true]"},
		placesRow{"3.0.0 exp() example", computedPatient, "0.exp() = 1.0", "[Boolean true]"},
		placesRow{"3.0.0 power() example", computedPatient, "2.5.power(2) = 6.25", "[Boolean true]"},
		placesRow{"3.0.0 power() example", computedPatient, "2.power(-1) = 0.5", "[Boolean true]"},
		placesRow{"3.0.0 truncate() example", computedPatient, "1.00000001.truncate() = 1", "[Boolean true]"},
		placesRow{"3.0.0 ceiling() example", computedPatient, "1.1.ceiling() = 2", "[Boolean true]"},
		placesRow{"3.0.0 floor() example", computedPatient, "(-2.1).floor() = -3", "[Boolean true]"},
	)
	for _, row := range rows {
		for _, v := range versionModels {
			result, err := fhirpath.MustCompile(row.expr).EvaluateWithOptions([]byte(row.doc), fhirpath.WithModel(v.model))
			if err != nil {
				t.Errorf("%s: %s [%s]: %v", v.name, row.expr, row.rule, err)
				continue
			}
			if got := typedItems(result); got != row.want {
				t.Errorf("%s: %s [%s] = %.120s, want %.120s", v.name, row.expr, row.rule, got, row.want)
			}
		}
	}
}

// placesTraceRecorder guarda lo que trace() registra.
type placesTraceRecorder struct{ entries []funcs.TraceEntry }

func (r *placesTraceRecorder) Log(entry funcs.TraceEntry) { r.entries = append(r.entries, entry) }

// T6: lo que lee String() de un Decimal calculado ve su escala (H1): 3.00 en
// String(), StringForm(), Collection.String(), join(), EvaluateToString,
// EvaluateToStrings, trace() y la medida de crecimiento de una raíz; la
// igualdad, la equivalencia y distinct() siguen leyendo el valor.
func TestTheReadersOfStringSeeTheScaleOfAComputedDecimal(t *testing.T) {
	const expr = "(1.50 * 2)"
	for _, v := range versionModels {
		result, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(computedPatient), fhirpath.WithModel(v.model))
		if err != nil || len(result) != 1 {
			t.Fatalf("%s: %v %v", v.name, result, err)
		}
		if got := result[0].String(); got != "3.00" {
			t.Errorf("%s: Decimal.String() = %q, want 3.00", v.name, got)
		}
		if got := result.String(); got != "[3.00]" {
			t.Errorf("%s: Collection.String() = %q, want [3.00]", v.name, got)
		}
		if got := evalExp(t, v.name, v.model, computedPatient, expr+".join(',')"); got != str("3.00") {
			t.Errorf("%s: join() over a computed Decimal = %s, want 3.00", v.name, got)
		}
		if got := evalExp(t, v.name, v.model, computedPatient, expr+".toString()"); got != str("3.00") {
			t.Errorf("%s: toString() = %s, want 3.00", v.name, got)
		}
		if got := evalExp(t, v.name, v.model, computedPatient, "'v=' + "+expr+".toString()"); got != str("v=3.00") {
			t.Errorf("%s: concatenation = %s, want v=3.00", v.name, got)
		}
	}
	if got, err := fhirpath.EvaluateToString([]byte(computedPatient), expr); err != nil || got != "3.00" {
		t.Errorf("EvaluateToString = %q (%v), want 3.00", got, err)
	}
	if got, err := fhirpath.EvaluateToStrings([]byte(computedPatient), expr); err != nil || fmt.Sprint(got) != "[3.00]" {
		t.Errorf("EvaluateToStrings = %v (%v), want [3.00]", got, err)
	}
	// StringForm es la forma que escribe toString()
	product := types.MustDecimal("1.50").Multiply(types.MustDecimal("2"))
	if got := product.StringForm(); got != "3.00" {
		t.Errorf("StringForm() of a computed product = %q, want 3.00", got)
	}
	quotient, err := types.MustDecimal("2.0").Divide(types.MustDecimal("2"))
	if err != nil || quotient.String() != "1.0" || quotient.StringForm() != "1.0" {
		t.Errorf("2.0 / 2 = %q / %q (%v), want 1.0", quotient.String(), quotient.StringForm(), err)
	}
	// trace(): el texto y el valor registrado
	recorder := &placesTraceRecorder{}
	previous := funcs.GetTraceLogger()
	funcs.SetTraceLogger(recorder)
	defer funcs.SetTraceLogger(previous)
	if _, err := fhirpath.Evaluate([]byte(computedPatient), expr+".trace('d').toString()"); err != nil {
		t.Fatal(err)
	}
	if len(recorder.entries) != 1 || fmt.Sprint(recorder.entries[0].Input) != "[3.00]" {
		t.Errorf("trace() logged %v, want one entry [3.00]", recorder.entries)
	}
	// la medida de crecimiento de una raíz calculada es su texto, cuatro bytes
	for expr, fits := range map[string]bool{"'abcd'.toChars()": true, "'abcde'.toChars()": false} {
		ctx := eval.NewContextForRoot(types.Collection{product})
		ctx.SetLimit("maxCollectionSize", 1)
		got, err := fhirpath.MustCompile(expr).EvaluateWithContext(ctx)
		switch {
		case fits && (err != nil || len(got) != 4):
			t.Errorf("%s over a 3.00 computed root at limit 1: %v (%v), want 4 items", expr, got, err)
		case !fits && (err == nil || !strings.Contains(err.Error(), "collection size")):
			t.Errorf("%s over a 3.00 computed root at limit 1: %v (%v), want the collection size error", expr, got, err)
		}
	}
}

// H1: un valor escrito conserva su texto (M10), computado o no el de al lado.
func TestAWrittenDecimalKeepsItsTextNextToAComputedOne(t *testing.T) {
	for _, written := range []string{"1.50", "0.00", "-0.0", "100", "1.5e2", "1E-3"} {
		doc := expDoc(written)
		for _, v := range versionModels {
			result, err := fhirpath.MustCompile("Patient.extension.value").EvaluateWithOptions([]byte(doc), fhirpath.WithModel(v.model))
			if err != nil || len(result) != 1 {
				t.Fatalf("%s: %q: %v %v", v.name, written, result, err)
			}
			if got := result[0].String(); got != written {
				t.Errorf("%s: a decimal written %q reads back %q, want its text", v.name, written, got)
			}
		}
	}
}

// Más de 32 elementos cruzan el umbral del índice de igualdad de distinct(), |,
// intersect() y exclude(): un decimal calculado, 3.00, y el entero 3 llevan la
// misma clave porque ésta sale del valor y no del texto (T6, revisión de código 1,
// hallazgo 6).
func TestTheEqualityIndexReadsTheValueOfAComputedDecimalNotItsText(t *testing.T) {
	items := make([]string, 40)
	for i := range items {
		items[i] = fmt.Sprint(i + 1)
	}
	integers := "(" + strings.Join(items, " | ") + ")"
	computed := integers + ".select($this * 1.00)"
	for expr, want := range map[string]string{
		computed + ".combine(" + integers + ").distinct().count()": integer(40),
		"(" + computed + " | " + integers + ").count()":            integer(40),
		computed + ".intersect(" + integers + ").count()":          integer(40),
		computed + ".exclude(" + integers + ").count()":            integer(0),
		computed + ".combine(" + integers + ").isDistinct()":       "[Boolean false]",
		// y el escrito 3.00 con el calculado, también con el índice
		integers + ".select($this * 1.00).distinct().count()": integer(40),
	} {
		for _, v := range versionModels {
			if got := evalExp(t, v.name, v.model, computedPatient, expr); got != want {
				t.Errorf("%s: %.60s... = %s, want %s", v.name, expr, got, want)
			}
		}
	}
}

// trace() en JSON escribe el Decimal calculado con sus lugares: lo que se
// serializa, no lo que se registra (revisión de código 1, hallazgo 6).
func TestTheJSONTraceOfAComputedDecimalKeepsItsPlaces(t *testing.T) {
	var out bytes.Buffer
	previous := funcs.GetTraceLogger()
	funcs.SetTraceLogger(funcs.NewDefaultTraceLogger(&out, true))
	defer funcs.SetTraceLogger(previous)
	for expr, want := range map[string]string{
		"(1.50 * 2).trace('d').toString()": `"input":["3.00"]`,
		"(2.0 / 2).trace('d').toString()":  `"input":["1.0"]`,
		"(0.00 - 0.00).trace('d').count()": `"input":["0.00"]`,
	} {
		out.Reset()
		if _, err := fhirpath.Evaluate([]byte(computedPatient), expr); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), want) {
			t.Errorf("%s logged %q, want it to hold %s", expr, out.String(), want)
		}
	}
}

// permutations devuelve cada orden de los elementos.
func permutations(items []string) [][]string {
	if len(items) <= 1 {
		return [][]string{append([]string(nil), items...)}
	}
	var out [][]string
	for i := range items {
		rest := append(append([]string(nil), items[:i]...), items[i+1:]...)
		for _, tail := range permutations(rest) {
			out = append(out, append([]string{items[i]}, tail...))
		}
	}
	return out
}

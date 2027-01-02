package conformance

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/types"
)

// Plan 042 (FP-42): una duración de calendario se convierte tan exacta como una
// unidad UCUM. Los esperados salen de la aritmética exacta y de los largos que
// dice el texto, nunca de una corrida del motor ni de calendarUnitMilliseconds:
//   - 3.0.0, "Date/Time Arithmetic": 1 year = 12 months o 365 days, 1 month = 30
//     days, 1 week = 7 days, 1 day = 24 hours, 1 hour = 60 minutes, 1 minute = 60
//     seconds, 1 second = 1000 milliseconds;
//   - 3.0.0, toQuantity(): "There is no expectation to perform rounding on the
//     result of applying the UCUM conversion factor ... Applying rounding too
//     early can result in un-intended inaccuracies" (D1);
//   - D2: un valor que no termina se escribe a 34 lugares, empates lejos del cero;
//   - D3: ~ redondea una sola vez el valor exacto convertido, a la precisión que
//     el motor ya define (CONFORMANCE.md, "~ between two quantities");
//   - A3: una conversión distinta de cero por debajo de 10^-1000 es vacía;
//   - A4: 180 'deg' en 'rad' lleva el factor completo de la biblioteca (UCUM
//     4.3.0, 64 lugares).

// conversionOnce evalúa expr sobre un Patient vacío en R4, R4B y R5 y compara con want.
func conversionOnce(t *testing.T, rule, expr, want string) {
	t.Helper()
	for _, v := range versionModels {
		result, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(computedPatient), fhirpath.WithModel(v.model))
		if err != nil {
			t.Errorf("%s: %.100s [%s]: %v", v.name, expr, rule, err)
			continue
		}
		if got := typedItems(result); got != want {
			t.Errorf("%s: %.100s [%s] = %.140s, want %.140s", v.name, expr, rule, got, want)
		}
	}
}

// T1: cada pareja de unidades de calendario en los dos sentidos, singular y
// plural en el origen y en el destino, con cada valor de la tabla de literales.
func TestEveryCalendarConversionIsExact(t *testing.T) {
	failures := 0
	for _, row := range calendarConversionRows {
		for _, fromPlural := range []bool{false, true} {
			for _, toPlural := range []bool{false, true} {
				from, to := row.from, row.to
				if fromPlural {
					from += "s"
				}
				if toPlural {
					to += "s"
				}
				expr := fmt.Sprintf("(%s %s).toQuantity('%s')", row.value, from, to)
				want := qty(row.want + " " + to)
				for _, v := range versionModels {
					got := evalExp(t, v.name, v.model, computedPatient, expr)
					if got != want {
						t.Errorf("%s: %s = %s, want %s", v.name, expr, got, want)
						failures++
						if failures > 30 {
							t.Fatal("too many failures")
						}
					}
				}
			}
		}
	}
}

// T1 (cruces con UCUM, toQuantity): una conversión por el sistema de la fuente y
// luego el cambio de unidad (3.0.0: "perform the conversion within the unit
// system of the source, then change the unit to the corresponding target unit").
func TestCalendarConversionsCrossingToUCUM(t *testing.T) {
	for _, row := range []struct{ rule, expr, want string }{
		{"60 seconds a minute", "(1 minute).toQuantity('s')", qty("60 's'")},
		{"365 days a year, 86400 seconds a day", "(1 year).toQuantity('s')", qty("31536000 's'")},
		{"30 days a month", "(1 month).toQuantity('d')", qty("30 'd'")},
		{"1/60, 34 places, the 35th digit is 6", "(1 second).toQuantity('min')", qty("0.0166666666666666666666666666666667 'min'")},
		{"1/60 negative: the sign stays", "(-1 second).toQuantity('min')", qty("-0.0166666666666666666666666666666667 'min'")},
		{"1/60 from UCUM to the keyword, the same text", "(1 's').toQuantity('minute')", qty("0.0166666666666666666666666666666667 minute")},
		{"-1/60 from UCUM to UCUM", "(-1 's').toQuantity('min')", qty("-0.0166666666666666666666666666666667 'min'")},
		{"1e-18 * 60 = 6e-17, the calendar crossing", "(0.000000000000000001 minute).toQuantity('s')", qty("0.00000000000000006 's'")},
		{"1e-18 * 60 = 6e-17, UCUM", "(0.000000000000000001 'min').toQuantity('s')", qty("0.00000000000000006 's'")},
		{"a UCUM year is 365.25 days: 365.25 * 86400 / 1000 = 31557.6 ks", "(1 year).toQuantity('ks')", qty("31557.6 'ks'")},
		{"a UCUM month is 30.4375 days: 1.5 * 30.4375 = 45.65625", "(1.5 'mo').toQuantity('d')", qty("45.65625 'd'")},
		// D1: lo que termina es exacto, por cualquiera de los dos caminos
		{"D1: 1e-36 * 60 = 6e-35, the calendar", "(0.000000000000000000000000000000000001 minute).toQuantity('second')", qty("0." + zeros(34) + "6 second")},
		{"D1: 1e-36 * 60 = 6e-35, UCUM", "(0.000000000000000000000000000000000001 'min').toQuantity('s')", qty("0." + zeros(34) + "6 's'")},
		// A4: el factor completo de la biblioteca, 64 lugares (UCUM 4.3.0)
		{"A4: 180 deg is pi radians, 64 places", "(180 'deg').toQuantity('rad')", qty("3.1415926535897932384626433832795028841971693993751058209749445923 'rad'")},
	} {
		conversionOnce(t, row.rule, row.expr, row.want)
	}
}

// T2: para cada unidad de calendario con equivalente UCUM exacto, el valor
// convertido por una u otra vía es el mismo, número y texto, salvo la unidad.
func TestTheCalendarAndUCUMConversionsGiveOneValue(t *testing.T) {
	pairs := []struct{ keyword, code string }{
		{"millisecond", "ms"}, {"second", "s"}, {"minute", "min"}, {"hour", "h"}, {"day", "d"}, {"week", "wk"},
	}
	values := []string{"1", "1.5", "-2.25", "0.000000000000000001", "0.000000000000000000000000000000000001", "7"}
	read := func(version string, model fhirpath.Model, expr string) string {
		result, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(computedPatient), fhirpath.WithModel(model))
		if err != nil || len(result) != 1 {
			return fmt.Sprintf("%s: %s: %v %v", version, expr, result, err)
		}
		quantity, ok := result[0].(types.Quantity)
		if !ok {
			return fmt.Sprintf("%s: %s: not a Quantity: %v", version, expr, result)
		}
		return quantity.Value().String()
	}
	for _, from := range pairs {
		for _, to := range pairs {
			if from == to {
				continue
			}
			for _, value := range values {
				for _, v := range versionModels {
					viaCalendar := read(v.name, v.model, fmt.Sprintf("(%s %s).toQuantity('%s')", value, from.keyword, to.keyword))
					viaUCUM := read(v.name, v.model, fmt.Sprintf("(%s '%s').toQuantity('%s')", value, from.code, to.code))
					if viaCalendar != viaUCUM {
						t.Errorf("%s: %s %s in %s: calendar %s, UCUM %s", v.name, value, from.keyword, to.keyword, viaCalendar, viaUCUM)
					}
				}
			}
		}
	}
}

// T1 (las filas de la sonda probe042 y sus vecinas): +, -, =, <, >.
func TestCalendarArithmeticAndOrderAreExact(t *testing.T) {
	for _, row := range []struct{ rule, expr, want string }{
		// + y -: el resultado en la unidad más fina (3.0.0); el operando mayor se multiplica por un entero
		{"1 minute = 60 seconds", "(1 second + 1 minute)", qty("61 second")},
		{"1.5 minutes = 90 seconds", "(1.5 minute + 1 second)", qty("91 second")},
		{"1 year = 12 months", "(1 year + 1 month)", qty("13 month")},
		{"1 week = 7 days", "(1 week + 1 day)", qty("8 day")},
		{"1e-18 minute = 6e-17 seconds, 1 + 6e-17 (FP-42)", "(0.000000000000000001 minute + 1 second)", qty("1.00000000000000006 second")},
		{"the same, the other order", "(1 second + 0.000000000000000001 minute)", qty("1.00000000000000006 second")},
		{"1e-18 hour = 3.6e-15 seconds", "(0.000000000000000001 hour + 1 second)", qty("1.0000000000000036 second")},
		{"1e-19 day = 8.64e-12 milliseconds (86400000 ms a day)", "(0.0000000000000000001 day + 1 millisecond)", qty("1.00000000000864 millisecond")},
		{"1e-36 minute = 6e-35 seconds", "(0.000000000000000000000000000000000001 minute + 1 second)", qty("1." + zeros(34) + "6 second")},
		{"1 - 6e-17", "(1 second - 0.000000000000000001 minute)", qty("0.99999999999999994 second")},
		{"12 months a year", "(1 year - 1 month)", qty("11 month")},
		{"60 seconds a minute", "(1 minute - 1 second)", qty("59 second")},
		// =, < y >: ya comparaban exacto, y se fijan
		{"1e-18 * 60 = 6e-17", "(0.000000000000000001 minute = 0.00000000000000006 second)", "[Boolean true]"},
		{"6e-17 is not 7e-17", "(0.000000000000000001 minute = 0.00000000000000007 second)", "[Boolean false]"},
		{"1e-18 minute is 6e-17 seconds, less than 7e-17", "(0.000000000000000001 minute < 0.00000000000000007 second)", "[Boolean true]"},
		{"6e-17 seconds is not less than 6e-17", "(0.000000000000000001 minute < 0.00000000000000006 second)", "[Boolean false]"},
		{"12 months a year", "(1 year = 12 months)", "[Boolean true]"},
		{"365 days a year", "(1 year = 365 days)", "[Boolean true]"},
		{"30 days a month", "(1 month = 30 days)", "[Boolean true]"},
		{"1 year != 360 days (3.0.0)", "(1 year = 360 days)", "[Boolean false]"},
		{"7 days a week", "(1 week = 7 days)", "[Boolean true]"},
		{"1000 milliseconds a second", "(1 millisecond = 0.001 second)", "[Boolean true]"},
		{"365 days a year: 1 year < 366 days", "(1 year < 366 days)", "[Boolean true]"},
		{"365 days a year: 1 year > 364 days", "(1 year > 364 days)", "[Boolean true]"},
		{"30 days a month: 1 month < 31 days", "(1 month < 31 days)", "[Boolean true]"},
	} {
		conversionOnce(t, row.rule, row.expr, row.want)
	}
}

// equivalentRow es una pareja y lo que ~ contesta en los dos órdenes.
type equivalentRow struct {
	rule, left, right string
	want              bool
}

func (row equivalentRow) check(t *testing.T) {
	t.Helper()
	want := "[Boolean false]"
	if row.want {
		want = "[Boolean true]"
	}
	conversionOnce(t, row.rule, "("+row.left+" ~ "+row.right+")", want)
	conversionOnce(t, row.rule+", the other order", "("+row.right+" ~ "+row.left+")", want)
}

// D3: ~ redondea una vez el valor exacto convertido, a los lugares del valor
// menos preciso (CONFORMANCE.md, "~ between two quantities"); el empate se va
// lejos del cero (el redondeo del motor para cada decimal).
func TestEquivalenceRoundsTheExactConversionOnce(t *testing.T) {
	// 36 nueves: 29.99…9 / 60 = 0.4999…98333 (36 nueves): a un minuto entero es 0
	nines36 := "29." + strings.Repeat("9", 36)
	// 18 nueves: el caso de D3 (hoy true por redondear dos veces)
	nines18 := "29." + strings.Repeat("9", 18)
	for _, row := range []equivalentRow{
		{"D3: 29.99…9 seconds is 0.4999…8 minute, which rounds to 0 at whole minutes, not 1 (18 nines)", nines18 + " seconds", "1 minute", false},
		{"A5, M6: the same with 36 nines, where 34 places would round it to 0.5", nines36 + " seconds", "1 minute", false},
		{"A5: UCUM, 36 nines", nines36 + " 's'", "1 'min'", false},
		{"A5: the keyword against UCUM", nines36 + " seconds", "1 'min'", false},
		{"30.000…01 seconds is 0.5000…02 minute: rounds to 1 at whole minutes", "30.000000000000000000000000000000000001 seconds", "1 minute", true},
		{"exact midpoint, away from zero: 30 seconds is 0.5 minute, 1 at whole minutes (M3b)", "30 seconds", "1 minute", true},
		{"exact midpoint, away from zero, negative (M3b)", "-30 seconds", "-1 minute", true},
		{"0.5 rounds to 1, not to 0 (M3b)", "30 seconds", "0 minutes", false},
		{"2.5 minutes rounds to 3, not to 2 (M3b)", "150 seconds", "2 minutes", false},
		{"2.5 minutes rounds to 3", "150 seconds", "3 minutes", true},
		{"-2.5 minutes rounds to -3", "-150 seconds", "-3 minutes", true},
		{"-2.5 minutes is not -2 (M3b)", "-150 seconds", "-2 minutes", false},
		{"UCUM midpoint, away from zero (M3b)", "150 's'", "3 'min'", true},
		{"UCUM midpoint, not to even (M3b)", "150 's'", "2 'min'", false},
		{"1e-18 minute is 6e-17 seconds exactly: equivalent to the place that carries it", "0.000000000000000001 minute", "0.00000000000000006 second", true},
		{"1 minute is 60 seconds", "1 minute", "60 seconds", true},
		{"12 months a year", "1 year", "12 months", true},
		{"11 months is 0.9166… years, 1 at whole years", "1 year", "11 months", true},
		{"6 months is 0.5 year, 1 at whole years", "1 year", "6 months", true},
		{"5 months is 0.4166… year, 0 at whole years", "1 year", "5 months", false},
		{"365 days a year", "1 year", "365 days", true},
		{"30 days a month", "1 month", "30 days", true},
		{"7 days a week", "1 week", "7 days", true},
		{"1000 milliseconds a second", "1 second", "1000 milliseconds", true},
		{"1.5 seconds rounds to 2, not 1", "1 second", "1500 milliseconds", false},
		// D4b: la UCUM del paso y del valor se convierte exacta, no a 34 lugares
		{"D4b: 1e-40 m against 0.4 m: 0.4 to one place is 0.4, the other 0.0", "0.4 'm'", "1 '10*-40.m'", false},
		{"D4b: 1e-40 m is 0 at whole meters, the place 0 carries", "0 'm'", "1 '10*-40.m'", true},
		{"1 g is 1000 mg", "1 'g'", "1000 'mg'", true},
		{"UCUM, an exact kilo", "1 'kg'", "1000 'g'", true},
	} {
		row.check(t)
	}
}

// T1: sum() y avg() de duraciones de calendario, en cada orden.
func TestSumAndAverageOfCalendarDurationsAreExact(t *testing.T) {
	for _, row := range []struct{ rule, expr, want string }{
		{"1 minute = 60 seconds", "(1 minute).combine(1 second).sum()", qty("61 second")},
		{"1e-18 minute = 6e-17 seconds, 1 + 6e-17 (FP-42)", "(0.000000000000000001 minute).combine(1 second).sum()", qty("1.00000000000000006 second")},
		{"the same, the other order", "(1 second).combine(0.000000000000000001 minute).sum()", qty("1.00000000000000006 second")},
		{"12 months a year", "(1 year).combine(1 month).sum()", qty("13 month")},
		{"12 months a year, the average", "(1 year).combine(1 month).avg()", qty("6.5 month")},
		{"61 seconds over two", "(1 minute).combine(1 second).avg()", qty("30.5 second")},
		{"168 + 24 + 1 hours", "(1 week).combine(1 day).combine(1 hour).sum()", qty("193 hour")},
	} {
		conversionOnce(t, row.rule, row.expr, row.want)
	}
	// un año, un mes y un segundo, en cada orden: 365 y 30 días de 86400 segundos
	// más un segundo, 31536000 + 2592000 + 1
	for _, order := range permutations([]string{"(1 year)", "(1 month)", "(1 second)"}) {
		expr := order[0] + ".combine" + order[1] + ".combine" + order[2] + ".sum()"
		conversionOnce(t, "365 + 30 days of 86400 seconds, plus 1 second", expr, qty("34128001 second"))
	}
}

// T1: lo que desborda es vacío, y lo que no, no. Los valores de 998 dígitos están
// dentro de la cota de 1000.
func TestACalendarConversionPastTheBoundIsEmpty(t *testing.T) {
	tenTo998 := "1" + zeros(998)   // 10^998
	third := "6" + zeros(997)      // 6 * 10^997
	thirtySix := "36" + zeros(998) // 3.6 * 10^999
	for _, row := range []struct{ rule, expr, want string }{
		{"10^998 years in seconds is 3.1536 * 10^1005: past 1000 digits", "(" + tenTo998 + " year).toQuantity('second')", "[]"},
		{"the sum is past the bound too", "(" + tenTo998 + " year + 1 second)", "[]"},
		{"= and ordering compare exactly: 10^998 years is more than a second", "(" + tenTo998 + " year) > 1 second", "[Boolean true]"},
		{"and less than itself plus", "(1 second) < (" + tenTo998 + " year)", "[Boolean true]"},
		{"and is not equal to it", "(" + tenTo998 + " year) = 1 second", "[Boolean false]"},
		{"3.6e999 + 3.6e999 + 3.6e999 passes 1000 digits: the sum is empty", "(" + third + " minute).combine(" + third + " minute).combine(" + thirtySix + " second).sum()", "[]"},
		{"3.6e999 + 3.6e999 + 3.6e999 over 3: within the bound", "(" + third + " minute).combine(" + third + " minute).combine(" + thirtySix + " second).avg()", qty(thirtySix + " second")},
		// A3: lo distinto de cero por debajo de 10^-1000 es vacío, en los dos caminos
		{"A3: 1e-1000 ms is 1e-1003 s: empty (calendar)", "(0." + zeros(999) + "1 millisecond).toQuantity('second')", "[]"},
		{"A3: the same, UCUM", "(0." + zeros(999) + "1 'ms').toQuantity('s')", "[]"},
		{"A3: 1e-998 ms is 1e-1001 s: empty", "(0." + zeros(997) + "1 millisecond).toQuantity('second')", "[]"},
		{"A3: 1e-997 ms is 1e-1000 s: the smallest, kept (calendar)", "(0." + zeros(996) + "1 millisecond).toQuantity('second')", qty("0." + zeros(999) + "1 second")},
		{"A3: the same, UCUM", "(0." + zeros(996) + "1 'ms').toQuantity('s')", qty("0." + zeros(999) + "1 's'")},
		// T5: operandos de 1000 lugares, aceptados
		{"1e-1000 minute is 6e-999 seconds (calendar)", "(0." + zeros(999) + "1 minute).toQuantity('second')", qty("0." + zeros(998) + "6 second")},
		{"1e-1000 min is 6e-999 s (UCUM)", "(0." + zeros(999) + "1 'min').toQuantity('s')", qty("0." + zeros(998) + "6 's'")},
	} {
		conversionOnce(t, row.rule, row.expr, row.want)
	}
}

// D4b: las unidades logarítmicas siguen sin forma racional.
func TestLogarithmicUnitsAreLeftAsTheyWere(t *testing.T) {
	for _, row := range []struct{ rule, expr, want string }{
		{"plan 031: no rational form, undecided", "(1 'B' = 10 '1')", "[]"},
		{"plan 031: not equivalent", "(1 'B' ~ 10 '1')", "[Boolean false]"},
		{"plan 031: the same unit", "(1 'B' ~ 1 'B')", "[Boolean true]"},
	} {
		conversionOnce(t, row.rule, row.expr, row.want)
	}
}

// Revisión de código 1, hallazgo 1: una unidad mucho menor que otra solo las
// ordena; el desborde por abajo es del operando que se convierte (A3). 1
// '10*-1000.mm' es 10^-1003 m: menos de lo que el motor guarda, pero 0 'm' y 0
// '10*-1000.mm' son iguales, y su suma está en la unidad más fina (3.0.0: "The
// unit of the result will be the most granular unit of either input").
func TestAUnitFarBelowAnotherStillOrdersThem(t *testing.T) {
	for _, row := range []struct{ rule, expr, want string }{
		{"zero meters plus zero of a far finer unit: the finer unit", "(0 'm' + 0 '10*-1000.mm')", qty("0 '10*-1000.mm'")},
		{"the other order, the same", "(0 '10*-1000.mm' + 0 'm')", qty("0 '10*-1000.mm'")},
		{"the difference, both orders", "(0 'm' - 0 '10*-1000.mm')", qty("0 '10*-1000.mm'")},
		{"the difference, the other order", "(0 '10*-1000.mm' - 0 'm')", qty("0 '10*-1000.mm'")},
		{"= decides on the exact factor, 0 is 0", "(0 'm' = 0 '10*-1000.mm')", "[Boolean true]"},
		{"= the other order", "(0 '10*-1000.mm' = 0 'm')", "[Boolean true]"},
		{"~: 0 rounds to 0", "(0 'm' ~ 0 '10*-1000.mm')", "[Boolean true]"},
		{"~ the other order", "(0 '10*-1000.mm' ~ 0 'm')", "[Boolean true]"},
		{"~: 10^-1003 m is 0 at whole meters, the place 0 m carries", "(0 'm' ~ 1 '10*-1000.mm')", "[Boolean true]"},
		{"~ the other order", "(1 '10*-1000.mm' ~ 0 'm')", "[Boolean true]"},
		{"~: 10^-1003 m is not 1 m", "(1 'm' ~ 1 '10*-1000.mm')", "[Boolean false]"},
		{"~ the other order", "(1 '10*-1000.mm' ~ 1 'm')", "[Boolean false]"},
		{"sum() of the two zeros, the finer unit", "(0 'm').combine(0 '10*-1000.mm').sum()", qty("0 '10*-1000.mm'")},
		{"sum() the other order", "(0 '10*-1000.mm').combine(0 'm').sum()", qty("0 '10*-1000.mm'")},
		{"1 m in 10^-1000 mm is 10^1003: past the bound, empty", "(1 'm' + 1 '10*-1000.mm')", "[]"},
		{"the other order, empty", "(1 '10*-1000.mm' + 1 'm')", "[]"},
	} {
		conversionOnce(t, row.rule, row.expr, row.want)
	}
}

// Hallazgo 4: un valor distinto de cero que una conversión logarítmica pierde en
// float64 desborda por abajo: 10^-1001 es menos que lo que el motor guarda (A3).
func TestALogarithmicConversionThatLosesTheValueIsEmpty(t *testing.T) {
	for _, row := range []struct{ rule, expr, want string }{
		{"A3: 1001 bels below 1 is 10^-1001, past 10^-1000", "(-1001 'B').toQuantity('1')", "[]"},
		{"and so convertsToQuantity", "(-1001 'B').convertsToQuantity('1')", "[Boolean false]"},
		{"1 'B' is 10 '1' (plan 031)", "(1 'B').toQuantity('1')", qty("10 '1'")},
		// Revisión de código 2, hallazgo 1: el cero de float64 no es siempre una pérdida
		{"log10(1) is 0: the reference point of the scale, 0 'B'", "(1 '1').toQuantity('B')", qty("0 'B'")},
		{"and it converts", "(1 '1').convertsToQuantity('B')", "[Boolean true]"},
		{"100 is 10^2: 2 'B'", "(100 '1').toQuantity('B')", qty("2 'B'")},
		{"0 'B' is 10^0 = 1", "(0 'B').toQuantity('1')", qty("1 '1'")},
		{"-3 'B' is 10^-3, exact", "(-3 'B').toQuantity('1')", qty("0.001 '1'")},
		{"-1000 'B' is 10^-1000, the smallest decimal the engine holds", "(-1000 'B').toQuantity('1')", qty("0." + strings.Repeat("0", 999) + "1 '1'")},
		{"-1000 'B' converts", "(-1000 'B').convertsToQuantity('1')", "[Boolean true]"},
		{"pH 1000 is 10^-1000 mol/L, the same floor", "(1000 '[pH]').toQuantity('mol/L')", qty("0." + strings.Repeat("0", 999) + "1 'mol/L'")},
		{"pH 1001 is 10^-1001 mol/L: past it", "(1001 '[pH]').toQuantity('mol/L')", "[]"},
		// Revisión de código 3, R2. 10^-999.5 = 3.162…e-1000 está dentro de la cota por
		// magnitud, pero el motor guarda 1000 lugares: el valor es el 3e-1000 que esos
		// lugares dejan (3.16 redondeado al lugar 1000), no 0 ni vacío
		{"10^-999.5 is 3.16e-1000: in range by magnitude, written at the engine's 1000 places", "(-999.5 'B').toQuantity('1')", qty("0." + strings.Repeat("0", 999) + "3 '1'")},
		{"pH 999.5 is 10^-999.5 mol/L, the same", "(999.5 '[pH]').toQuantity('mol/L')", qty("0." + strings.Repeat("0", 999) + "3 'mol/L'")},
		{"10^-1000.5 is 3.16e-1001: below the floor by magnitude", "(-1000.5 'B').toQuantity('1')", "[]"},
		{"1e12 pV is exactly 1 V, the reference of B[V]: 0", "(1000000000000 'pV').toQuantity('B[V]')", qty("0 'B[V]'")},
		{"the same from 1000000 uV", "(1000000 'uV').toQuantity('B[V]')", qty("0 'B[V]'")},
		// A loss the shift by powers of ten cannot resolve (a step of dB is not one) is empty
		{"-4000 dB is 10^-400, and no power of ten per step resolves it: empty, not 0", "(-4000 'dB').toQuantity('1')", "[]"},
		{"and so convertsToQuantity", "(-4000 'dB').convertsToQuantity('1')", "[Boolean false]"},
		{"~ has no rational form for a logarithm: false", "(-4000 'dB' ~ 0 '1')", "[Boolean false]"},
		{"~ of a loss below", "(-1001 'B' ~ 0 '1')", "[Boolean false]"},
		// Lost above float64: no value
		{"400 B is 10^400, beyond float64", "(400 'B').toQuantity('1')", "[]"},
		{"pH -400 is 10^400 mol/L, the same", "(-400 '[pH]').toQuantity('mol/L')", "[]"},
		{"~ of a loss above", "(400 'B' ~ 0 '1')", "[Boolean false]"},
		{"2 rad is outside the domain of the tangent", "(2 'rad').toQuantity('%[slope]')", "[]"},
	} {
		conversionOnce(t, row.rule, row.expr, row.want)
	}
}

// Hallazgo 5: dos casos que un mutante dejó vivo. Los esperados salen de la
// aritmética exacta a mano.
func TestAConversionWithALargeCoefficientAndAnAffineOne(t *testing.T) {
	for _, row := range []struct{ rule, expr, want string }{
		// (10^36 + 2) / 10^36 s es 1 + 2e-36; entre 60: 10^36 + 2 = 3 * 333…334,
		// así que termina: 166666666666666666666666666666666667 / 10^37, 37 lugares
		{"(1 + 2e-36) / 60 ends: 0.0166…67 in 37 places", "(1.000000000000000000000000000000000002 seconds).toQuantity('minute')", qty("0.0166666666666666666666666666666666667 minute")},
		{"the same negative", "(-1.000000000000000000000000000000000002 seconds).toQuantity('minute')", qty("-0.0166666666666666666666666666666666667 minute")},
		{"1 + 3e-36 over 60 does not end (3 does not divide 10^36 + 3): 34 places", "(1.000000000000000000000000000000000003 seconds).toQuantity('minute')", qty("0.0166666666666666666666666666666667 minute")},
		// 32.9 °F es (32.9 - 32) * 5/9 = 0.5 °C, que a grados enteros es 1
		{"32.9 degF is 0.5 Cel, 1 at whole degrees", "(32.9 '[degF]' ~ 1 'Cel')", "[Boolean true]"},
		{"the other order", "(1 'Cel' ~ 32.9 '[degF]')", "[Boolean true]"},
		// 32.9 - 1e-36 °F es 0.5 - 5.55…e-37 °C: por debajo de la mitad, 0
		{"(32.9 - 1e-36) degF is below 0.5 Cel, 0 at whole degrees", "(32.899999999999999999999999999999999999 '[degF]' ~ 1 'Cel')", "[Boolean false]"},
		{"the other order", "(1 'Cel' ~ 32.899999999999999999999999999999999999 '[degF]')", "[Boolean false]"},
	} {
		conversionOnce(t, row.rule, row.expr, row.want)
	}
}

// Revisión de código 2, hallazgo 2, y plan 043: el paso de una unidad que el
// decimal no escribe ordena las dos unidades, pero ya no fija la precisión de ~,
// que es la del valor exacto convertido (E1). 0 '10*-1000.mm' es 0 m exactamente,
// sin lugares, así que 0.4 m (1 lugar) se redondea a 0 y equivale: la misma
// respuesta que 0 'mm', y en los dos órdenes.
func TestAStepBelowTheSmallestDecimalDoesNotSetThePrecision(t *testing.T) {
	for _, row := range []struct{ rule, expr, want string }{
		// m; 0.4 (1), 0 de cualquier unidad menor = 0 m (0); 0 lugares; round(0.4) = 0 vs 0
		{"0.4 m against 0 mm: 0 m has no places, 0 vs round(0.4) = 0", "(0.4 'm' ~ 0 'mm')", "[Boolean true]"},
		{"the other order", "(0 'mm' ~ 0.4 'm')", "[Boolean true]"},
		{"a step of 10^-1000 m", "(0.4 'm' ~ 0 '10*-1000.m')", "[Boolean true]"},
		{"a step of 10^-1003 m, the same as the others", "(0.4 'm' ~ 0 '10*-1000.mm')", "[Boolean true]"},
		{"the other order", "(0 '10*-1000.mm' ~ 0.4 'm')", "[Boolean true]"},
		// m; 0.6 (1), 0 m (0); 0 lugares; round(0.6) = 1 vs 0: la precisión no hace
		// equivalente lo que se redondea a otro entero
		{"0.6 m rounds to 1, not 0", "(0.6 'm' ~ 0 '10*-1000.mm')", "[Boolean false]"},
		// R4b. -273.149 Cel; 0 de la unidad mucho más fina es 0 K = -273.15 Cel
		// exactamente (2 lugares); 2 lugares; round(-273.149, 2) = -273.15 vs -273.15,
		// en los dos órdenes y con el control de 'mK'
		{"R4b: -273.149 Cel against a far finer kelvin step", "(-273.149 'Cel' ~ 0 '10*-1000.mK')", "[Boolean true]"},
		{"R4b: the other order", "(0 '10*-1000.mK' ~ -273.149 'Cel')", "[Boolean true]"},
		{"R4b control: a millikelvin step, -273.149 rounds to -273.15", "(-273.149 'Cel' ~ 0 'mK')", "[Boolean true]"},
		{"R4b control, the other order", "(0 'mK' ~ -273.149 'Cel')", "[Boolean true]"},
		// Cel; -273.1 (1), -273.15 (2); 1 lugar; round(-273.15, 1) = -273.2 (lejos del cero) vs -273.1
		{"R4b: -273.1 Cel against 0 K, -273.15 Cel rounds away from zero to -273.2", "(-273.1 'Cel' ~ 0 '10*-1000.mK')", "[Boolean false]"},
		{"R4b: -273.15 Cel is exactly 0 K", "(-273.15 'Cel' ~ 0 '10*-1000.mK')", "[Boolean true]"},
		{"R4b: the other order", "(0 '10*-1000.mK' ~ -273.15 'Cel')", "[Boolean true]"},
		{"a step of 10^-1003 m and the equal zero", "(0 'm' ~ 0 '10*-1000.mm')", "[Boolean true]"},
	} {
		conversionOnce(t, row.rule, row.expr, row.want)
	}
}

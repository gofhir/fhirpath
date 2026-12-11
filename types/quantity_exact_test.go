package types

import (
	"strconv"
	"testing"
)

// Plan 028 (FP-32), parte 1: = y el orden entre cantidades deciden sobre el
// valor racional exacto que da la conversión, sin el redondeo a 34 lugares. Los
// valores esperados salen de dos fuentes, nunca de correr este motor: el texto
// de FHIRPath 3.0.0 ("Quantity Equality", conformance/testdata/spec-cases/
// equality-comparison.xml) y las respuestas medidas de Java (validador HL7
// 6.10.2) del plan 028 §1.

const (
	// citeGranular es la regla del texto: dos cantidades se comparan en la unidad
	// más granular de las dos y luego como decimales, de modo que ninguna respuesta
	// depende del orden de los operandos.
	citeGranular = `FHIRPath 2.0.0 Quantity Equality: "The comparison will be made using the most granular unit of either input"; 3.0.0: "Any commensurable target unit may be chosen"; "Once the units are the same, the values can be compared using simple decimal comparison, ignoring trailing zeroes"`
	// citeJava es la medición del plan 028 §1.
	citeJava = "Java (HL7 validator 6.10.2) measured, plan 028 §1"
	// citeBoth029 cita la medición de plan 029: fhirpath.js y Java coinciden
	citeBoth029 = "fhirpath.js 5.2.0 and Java (HL7 validator 6.10.2) both true, measured in plan 029 §1"
	// citeCalendar es la tabla de unidades de calendario del texto.
	citeCalendar = `FHIRPath 3.0.0 Quantity Equality: "calendar durations and definite quantity durations above seconds are considered unequal"; the calendar table gives 1 year = 12 months = 365 days`
)

// operand es un lado de una comparación: un número (unit vacío) o una cantidad.
type operand struct{ value, unit string }

func (o operand) String() string {
	if o.unit == "" {
		return o.value
	}
	return o.value + " " + o.unit
}

// calendarKeywords son las unidades de calendario del texto, en singular y plural.
var calendarKeywords = map[string]bool{
	"year": true, "years": true, "month": true, "months": true, "week": true, "weeks": true,
	"day": true, "days": true, "hour": true, "hours": true, "minute": true, "minutes": true,
	"second": true, "seconds": true, "millisecond": true, "milliseconds": true,
}

// namedValue es un valor con el nombre de su envoltura.
type namedValue struct {
	name  string
	value Value
}

// wrappings son las lecturas posibles de un operando: una cantidad System, un
// objeto FHIR con "unit", y uno con "code" y el sistema UCUM; un número, como
// Integer y como Decimal. El objeto con código solo se arma donde el código no
// se mapea a una palabra de calendario (FHIR lo mapea al leer), o donde allowMapped
// lo pide.
func wrappings(t testing.TB, o operand, allowMapped bool) []namedValue {
	t.Helper()
	if o.unit == "" {
		out := []namedValue{{"Decimal", mustDecimal(o.value)}}
		if n, err := strconv.ParseInt(o.value, 10, 64); err == nil {
			out = append(out, namedValue{"Integer", NewInteger(n)})
		}
		return out
	}
	text := o.value + " '" + o.unit + "'"
	if calendarKeywords[o.unit] {
		text = o.value + " " + o.unit
	}
	q, err := NewQuantity(text)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	out := []namedValue{
		{"System Quantity", q},
		{"FHIR unit", object(`{"value":` + o.value + `,"unit":"` + o.unit + `"}`)},
	}
	if !calendarKeywords[o.unit] {
		if _, mapped := CalendarUnitForUCUMCode(o.unit); !mapped || allowMapped {
			out = append(out, namedValue{"FHIR code", object(`{"value":` + o.value + `,"code":"` + o.unit + `","system":"http://unitsofmeasure.org"}`)})
		}
	}
	return out
}

// exactCase es un par con su respuesta de =, la misma en los dos órdenes.
type exactCase struct {
	name  string
	a, b  operand
	equal bool
	// order pide que Compare sea coherente con =: Compare(a, b) == 0 si y solo si
	// son iguales, y es antisimétrico
	order bool
	cite  string
}

func roundingCases() []exactCase {
	const h34 = "0.0416666666666666666666666666666667"
	const p37 = "0.0100000000000000000000000000000000001"
	return []exactCase{
		// Plan 028 §1, filas 7 y 8: = decidía por el redondeo a 34 lugares y daba
		// otra respuesta según el orden
		{"1 h against the 34-place day", operand{"1", "h"}, operand{h34, "d"}, false, true, citeJava + ": 1 'h' = 0.041…67 'd' is false both ways. " + citeGranular},
		{"16-place hours against a minute", operand{"0.0166666666666667", "hours"}, operand{"1", "minute"}, false, true, citeJava + ": 0.0166666666666667 hours = 1 minute is false both ways"},
		{"16-place UCUM h against min", operand{"0.0166666666666667", "h"}, operand{"1", "min"}, false, true, citeJava + " (the calendar row, in UCUM codes). " + citeGranular},
		{"percent against a 37-place number", operand{"1", "%"}, operand{p37, ""}, false, true, citeJava + ": 1 '%' = 0.0100…001 is false both ways"},
		// "1 year is exactly 12 months" en la tabla del texto: un mes son 1/12 de año
		// y 0.0833333333333333 es otro número
		{"a month against a rounded twelfth of a year", operand{"1", "month"}, operand{"0.0833333333333333", "year"}, false, true, citeCalendar + "; 1 year is exactly 12 months, so 1/12 year is not 0.0833333333333333 year"},
	}
}

func truthCases() []exactCase {
	return []exactCase{
		{"cm against mm", operand{"1", "cm"}, operand{"10.0", "mm"}, true, true, `FHIRPath 3.0.0 Quantity Equality: "the dimensions of each quantity must be the same, but not necessarily the unit"; 1 'cm' = 10.0 'mm' is true`},
		{"cm against m", operand{"1", "cm"}, operand{"1", "m"}, false, true, "FHIRPath 3.0.0 Quantity Equality: the same dimension and different values are not equal"},
		{"g against mg", operand{"1", "g"}, operand{"1000", "mg"}, true, true, citeJava + ": 1 'g' = 1000 'mg' is true both ways"},
		{"week against wk", operand{"1", "week"}, operand{"1", "wk"}, true, true, `FHIRPath 3.0.0 Quantity Equality: 1 week = 1 'wk' is true (definite durations up to a week equal the calendar keyword)`},
		{"second against s", operand{"1", "second"}, operand{"1", "s"}, true, true, `FHIRPath 3.0.0 Quantity Equality: 1 second = 1 's' is true`},
		{"year against a", operand{"1", "year"}, operand{"1", "a"}, false, false, citeCalendar + `; 1 year = 1 'a' is false or empty, never true`},
		// Code review 028, ronda 1: un año o un mes UCUM contra días de calendario
		// no tienen unidad común, así que = es vacío y Equal no los iguala, para
		// que in, distinct() y | decidan como = (fhirpath.js: vacío y 2 elementos)
		{"a against 365.25 days", operand{"1", "a"}, operand{"365.25", "days"}, false, false, citeCalendar + `; 1 'a' is a definite duration above seconds and days a calendar duration`},
		{"mo against 30.4375 days", operand{"1", "mo"}, operand{"30.4375", "days"}, false, false, citeCalendar + `; 1 'mo' is a definite duration above seconds and days a calendar duration`},
		// Plan 029 (FP-34): los demás años y meses UCUM se convierten
		// contra días de calendario. fhirpath.js 5.2.0 y Java 6.10.2 responden =
		// verdadero y | un elemento en las seis: se sigue a los dos (regla de los
		// tres motores); el texto nombra solo 'a' y 'mo' en su tabla de calendario
		{"a_j against 365.25 days", operand{"1", "a_j"}, operand{"365.25", "days"}, true, true, citeBoth029},
		{"a_g against 365.2425 days", operand{"1", "a_g"}, operand{"365.2425", "days"}, true, true, citeBoth029},
		{"a_t against 365.24219 days", operand{"1", "a_t"}, operand{"365.24219", "days"}, true, true, citeBoth029},
		{"mo_j against 30.4375 days", operand{"1", "mo_j"}, operand{"30.4375", "days"}, true, true, citeBoth029},
		{"mo_g against 30.436875 days", operand{"1", "mo_g"}, operand{"30.436875", "days"}, true, true, citeBoth029},
		{"mo_s against 29.53059 days", operand{"1", "mo_s"}, operand{"29.53059", "days"}, true, true, citeBoth029},
		{"a_j against 8766 hours", operand{"1", "a_j"}, operand{"8766", "hours"}, true, true, citeBoth029},
		{"Celsius against Kelvin", operand{"37", "Cel"}, operand{"310.15", "K"}, true, true, citeJava + ": 37 'Cel' = 310.15 'K' is true both ways"},
		{"percent against a number", operand{"500", "%"}, operand{"5", ""}, true, true, citeJava + ": 500 '%' = 5 is true both ways; FHIRPath 3.0.0: 23 = 23 '1'"},
		{"year against 12 months", operand{"1", "year"}, operand{"12", "months"}, true, true, citeCalendar},
		{"year against 365 days", operand{"1", "year"}, operand{"365", "days"}, true, true, citeCalendar},
		{"365 days against 365 d", operand{"365", "days"}, operand{"365", "d"}, true, true, citeJava + ": 365 days = 365 'd' is true both ways"},
		{"year against 365 d", operand{"1", "year"}, operand{"365", "d"}, false, false, citeCalendar + "; plan 028 §1 row 6: false both ways"},
	}
}

// checkExactCase evalúa el par en cada envoltura de cada lado y en los dos
// órdenes.
func checkExactCase(t *testing.T, c exactCase) {
	t.Helper()
	for _, wa := range wrappings(t, c.a, false) {
		for _, wb := range wrappings(t, c.b, false) {
			if got := wa.value.Equal(wb.value); got != c.equal {
				t.Errorf("%s: %s as %s = %s as %s is %v, want %v (%s)", c.name, c.a, wa.name, c.b, wb.name, got, c.equal, c.cite)
			}
			if got := wb.value.Equal(wa.value); got != c.equal {
				t.Errorf("%s: %s as %s = %s as %s is %v, want %v (%s)", c.name, c.b, wb.name, c.a, wa.name, got, c.equal, c.cite)
			}
		}
	}
}

// quantityOf es el operando como cantidad System, con un número como unidad 1.
func quantityOf(t testing.TB, o operand) Quantity {
	t.Helper()
	w := wrappings(t, o, false)[0].value
	if q, ok := UnitOne(w); ok {
		return q
	}
	return w.(Quantity)
}

// checkOrder comprueba que el orden concuerde con =: dos veredictos de Compare,
// uno en cada orden, opuestos, y cero solo si son iguales.
func checkOrder(t *testing.T, c exactCase) {
	t.Helper()
	a, b := quantityOf(t, c.a), quantityOf(t, c.b)
	ab, errAB := a.Compare(b)
	ba, errBA := b.Compare(a)
	if errAB != nil || errBA != nil {
		// Solo se pide el orden donde está definido: un error es un fallo, no un
		// caso sin nada que comparar (los pares sin orden no marcan order)
		t.Errorf("%s: Compare(%s, %s) errs %v and the reverse %v, but the order is defined (%s)", c.name, c.a, c.b, errAB, errBA, c.cite)
		return
	}
	if ab != -ba {
		t.Errorf("%s: Compare(%s, %s) = %d but the reverse is %d (%s)", c.name, c.a, c.b, ab, ba, c.cite)
	}
	if (ab == 0) != c.equal {
		t.Errorf("%s: Compare(%s, %s) = %d, but = is %v (%s)", c.name, c.a, c.b, ab, c.equal, c.cite)
	}
	// (a <= b and a >= b) = (a = b)
	if le, ge := ab <= 0, ab >= 0; (le && ge) != c.equal {
		t.Errorf("%s: (%s <= %s and >=) is %v, but = is %v (%s)", c.name, c.a, c.b, le && ge, c.equal, c.cite)
	}
}

func TestRoundingRowsAreUnequalInBothDirections(t *testing.T) {
	for _, c := range roundingCases() {
		t.Run(c.name, func(t *testing.T) {
			checkExactCase(t, c)
			checkOrder(t, c)
		})
	}
}

func TestUnchangedTruthsStayAsTheyAre(t *testing.T) {
	for _, c := range truthCases() {
		t.Run(c.name, func(t *testing.T) {
			checkExactCase(t, c)
			if c.order {
				checkOrder(t, c)
			}
		})
	}
}

// TestRoundingPairsOrderExactly: el orden decide sobre el valor exacto, no sobre
// el redondeado. Plan 028 §1: 0.0166666666666667 hours <= 1 minute es falso en
// Java y 1 minute < 0.0166666666666667 hours es verdadero.
func TestRoundingPairsOrderExactly(t *testing.T) {
	hours := mustQuantity("0.0166666666666667 hours")
	minute := mustQuantity("1 minute")
	tests := []struct {
		name        string
		left, right Quantity
		want        int
		cite        string
	}{
		{"hours against a minute", hours, minute, 1, citeJava + ": 0.0166666666666667 hours <= 1 minute is false, so hours is greater"},
		{"a minute against hours", minute, hours, -1, citeJava + ": 1 minute < 0.0166666666666667 hours is true"},
		// 0.0166666666666667 h son 1.000000000000002 min, más que un minuto
		{"UCUM h against min", mustQuantity("0.0166666666666667 'h'"), mustQuantity("1 'min'"), 1, citeGranular + ": in minutes, 0.0166666666666667 h is 1.000000000000002"},
		{"UCUM min against h", mustQuantity("1 'min'"), mustQuantity("0.0166666666666667 'h'"), -1, citeGranular},
		// 0.041…67 d son 1.0000000000000000000000000000000008 h, más que una hora
		{"34-place day against an hour", mustQuantity("0.0416666666666666666666666666666667 'd'"), mustQuantity("1 'h'"), 1, citeGranular + ": in hours, the 34-place day is 1.0000000000000000000000000000000008"},
		{"an hour against the 34-place day", mustQuantity("1 'h'"), mustQuantity("0.0416666666666666666666666666666667 'd'"), -1, citeGranular},
	}
	for _, tt := range tests {
		got, err := tt.left.Compare(tt.right)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if got != tt.want {
			t.Errorf("%s: Compare = %d, want %d (%s)", tt.name, got, tt.want, tt.cite)
		}
	}
}

// TestRoundingPairsDoNotEqualAcrossTheEqualityMethods: x = y es lo mismo que
// y = x también cuando uno de los lados es un número, y Equal no responde
// verdadero a ninguna fila del redondeo.
func TestRoundingPairsDoNotEqualAcrossTheEqualityMethods(t *testing.T) {
	for _, c := range roundingCases() {
		a, b := quantityOf(t, c.a), quantityOf(t, c.b)
		if a.Equal(b) || b.Equal(a) {
			t.Errorf("%s: Equal answers true in some direction (%s)", c.name, c.cite)
		}
		if a.EqualityUndecided(b) {
			t.Errorf("%s: = is undecided, but these are in the bound", c.name)
		}
	}
	// El texto da 12 meses para un año, y 365 días para él: iguales cada uno, y no
	// entre sí (no es transitiva)
	if !mustQuantity("1 year").Equal(mustQuantity("12 months")) || !mustQuantity("12 months").Equal(mustQuantity("1 year")) {
		t.Error("1 year = 12 months must stay true both ways")
	}
}

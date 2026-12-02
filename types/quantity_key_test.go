package types

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Plan 028 (FP-31), parte 2: una cantidad tiene una clave de igualdad. La regla
// de 027 es que una clave puede ser más gruesa que = (cuesta tiempo) y nunca
// más fina (perdería un elemento): si a.Equal(b) y los dos tienen clave, la
// clave es la misma. Plan 028 §3 dice qué clases tienen clave y cuáles no.

const ucumURL = "http://unitsofmeasure.org"

// keyedGroups son grupos de valores iguales entre sí por =, de clases que el
// plan 028 §3 manda con clave: unidades lineales, afines, de calendario de una
// semana hacia abajo, y sin dimensión con valor canónico terminante.
func keyedGroups() []struct {
	name   string
	cite   string
	values []operand
} {
	return []struct {
		name   string
		cite   string
		values []operand
	}{
		{"mass", "plan 028 §3: linear units key as the canonical rational", []operand{{"1", "mg"}, {"0.001", "g"}, {"0.000001", "kg"}, {"1000", "ug"}}},
		{"length", "plan 028 §3: linear units; 1 [in_i] is exactly 2.54 cm", []operand{{"2.54", "cm"}, {"1", "[in_i]"}, {"0.0254", "m"}, {"25.4", "mm"}}},
		{"concentration", "plan 028 §3: linear units; 1 /uL is 1000 /mL", []operand{{"1", "10*3/uL"}, {"1000", "10*3/mL"}, {"1", "10*6/mL"}}},
		{"temperature", "plan 028 §3: affine units map exactly to K; 37 Cel = 310.15 K = 98.6 [degF]", []operand{{"37", "Cel"}, {"310.15", "K"}, {"98.6", "[degF]"}}},
		{"zero Celsius", "plan 028 §3: affine units", []operand{{"0", "Cel"}, {"273.15", "K"}, {"32", "[degF]"}}},
		{"day", "plan 028 §3: calendar keywords from a week down key as their UCUM code", []operand{{"1", "day"}, {"1", "d"}, {"24", "hours"}, {"24", "h"}, {"1440", "minutes"}, {"1440", "min"}, {"86400", "seconds"}, {"86400", "s"}}},
		{"week", "plan 028 §3: a week is 7 days", []operand{{"1", "week"}, {"1", "wk"}, {"7", "days"}, {"7", "d"}, {"168", "hours"}}},
		{"hours", "plan 028 §3: hours against 'h'", []operand{{"2", "hours"}, {"2", "h"}, {"120", "minutes"}}},
		{"dimensionless", "plan 028 §3: a dimensionless quantity with a terminating canonical value takes the number's key; 500 '%' = 5", []operand{{"500", "%"}, {"5", ""}, {"5.0", ""}, {"5", "1"}, {"0.005", "10*3"}}},
		{"percent fraction", "plan 028 §3: 1 '%' is 0.01", []operand{{"1", "%"}, {"0.01", ""}, {"0.01", "1"}}},
	}
}

func TestEqualQuantitiesAreKeyedWithTheSameKey(t *testing.T) {
	for _, g := range keyedGroups() {
		t.Run(g.name, func(t *testing.T) {
			var all []namedValue
			for _, o := range g.values {
				for _, w := range wrappings(t, o, true) {
					all = append(all, namedValue{fmt.Sprintf("%s as %s", o, w.name), w.value})
				}
			}
			first, ok := equalityKey(all[0].value)
			if !ok {
				t.Fatalf("%s has no key (%s)", all[0].name, g.cite)
			}
			for _, x := range all {
				key, keyed := equalityKey(x.value)
				if !keyed {
					t.Errorf("%s has no key (%s)", x.name, g.cite)
					continue
				}
				if key != first {
					t.Errorf("%s has key %q, but %s has %q, and they are equal (%s)", x.name, key, all[0].name, first, g.cite)
				}
				// La clave no vale si las dos lecturas no son iguales: la prueba es de la
				// regla "iguales, misma clave"
				if !all[0].value.Equal(x.value) && !x.value.Equal(all[0].value) {
					t.Errorf("precondition: %s and %s are not equal", all[0].name, x.name)
				}
			}
		})
	}
}

// TestKeyOfADimensionlessQuantityIsTheNumberKey: 500 '%' = 5, así que la
// clave de una es la del otro, en cada envoltura.
func TestKeyOfADimensionlessQuantityIsTheNumberKey(t *testing.T) {
	want, ok := equalityKey(NewInteger(5))
	if !ok {
		t.Fatal("an Integer has a key")
	}
	for _, v := range []Value{mustQuantity("500 '%'"), mustQuantity("5 '1'"), object(`{"value":500,"unit":"%"}`), object(`{"value":500,"code":"%","system":"` + ucumURL + `"}`)} {
		if key, keyed := equalityKey(v); !keyed || key != want {
			t.Errorf("%s: key %q (keyed %v), want the key of 5, %q (plan 028 §3: 500 '%%' = 5)", v.String(), key, keyed, want)
		}
	}
	// Una fracción canónica cuyo divisor tiene distinto número de doses y de
	// cincos: 5 '%' es 1/20 y 4 '%' es 1/25. FHIRPath 3.0.0 da 23 = 23 '1', y
	// '%' es 1/100 de '1' (UCUM), así que 5 '%' = 0.05 y 4 '%' = 0.04
	for quantity, number := range map[string]string{"5 '%'": "0.05", "4 '%'": "0.04", "8 '%'": "0.08", "1 '[ppth]'": "0.001"} {
		want, ok := equalityKey(mustDecimal(number))
		if !ok {
			t.Fatalf("%s has a key", number)
		}
		if key, keyed := equalityKey(mustQuantity(quantity)); !keyed || key != want {
			t.Errorf("%s: key %q (keyed %v), want the key of %s, %q", quantity, key, keyed, number, want)
		}
	}
}

// TestKeySeparatesQuantitiesThatAreNotEqual: la clave es la forma canónica
// exacta, no un cubo grueso (plan 028 §3): una cantidad con otro valor o otra
// dimensión tiene otra clave.
func TestKeySeparatesQuantitiesThatAreNotEqual(t *testing.T) {
	base := mustQuantity("1 'mg'")
	want, ok := equalityKey(base)
	if !ok {
		t.Fatal("1 'mg' has a key (plan 028 §3)")
	}
	for _, v := range []Value{mustQuantity("2 'mg'"), mustQuantity("1 'g'"), mustQuantity("1 'cm'"), mustQuantity("1 's'"), mustQuantity("1 '1'")} {
		if key, keyed := equalityKey(v); keyed && key == want {
			t.Errorf("%s shares the key of 1 'mg', but it is not equal to it", v.String())
		}
	}
}

// beyondBound es una cantidad más allá de la cota de decimales.
func beyondBound(t testing.TB) Quantity {
	t.Helper()
	d := mustReadDecimal("1e1000")
	if InDecimalRange(d.Value()) {
		t.Fatal("1e1000 is within the decimal bound")
	}
	return NewQuantityFromDecimal(d.Value(), "mg")
}

func TestUnkeyedQuantities(t *testing.T) {
	tests := []struct {
		name string
		v    Value
		cite string
	}{
		// plan 028 §3, "What stays unkeyed": unidades
		{"calendar year", mustQuantity("1 year"), "1 year = 12 months and 1 year = 365 days hold while 12 months = 360 days does not, so no single key exists"},
		{"calendar years", mustQuantity("2 years"), "same"},
		{"calendar month", mustQuantity("1 month"), "same"},
		{"calendar months", mustQuantity("12 months"), "same"},
		{"FHIR year", object(`{"value":1,"code":"a","system":"` + ucumURL + `"}`), "FHIR maps the UCUM code a to the calendar keyword year, as = reads it"},
		{"FHIR month", object(`{"value":1,"code":"mo","system":"` + ucumURL + `"}`), "FHIR maps the UCUM code mo to the calendar keyword month"},
		{"logarithmic unit", mustQuantity("1 '[pH]'"), "logarithmic units stay unkeyed (ErrNotRational, FP-33)"},
		{"FHIR logarithmic unit", object(`{"value":7,"code":"[pH]","system":"` + ucumURL + `"}`), "same"},
		// plan 028 §3: clases de valor
		{"no unit", NewQuantityFromDecimal(mustDecimal("5").Value(), ""), "a quantity with no unit takes the other side's unit, so 5 '' = 5 'mg' and 5 '' = 5 'kg'"},
		{"beyond the bound", beyondBound(t), "a value beyond the decimal bound stays unkeyed, as today"},
		{"FHIR beyond the bound", object(`{"value":1e1000,"unit":"mg"}`), "same"},
		// plan 028 A1: JSON lee un arreglo de un elemento como su elemento
		{"array value", object(`{"value":[5],"code":"mg"}`), "A1: equal to {value:5, code:mg} by JSON, in both directions"},
		{"array code", object(`{"value":5,"code":["mg"]}`), "A1"},
		{"array unit", object(`{"value":5,"unit":["mg"]}`), "A1"},
		{"array system", object(`{"value":5,"code":"mg","system":["` + ucumURL + `"]}`), "A1"},
		{"array value with a system", object(`{"value":[5],"code":"mg","system":"` + ucumURL + `"}`), "A1"},
		// plan 028 B1: miembros repetidos, que JSON lee por el último no nulo y
		// el lector de cantidad por el primero
		{"value after a null code", object(`{"value":5,"code":null,"code":"mg"}`), "B1: equal to {value:5, code:mg} by JSON but read as 5 '1'"},
		{"null value first", object(`{"value":null,"value":5,"code":"mg"}`), "B1"},
		{"two codes", object(`{"value":5,"code":"x","code":"mg"}`), "B1"},
		{"two units", object(`{"value":5,"unit":"x","unit":"mg"}`), "B1"},
		{"two systems", object(`{"value":5,"code":"mg","system":"x","system":"` + ucumURL + `"}`), "B1"},
		{"two values", object(`{"value":6,"value":5,"unit":"mg"}`), "B1"},
		{"escaped second code", object(`{"value":5,"code":null,"code":"mg"}`), "B1: escaped spellings count"},
		{"escaped first value", object(`{"value":null,"value":5,"code":"mg"}`), "B1"},
		{"escaped repeated unit", object(`{"value":5,"unit":"x","unit":"mg"}`), "B1"},
		{"all-null array first", object(`{"value":5,"code":[null],"code":"mg"}`), "B1: an all-null array reads as null"},
		{"repeated currency", object(`{"value":5,"currency":"USD","currency":"EUR"}`), "B1: the Money reader takes the first currency"},
		{"repeated escaped currency", object(`{"value":5,"currency":null,"currency":"USD"}`), "B1"},
		// plan 028 A1: un valor numérico propio que no se lee como Money ni como
		// cantidad por su tipo
		{"numeric value of another type", typed(`{"value":5,"code":"mg"}`, "Identifier"), "A1: typed with a non-Quantity name it reads as neither, and JSON equality ignores the type name"},
		{"array value of another type", typed(`{"value":[5],"unit":"mg"}`, "Observation"), "A1"},
		{"numeric value of another type, no unit", typed(`{"value":5}`, "Identifier"), "A1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if key, keyed := equalityKey(tt.v); keyed {
				t.Errorf("%s has the key %q, want none (%s)", tt.name, key, tt.cite)
			}
		})
	}
}

// TestObjectsThatAreNotQuantitiesKeepTheirJSONKey: la regla "sin clave" no
// alcanza a lo que no es cantidad: un objeto con un "value" de texto, o sin él,
// sigue con su clave.
func TestObjectsThatAreNotQuantitiesKeepTheirJSONKey(t *testing.T) {
	for _, s := range []string{
		`{"system":"http://example.org/mrn","value":"123"}`,
		`{"id":"x"}`,
		`{"value":"abc","unit":"mg"}`,
		`{"given":["J"]}`,
	} {
		if _, keyed := equalityKey(object(s)); !keyed {
			t.Errorf("%s has no key; it is no quantity, plan 028 §3 leaves it with its JSON key", s)
		}
	}
}

// TestMoneyKeyIsUnchangedBy028: Money sigue con su clave (monto y moneda).
func TestMoneyKeyIsUnchangedBy028(t *testing.T) {
	a, okA := equalityKey(object(`{"value":10,"currency":"USD","id":"a"}`))
	b, okB := equalityKey(object(`{"value":10.0,"currency":"USD"}`))
	if !okA || !okB || a != b {
		t.Errorf("Money keys %q (%v) and %q (%v), want the same key (plan 028 §3: Money unchanged)", a, okA, b, okB)
	}
}

// fuzzUnits son las unidades de las pruebas de arriba, con sus plurales de
// calendario.
var fuzzUnits = []string{
	"mg", "g", "kg", "ug", "cm", "m", "mm", "[in_i]", "10*3/uL", "10*3/mL", "10*6/mL", "Cel", "[degF]", "K",
	"d", "h", "min", "s", "wk", "a", "mo", "%", "1", "10*3", "[pH]", "mmol/L",
	"day", "hours", "minutes", "seconds", "week", "year", "month", "months", "days", "hour", "minute",
}

var fuzzValue = regexp.MustCompile(`^-?\d{1,40}(\.\d{1,40})?$`)

// fuzzSide arma un valor con la envoltura dada: 0 cantidad System, 1 objeto con
// "unit", 2 objeto con "code" y sistema UCUM, 3 número (Integer si cabe, o
// Decimal), que ignora la unidad.
func fuzzSide(value string, unit, wrapper uint8) (Value, bool) {
	if !fuzzValue.MatchString(value) {
		return nil, false
	}
	u := fuzzUnits[int(unit)%len(fuzzUnits)]
	switch wrapper % 4 {
	case 0:
		text := value + " '" + u + "'"
		if calendarKeywords[u] {
			text = value + " " + u
		}
		q, err := NewQuantity(text)
		return q, err == nil
	case 1:
		return object(`{"value":` + value + `,"unit":"` + u + `"}`), true
	case 2:
		return object(`{"value":` + value + `,"code":"` + u + `","system":"` + ucumURL + `"}`), true
	}
	d, err := NewDecimal(value)
	return d, err == nil
}

// FuzzQuantityKey: si a = b y las dos tienen clave, la clave es la misma
// (la regla de 027).
// checkKeys falla si a y b son iguales en algún sentido y ambos tienen clave,
// pero distinta.
func checkKeys(t *testing.T, a, b Value) {
	t.Helper()
	if !a.Equal(b) && !b.Equal(a) {
		return
	}
	keyA, keyedA := equalityKey(a)
	keyB, keyedB := equalityKey(b)
	if keyedA && keyedB && keyA != keyB {
		t.Errorf("%s = %s, but the keys differ: %q and %q", a.String(), b.String(), keyA, keyB)
	}
}

func FuzzQuantityKey(f *testing.F) {
	idx := func(unit string) uint8 {
		for i, u := range fuzzUnits {
			if u == unit {
				return uint8(i)
			}
		}
		panic(unit)
	}
	// Las filas del plan 028 §1 y las que eran iguales antes
	f.Add("1", idx("h"), uint8(0), "0.0416666666666666666666666666666667", idx("d"), uint8(0))
	f.Add("0.0166666666666667", idx("hours"), uint8(0), "1", idx("minute"), uint8(0))
	f.Add("0.0166666666666667", idx("h"), uint8(1), "1", idx("min"), uint8(2))
	f.Add("1", idx("%"), uint8(0), "0.0100000000000000000000000000000000001", idx("1"), uint8(3))
	f.Add("1", idx("month"), uint8(0), "0.0833333333333333", idx("year"), uint8(0))
	f.Add("1", idx("cm"), uint8(0), "10.0", idx("mm"), uint8(1))
	f.Add("1", idx("g"), uint8(2), "1000", idx("mg"), uint8(0))
	f.Add("37", idx("Cel"), uint8(0), "310.15", idx("K"), uint8(1))
	f.Add("500", idx("%"), uint8(0), "5", idx("1"), uint8(3))
	f.Add("1", idx("year"), uint8(0), "12", idx("months"), uint8(0))
	f.Add("365", idx("days"), uint8(0), "365", idx("d"), uint8(2))
	f.Add("1", idx("wk"), uint8(0), "7", idx("days"), uint8(1))
	f.Add("1", idx("[pH]"), uint8(0), "1", idx("[pH]"), uint8(1))
	f.Fuzz(func(t *testing.T, va string, ua, wa uint8, vb string, ub, wb uint8) {
		a, okA := fuzzSide(va, ua, wa)
		b, okB := fuzzSide(vb, ub, wb)
		if !okA || !okB {
			t.Skip()
		}
		checkKeys(t, a, b)
		// Dos lados al azar casi nunca son iguales entre unidades: b se deriva
		// también de a, convertido a la unidad de b, para que el par igual sea
		// lo común
		if q, isQuantity := a.(Quantity); isQuantity {
			if converted, ok := q.ConvertTo(fuzzUnits[int(ub)%len(fuzzUnits)]); ok {
				if derived, ok := fuzzSide(converted.Value().String(), ub, wb); ok {
					checkKeys(t, a, derived)
				}
			}
		}
	})
}

// TestKeyOfALongDimensionlessUnitIsCheap: una cantidad sin dimensión cuyo
// divisor reducido supera el de cualquier número dentro de la cota no se
// descompone (code review 028, ronda 1): ningún número la iguala, y tiene su
// clave q1. Un valor de 1000 lugares en /10*99 diez veces tiene divisor 10^1990.
func TestKeyOfALongDimensionlessUnitIsCheap(t *testing.T) {
	unit := strings.Repeat("/10*99", 10)
	value := "0." + strings.Repeat("0", DecimalDigits-1) + "1"
	q := NewQuantityFromDecimal(mustDecimal(value).Value(), unit)
	start := time.Now()
	key, keyed := equalityKey(q)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("the key of 1e-1000 '%s' took %v", unit, elapsed)
	}
	if !keyed || !strings.HasPrefix(key, "q1:") {
		t.Errorf("the key of 1e-1000 '%s' is %.20q (keyed %v), want the q1 form", unit, key, keyed)
	}
}

// TestKeyOfAHostileUnitIsCheap: [pi] con exponentes grandes cuesta a la
// biblioteca un racional exacto enorme (code review 028, ronda 2): una unidad
// fuera del presupuesto o con un valor canónico enorme no tiene clave, y cada
// unidad se lee una vez.
func TestKeyOfAHostileUnitIsCheap(t *testing.T) {
	units := []string{
		"[pi]999.[pi]999.[pi]999",
		strings.Repeat("[pi]99.", 8) + "[pi]99",
		strings.Repeat("m.", 40) + "m",
	}
	for _, unit := range units {
		q := NewQuantityFromDecimal(mustDecimal("1").Value(), unit)
		start := time.Now()
		for range 40 {
			if key, keyed := equalityKey(q); keyed {
				t.Errorf("1 '%.30s…' has a key of %d bytes, want none", unit, len(key))
				break
			}
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("40 keys of 1 '%.30s…' took %v", unit, elapsed)
		}
	}
	// Las unidades de los recursos siguen con clave
	for _, unit := range []string{"mg", "mL/min/{1.73_m2}", "10*3/uL", "[pi]", "Cel", "%"} {
		if _, keyed := equalityKey(NewQuantityFromDecimal(mustDecimal("1").Value(), unit)); !keyed {
			t.Errorf("1 '%s' has no key", unit)
		}
	}
}

// TestKnownLossAnInBudgetUnitIsReadOnce: dentro del presupuesto, una unidad
// como '99. repetida cuesta a la biblioteca un racional exacto enorme, y leerla
// la primera vez lo paga (code review 028, ronda 3; UC-1 en
// docs/upstream-findings.md, pérdida conocida por decisión del usuario,
// 2026-12-02). Lo que se garantiza aquí: no tiene clave, y se lee una sola vez.
// Se usa '99. cuatro veces, que basta para pasar la cota de la recta y cuesta
// milisegundos, no la de dieciséis que cuesta medio segundo.
func TestKnownLossAnInBudgetUnitIsReadOnce(t *testing.T) {
	unit := strings.Repeat("'99.", 3) + "'99"
	if !unitWithinKeyBudget(unit) {
		t.Fatalf("'%s' is outside the budget; the known loss needs a unit within it", unit)
	}
	q := NewQuantityFromDecimal(mustDecimal("1").Value(), unit)
	if _, keyed := equalityKey(q); keyed {
		t.Errorf("1 '%s' has a key, want none (its line is over ucum.MaxCanonicalLineBits)", unit)
	}
	start := time.Now()
	for range 1000 {
		equalityKey(q)
	}
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Errorf("1000 keys of 1 '%s' after the first took %v: the unit is read again", unit, elapsed)
	}
}

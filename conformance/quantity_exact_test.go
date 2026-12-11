package conformance

import (
	"fmt"
	"strings"
	"testing"
)

// Plan 028 (FP-32, FP-31) a nivel de expresión, sobre R4, R4B, R5 y sin modelo.
// Los valores esperados salen de las respuestas medidas de Java (validador HL7
// 6.10.2, plan 028 §1) y del texto de "Quantity Equality": en FHIRPath 2.0.0 la
// comparación se hace "using the most granular unit of either input" y luego
// por decimales; en 3.0.0 "Any commensurable target unit may be chosen". Así
// que ninguna respuesta depende del orden de los operandos.
// Ninguno sale de correr este motor.

const (
	exactJava = "Java (HL7 validator 6.10.2) measured, plan 028 §1"
	exactText = `FHIRPath 2.0.0 Quantity Equality: "The comparison will be made using the most granular unit of either input"; 3.0.0: "Any commensurable target unit may be chosen"`
	p37       = "0.0100000000000000000000000000000000001"
	h34       = "0.0416666666666666666666666666666667"
)

// qeFixture: valueQuantity es 0.0166666666666667 h; referenceRange[i], en orden:
// [0] low 1 min, high el día de 34 lugares; [1] low 1 h; [2] low y high en
// códigos UCUM sin sistema (0.0166666666666667 h y 1 min, que FHIR no mapea a
// palabras de calendario); [3] low 1 %.
var qeFixture = `{"resourceType":"Observation","status":"final","code":{"text":"c"},` +
	`"valueQuantity":{"value":0.0166666666666667,"unit":"h","system":"` + ucumSystem + `","code":"h"},"referenceRange":[` +
	`{"low":{"value":1,"unit":"min","system":"` + ucumSystem + `","code":"min"},"high":{"value":` + h34 + `,"unit":"d","system":"` + ucumSystem + `","code":"d"}},` +
	`{"low":{"value":1,"unit":"h","system":"` + ucumSystem + `","code":"h"}},` +
	`{"low":{"value":0.0166666666666667,"unit":"h"},"high":{"value":1,"unit":"min"}},` +
	`{"low":{"value":1,"unit":"%","system":"` + ucumSystem + `","code":"%"}}]}`

const (
	qeValue = "Observation.valueQuantity"
	qeMin   = "Observation.referenceRange[0].low"
	qeDay34 = "Observation.referenceRange[0].high"
	qeHour  = "Observation.referenceRange[1].low"
	qeUcumH = "Observation.referenceRange[2].low"
	qeUcumM = "Observation.referenceRange[2].high"
	qePct   = "Observation.referenceRange[3].low"
)

// qeRounding: x contra y; sign es el orden exacto de x contra y (1 si x es
// mayor), que sale de la aritmética exacta que pide el texto.
var qeRounding = []struct {
	name, resource, x, y string
	sign                 int
	cite                 string
}{
	{"hours against a minute", qeFixture, qeValue, qeMin, 1, exactJava + ": 0.0166666666666667 hours <= 1 minute is false, 1 minute < 0.0166666666666667 hours is true"},
	{"an hour against the 34-place day", qeFixture, qeHour, qeDay34, -1, exactJava + ": 1 'h' = 0.041…67 'd' is false both ways; in hours the day is 1.0000000000000000000000000000000008"},
	{"UCUM h against min", qeFixture, qeUcumH, qeUcumM, 1, exactText + ": in minutes, 0.0166666666666667 h is 1.000000000000002"},
	{"percent against 37 places", qeFixture, qePct, "(" + p37 + ")", -1, exactJava + ": 1 '%' = 0.0100…001 is false both ways"},
}

func orderWant(sign int, op string) string {
	var holds bool
	switch op {
	case "<":
		holds = sign < 0
	case "<=":
		holds = sign <= 0
	case ">":
		holds = sign > 0
	case ">=":
		holds = sign >= 0
	}
	return boolWant(holds)
}

// TestRoundingRowsInResources: cada fila del redondeo, con sus lecturas de un
// recurso, es distinta en los dos sentidos y en cada operación de conjunto.
func TestRoundingRowsInResources(t *testing.T) {
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, p := range qeRounding {
				check := func(expr, want string) {
					t.Helper()
					got, err := evaluateMembership(mode.model, p.resource, expr)
					if err != nil {
						t.Errorf("%s: %s: unexpected error %v", p.name, expr, err)
						return
					}
					if got != want {
						t.Errorf("%s: %s = %s, want %s (%s)", p.name, expr, got, want, p.cite)
					}
				}
				for _, pair := range [][2]string{{p.x, p.y}, {p.y, p.x}} {
					x, y := pair[0], pair[1]
					s := p.sign
					if x == p.y {
						s = -s
					}
					check(x+" = "+y, "[false]")
					check(x+" != "+y, "[true]")
					for _, op := range []string{"<", "<=", ">", ">="} {
						check(x+" "+op+" "+y, orderWant(s, op))
					}
					for _, expr := range membershipCalls(x, y) {
						check(expr, "[false]")
					}
					check("("+x+" | "+y+").count()", "[2]")
					check(x+".union("+y+").count()", "[2]")
					check(x+".combine("+y+").distinct().count()", "[2]")
					check(x+".combine("+y+").isDistinct()", "[true]")
					check(y+".supersetOf("+x+")", "[false]")
				}
			}
		})
	}
}

// TestRoundingAndTruthLiterals: las filas del plan 028 §1 y las verdades que
// no cambian, escritas como literales.
func TestRoundingAndTruthLiterals(t *testing.T) {
	tests := []struct{ expr, want, cite string }{
		{"0.0166666666666667 hours <= 1 minute", "[false]", exactJava},
		{"1 minute < 0.0166666666666667 hours", "[true]", exactJava},
		{"0.0166666666666667 hours >= 1 minute", "[true]", exactJava},
		{"0.0166666666666667 hours = 1 minute", "[false]", exactJava},
		{"1 minute = 0.0166666666666667 hours", "[false]", exactJava},
		{h34 + " 'd' = 1 'h'", "[false]", exactJava},
		{"1 'h' = " + h34 + " 'd'", "[false]", exactJava},
		{"1 '%' = " + p37, "[false]", exactJava},
		{p37 + " = 1 '%'", "[false]", exactJava},
		{"(1 'h' | " + h34 + " 'd').count()", "[2]", exactJava},
		{"(" + h34 + " 'd' | 1 'h').count()", "[2]", exactJava},
		{"(1 minute | 0.0166666666666667 hours).count()", "[2]", exactJava},
		{"(0.0166666666666667 hours | 1 minute).count()", "[2]", exactJava},
		// la tabla de calendario del texto da 1 año = 12 meses exactos; Java deja
		// vacío este par, y este motor lo decide por la tabla (fuera de 028)
		{"1 month = 0.0833333333333333 year", "[false]", "FHIRPath 3.0.0 calendar table: 1 year is exactly 12 months"},
		{"0.0833333333333333 year = 1 month", "[false]", "same"},
		{"1 'cm' = 10.0 'mm'", "[true]", exactText},
		{"10.0 'mm' = 1 'cm'", "[true]", exactText},
		{"1 'cm' = 1 'm'", "[false]", exactText},
		{"1 'cm' < 1 'm'", "[true]", exactText},
		{"1 week = 1 'wk'", "[true]", `FHIRPath 3.0.0: 1 week = 1 'wk' is true`},
		{"1 'wk' = 1 week", "[true]", "same"},
		{"1 second = 1 's'", "[true]", `FHIRPath 3.0.0: 1 second = 1 's' is true`},
		{"37 'Cel' = 310.15 'K'", "[true]", exactJava},
		{"310.15 'K' = 37 'Cel'", "[true]", exactJava},
		{"37 'Cel' <= 310.15 'K'", "[true]", exactJava},
		{"37 'Cel' >= 310.15 'K'", "[true]", exactJava},
		{"500 '%' = 5", "[true]", exactJava},
		{"5 = 500 '%'", "[true]", exactJava},
		{"1 'g' = 1000 'mg'", "[true]", exactJava},
		{"1000 'mg' = 1 'g'", "[true]", exactJava},
		{"1 year = 12 months", "[true]", "FHIRPath 3.0.0 calendar table"},
		{"12 months = 1 year", "[true]", "same"},
		{"1 year = 365 days", "[true]", "same"},
		{"365 days = 1 year", "[true]", "same"},
		{"365 days = 365 'd'", "[true]", exactJava},
		{"365 'd' = 365 days", "[true]", exactJava},
	}
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, tt := range tests {
				got, err := evaluateMembership(mode.model, qeFixture, tt.expr)
				if err != nil {
					t.Errorf("%s: unexpected error %v", tt.expr, err)
					continue
				}
				if got != tt.want {
					t.Errorf("%s = %s, want %s (%s)", tt.expr, got, tt.want, tt.cite)
				}
			}
			// "calendar durations and definite quantity durations above seconds are
			// considered unequal": false or empty, never true
			for _, expr := range []string{"1 year = 1 'a'", "1 'a' = 1 year", "1 year = 365 'd'", "365 'd' = 1 year"} {
				got, err := evaluateMembership(mode.model, qeFixture, expr)
				if err != nil {
					t.Errorf("%s: unexpected error %v", expr, err)
				} else if got == "[true]" {
					t.Errorf("%s = [true], want false or empty (FHIRPath 3.0.0 Quantity Equality)", expr)
				}
			}
		})
	}
}

// qeLargeFixture: n rangos con un low en mg distinto cada uno, y al final 1 h,
// el día de 34 lugares y 60 min, que es igual a 1 h.
func qeLargeFixture(n int) string {
	var b strings.Builder
	b.WriteString(`{"resourceType":"Observation","status":"final","code":{"text":"c"},"referenceRange":[`)
	for i := range n {
		fmt.Fprintf(&b, `{"low":{"value":%d,"unit":"mg","system":"%s","code":"mg"}},`, i+100, ucumSystem)
	}
	fmt.Fprintf(&b, `{"low":{"value":1,"unit":"h","system":"%[1]s","code":"h"}},`+
		`{"low":{"value":%[2]s,"unit":"d","system":"%[1]s","code":"d"}},`+
		`{"low":{"value":60,"unit":"min","system":"%[1]s","code":"min"}}]}`, ucumSystem, h34)
	return b.String()
}

// TestRoundingPairsThroughTheIndex: con la colección sobre el umbral del índice
// (32), la hora, el día de 34 lugares y los 60 minutos dan dos elementos, no
// tres ni uno: 60 min es igual a 1 h, y el día de 34 lugares no lo es.
func TestRoundingPairsThroughTheIndex(t *testing.T) {
	for _, mode := range membershipModes() {
		for _, n := range []int{10, 31, 40} {
			t.Run(fmt.Sprintf("%s/%d fillers", mode.name, n), func(t *testing.T) {
				fixture := qeLargeFixture(n)
				all := "Observation.referenceRange.low"
				hour := fmt.Sprintf("Observation.referenceRange[%d].low", n)
				day := fmt.Sprintf("Observation.referenceRange[%d].low", n+1)
				sixty := fmt.Sprintf("Observation.referenceRange[%d].low", n+2)
				for expr, want := range map[string]string{
					all + ".distinct().count()":             fmt.Sprintf("[%d]", n+2),
					"(" + all + " | " + all + ").count()":   fmt.Sprintf("[%d]", n+2),
					all + ".isDistinct()":                   "[false]",
					hour + " in " + all:                     "[true]",
					day + " in " + all:                      "[true]",
					all + ".exclude(" + hour + ").count()":  fmt.Sprintf("[%d]", n+1),
					all + ".exclude(" + sixty + ").count()": fmt.Sprintf("[%d]", n+1),
					all + ".exclude(" + day + ").count()":   fmt.Sprintf("[%d]", n+2),
					// intersect: "Duplicate items will be eliminated by this
					// function": la hora y los 60 minutos son un solo elemento
					all + ".intersect(" + sixty + ").count()":  "[1]",
					hour + " = " + sixty:                       "[true]",
					hour + " = " + day:                         "[false]",
					day + " = " + hour:                         "[false]",
					sixty + " = " + day:                        "[false]",
					day + " in (" + hour + " | " + sixty + ")": "[false]",
					// Dentro de where, una ruta se evalúa sobre $this: el día se
					// nombra desde %context
					all + ".where($this = %context." + strings.TrimPrefix(day, "Observation.") + ").count()": "[1]",
				} {
					got, err := evaluateMembership(mode.model, fixture, expr)
					if err != nil {
						t.Errorf("%s: %v", expr, err)
						continue
					}
					if got != want {
						t.Errorf("%s = %s, want %s (%s; 60 min = 1 h, and the 34-place day is neither)", expr, got, want, exactJava)
					}
				}
			})
		}
	}
}

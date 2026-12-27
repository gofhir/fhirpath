package main

import "testing"

// Plan 045 (T4): las filas de la batería collection-equivalence contra la
// respuesta de este motor, escrita a mano antes de correr nada. FHIRPath 2.0.0
// y 3.0.0: "Each item must be equivalent. Comparison is not order dependent":
// true si los ítems de los dos lados se emparejan uno a uno.
//
// Emparejamientos (los decimales se redondean al menos preciso, sin ceros
// finales, la mitad lejos del cero):
//   - g/mg: 1 g con 1.4 g (0 lugares) y 1.1 g con 1100 mg (1.1 y 1.1).
//   - (1, 1.4) con (1.4, 0.6): 1-0.6, 1.4-1.4.
//   - (1, 1.4, 1.44) con (1.44, 1.4, 0.6): 1-0.6, 1.4-1.4, 1.44-1.44.
//   - (1, 1.4, 1.44) con (1.41, 1.444, 0.6): 1-0.6, 1.4-1.41, 1.44-1.444.
//   - 7 no equivale a 1 ni a 1.4: sin emparejamiento, en los dos sentidos.
//   - 1, 1, 2 contra 1, 2, 2: un 1 queda sin pareja.
//   - -1.5 a 0 lugares es -2, no -1: sin emparejamiento.
//   - [1.0, 1.1] con [1.1, 1.2]: 1.0-1.2, 1.1-1.1. [1, 1.4] con [1, 0.6]:
//     1-0.6, 1.4-1.
//   - 1 g y 1000 mg repetidas: la misma cantidad (FP-49); 1 mg y 1 Mg no.
func TestTheCollectionEquivalenceBatteryRowsAreTheRuleAnswers(t *testing.T) {
	want := map[string]string{
		"(1 'g').combine(1.1 'g') ~ (1100 'mg').combine(1.4 'g')":               "true",
		"(1.1 'g').combine(1 'g') ~ (1100 'mg').combine(1.4 'g')":               "true",
		"(1100 'mg').combine(1.4 'g') ~ (1 'g').combine(1.1 'g')":               "true",
		"(1 'g').combine(1.1 'g') !~ (1100 'mg').combine(1.4 'g')":              "false",
		"(1).combine(1.4) ~ (1.4).combine(0.6)":                                 "true",
		"(1).combine(1.4).combine(1.44) ~ (1.44).combine(1.4).combine(0.6)":     "true",
		"(1).combine(1.4).combine(1.44) ~ (1.41).combine(1.444).combine(0.6)":   "true",
		"(1).combine(1.4) ~ (1.4).combine(7)":                                   "false",
		"(1.4).combine(7) ~ (1).combine(1.4)":                                   "false",
		"(1).combine(2) ~ (2).combine(1)":                                       "true",
		"('a').combine('b') ~ ('B').combine('A')":                               "true",
		"1.combine(1).combine(2) ~ 1.combine(2).combine(2)":                     "false",
		"(-1).combine(2) ~ (2).combine(-1.5)":                                   "false",
		"Observation.referenceRange[0].low ~ Observation.component[0].low":      "true",
		"Observation.component[0].low ~ Observation.referenceRange[0].low":      "true",
		"Observation.referenceRange[1].low ~ Observation.referenceRange[2].low": "true",
		"Device.property[0] ~ Device.property[1]":                               "true",
		"Device.property[2] ~ Device.property[3]":                               "false",
		"Device.property[0].valueQuantity ~ Device.property[1].valueQuantity":   "true",
	}

	cases, err := loadBattery("batteries/collection-equivalence/battery.tsv", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range cases {
		wantText, ok := want[c.Expression]
		if !ok {
			t.Errorf("%s (%s): no expected answer", c.Expression, c.version)
			continue
		}
		got := evaluateHere(c.testCase)
		if got.Error != "" || len(got.Results) != 1 || got.Results[0] != wantText {
			t.Errorf("%s (%s) = %.70v (%s), want [%s]", c.Expression, c.version, got.Results, got.Error, wantText)
		}
		seen[c.Expression+"\x00"+c.version] = true
	}
	// cada respuesta esperada tiene su fila en R4 y en R5
	if len(seen) != 2*len(want) {
		t.Errorf("%d rows checked, want %d (every expected answer in R4 and R5)", len(seen), 2*len(want))
	}
}

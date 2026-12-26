package main

import "testing"

// Plan 041 (T4): las filas de la batería computed-places contra la respuesta de
// este motor, escrita a mano de las reglas del plan (H1-H4) y de los lugares
// escritos de cada operando antes de correr nada, y comparada byte a byte (no
// por threeWayValue, que iguala 3.00 con 3):
//   - H1: una suma, resta o producto se escribe con la escala que lleva;
//   - H2: un cociente que termina es exacto, a la escala preferida scale(a) -
//     scale(b) con piso 0, subida a los lugares que lo contienen;
//   - H3: un cociente que no termina, a 16 lugares;
//   - H4: sum, avg, round, abs y mod con la escala del plan (§4a).
//
// Las respuestas de fhirpath.js 5.2.0 y del validador HL7 6.10.2 por fila están
// en el plan 041 §5 y no se comparan aquí.
func TestTheComputedPlacesBatteryRowsAreTheRuleAnswers(t *testing.T) {
	want := map[string]string{
		"(1.50 * 2).toString()":                    "3.00",
		"(1.0 + 2.00).toString()":                  "3.00",
		"(0.00 - 0.00).toString()":                 "0.00",
		"(1.0 / 4).toString()":                     "0.25",
		"(2.0 / 2).toString()":                     "1.0",
		"(4 / 2).toString()":                       "2",
		"(2 / 2.00).toString()":                    "1",
		"(100 / 8.00).toString()":                  "12.5",
		"(1.50 / 2).toString()":                    "0.75",
		"(1 / 3).toString()":                       "0.3333333333333333",
		"(1.0 / 3).toString()":                     "0.3333333333333333",
		"(1 / 131072).toString()":                  "0.00000762939453125",
		"(1 / 0.50).toString()":                    "2",
		"(2.0 'mg' / 2).toString()":                "1.0 'mg'",
		"(1.50 'mg' * 2).toString()":               "3.00 'mg'",
		"(1.2 / 1.8 = 0.67).toString()":            "false",
		"(1.2 / 1.8 ~ 0.67).toString()":            "true",
		"(1.50 * 2).precision()":                   "2",
		"(1.0 / 4).precision()":                    "2",
		"(2.0 / 2).precision()":                    "1",
		"(4 / 2).precision()":                      "0",
		"(1 / 3).precision()":                      "16",
		"(1.50 / 2).precision()":                   "2",
		"(1 / 131072).precision()":                 "17",
		"(2 / 4).precision()":                      "1",
		"(1.50 * 2).lowBoundary().toString()":      "2.99500000",
		"(0.00 - 0.00).lowBoundary().toString()":   "-0.00500000",
		"(2.0 / 2).lowBoundary().toString()":       "0.95000000",
		"(4 / 2).lowBoundary().toString()":         "1.50000000",
		"(1.0 | 2.00).sum().toString()":            "3.00",
		"(5.5 | 4.7 | 4.8).avg().toString()":       "5.0",
		"(5.5 | 4.7 | 4.8).avg().precision()":      "1",
		"1.combine(2).combine(2).avg().toString()": "1.6666666666666667",
		"(1.0).round(2).toString()":                "1.00",
		"(2.00).abs().toString()":                  "2.00",
		"(4.00 mod 2.0).toString()":                "0.00",
		"(18 months).toQuantity('a').toString()":   "1.5 'a'",
		// el Decimal mismo, sin toString(): lo que lee value.String() del arnés
		"(1.50 * 2)":         "3.00",
		"(2.0 / 2)":          "1.0",
		"(0.00 - 0.00)":      "0.00",
		"(1.0).round(2)":     "1.00",
		"(1.0 | 2.00).sum()": "3.00",
	}

	cases, err := loadBattery("batteries/computed-places/battery.tsv", t.TempDir())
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
		key := c.Expression + "\x00" + c.version
		if seen[key] {
			t.Errorf("%s (%s) appears twice in the battery", c.Expression, c.version)
		}
		seen[key] = true
	}
	// cada respuesta esperada tiene su fila en R4 y en R5
	if len(seen) != 2*len(want) {
		t.Errorf("%d rows checked, want %d (every expected answer in R4 and R5)", len(seen), 2*len(want))
	}
}

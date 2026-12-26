package main

import "testing"

// Plan 043 (T4): las filas de la batería quantity-equivalence contra la
// respuesta de este motor, escrita a mano de la regla E1 del plan antes de
// correr nada y comparada byte a byte. E1: ~ entre dos Quantities convierte a la
// unidad menos granular y compara los valores como Decimales, "rounded to the
// precision of the least precise operand. Trailing zeroes after the decimal are
// ignored in determining precision" (FHIRPath 3.0.0, Equivalence); la precisión
// del valor convertido es la de su valor exacto (34 lugares si no termina, la
// política del plan 042); los dos se redondean una vez, la mitad lejos del cero.
//
// Derivaciones (unidad; valor y lugares de cada lado; lugares usados; el par):
//   - 0.5 ~ 1, 2.5 ~ 3: Decimal, 0 lugares; 1 y 1, 3 y 3. 2.5 ~ 2: 3 contra 2.
//   - 30 seconds ~ 1 minute: minute; 1 (0), 0.5 (1); 0; 1 y round(0.5) = 1.
//   - 2.4 m ~ 200 cm: m; 2.4 (1), 2 (0); 0; 2 y 2. 2.6 m: 3 contra 2.
//   - 1 m ~ 140 cm, 1.0 m ~ 140 cm: m; 1 (0), 1.4 (1); 0; 1 y 1.
//   - 1.1 g ~ 1000 mg: g; 1.1 (1), 1 (0); 0; 1 y 1. 1.1 g ~ 1001 mg: 1.1 (1),
//     1.001 (3); 1; 1.1 contra 1.0.
//   - 1.501 kg ~ 1500 g: kg; 1.501 (3), 1.5 (1); 1; 1.5 y 1.5.
//   - 4.041 g ~ 4040 mg: g; 4.041 (3), 4.04 (2); 2; 4.04 y 4.04.
//   - 4 g ~ 4040 mg: g; 4 (0), 4.04 (2); 0; 4 y 4. 4 g ~ 4600 mg: 4 contra 5.
//   - 2.1 cm ~ 21 mm: cm; 2.1 (1), 2.1 (1); 1; 2.1 y 2.1. 21 mm ~ 2 cm: cm;
//     2 (0), 2.1 (1); 0; 2 y 2.
//   - 1 [in_i] ~ 2.5 cm: [in_i]; 1 (0), 125/127 (34); 0; 1 y 1.
//   - 23 Cel ~ 73.4 [degF]: Cel; 23 (0), 23 exacto (0); 0; 23 y 23.
//   - 1 year ~ 11 months: year; 1 (0), 11/12 (34); 0; 1 y 1.
//   - 0.919 years ~ 11 months: year; 0.919 (3), 11/12 (34); 3; 0.919 contra 0.917.
//   - 1 [in_i] ~ 0.026 m: m; 0.026 (3), 0.0254 (4); 3; 0.026 contra 0.025.
//   - 273.1 K ~ 0 Cel: K (la izquierda); 273.1 (1), 273.15 (2); 1; 273.1 contra
//     273.2. 0 Cel ~ 273.1 K: Cel; 0 (0), -0.05 (2); 0; 0 y round(-0.05) = 0.
//   - 8 cm ~ 3.15 [in_i]: [in_i]; 3.15 (2), 400/127 (34); 2; 3.15 y 3.15.
//   - 12 mo ~ 1.4 years: year; 1.4 (1), 1 (0); 0; round(1.4) = 1 y 1.
//   - 1 month ~ 0.08333333333333331 years: year; 17 lugares, 1/12 (34); 17; ...331
//     contra ...333.
//
// Las respuestas de fhirpath.js y del validador HL7 por fila están en el plan
// 043 §5 y no se comparan aquí.
func TestTheQuantityEquivalenceBatteryRowsAreTheRuleAnswers(t *testing.T) {
	want := map[string]string{
		"(0.5 ~ 1)":                             "true",
		"(2.5 ~ 2)":                             "false",
		"(2.5 ~ 3)":                             "true",
		"(30 seconds ~ 1 minute)":               "true",
		"(30 's' ~ 1 'min')":                    "true",
		"(2.4 'm' ~ 200 'cm')":                  "true",
		"(200 'cm' ~ 2.4 'm')":                  "true",
		"(2.6 'm' ~ 200 'cm')":                  "false",
		"(1 'm' ~ 140 'cm')":                    "true",
		"(1.0 'm' ~ 140 'cm')":                  "true",
		"(1.1 'g' ~ 1000 'mg')":                 "true",
		"(1000 'mg' ~ 1.1 'g')":                 "true",
		"(1.1 'g' ~ 1001 'mg')":                 "false",
		"(1.501 'kg' ~ 1500 'g')":               "true",
		"(4.041 'g' ~ 4040 'mg')":               "true",
		"(4 'g' ~ 4040 'mg')":                   "true",
		"(4040 'mg' ~ 4 'g')":                   "true",
		"(4 'g' ~ 4600 'mg')":                   "false",
		"(2.1 'cm' ~ 21 'mm')":                  "true",
		"(21 'mm' ~ 2 'cm')":                    "true",
		"(1 '[in_i]' ~ 2.5 'cm')":               "true",
		"(23 'Cel' ~ 73.4 '[degF]')":            "true",
		"(1 year ~ 11 months)":                  "true",
		"(0.919 years ~ 11 months)":             "false",
		"(1 '[in_i]' ~ 0.026 'm')":              "false",
		"(273.1 'K' ~ 0 'Cel')":                 "false",
		"(0 'Cel' ~ 273.1 'K')":                 "true",
		"(8 'cm' ~ 3.15 '[in_i]')":              "true",
		"(12 'mo' ~ 1.4 years)":                 "true",
		"(1 month ~ 0.08333333333333331 years)": "false",
	}

	cases, err := loadBattery("batteries/quantity-equivalence/battery.tsv", t.TempDir())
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

package main

import "testing"

// Plan 042 (T4): las filas de la batería calendar-conversion contra la respuesta
// de este motor, escrita a mano de las reglas del plan antes de correr nada y
// comparada byte a byte:
//   - D1: una conversión que termina en a lo más 1000 lugares es exacta;
//   - D2: una que no termina se escribe a 34 lugares, empates lejos del cero;
//   - D3: ~ redondea una sola vez el valor exacto convertido, a la precisión que
//     el motor ya define (CONFORMANCE.md, "~ between two quantities");
//   - 3.0.0, Date/Time Arithmetic: 1 year = 12 months o 365 days, 1 month = 30
//     days, 1 week = 7 days, 1 day = 24 hours, 1 hour = 60 minutes, 1 minute = 60
//     seconds, 1 second = 1000 milliseconds.
//
// Las respuestas de fhirpath.js y del validador HL7 por fila están en el plan 042
// §5 y no se comparan aquí.
func TestTheCalendarConversionBatteryRowsAreTheRuleAnswers(t *testing.T) {
	want := map[string]string{
		"(0.000000000000000001 minute + 1 second).toString()":                       "1.00000000000000006 second",
		"(0.000000000000000001 minute = 0.00000000000000006 second)":                "true",
		"(1 second + 1 minute).toString()":                                          "61 second",
		"(1.5 minute + 1 second).toString()":                                        "91 second",
		"(1.0 minute + 1 second).toString()":                                        "61 second",
		"(1 day + 0.0000001 second).toString()":                                     "86400.0000001 second",
		"(1 year + 1 month).toString()":                                             "13 month",
		"(1.5 year + 1 month).toString()":                                           "19 month",
		"(1 week + 1 day).toString()":                                               "8 day",
		"(1 second + 1 millisecond).toString()":                                     "1001 millisecond",
		"(1 minute = 60 seconds)":                                                   "true",
		"(1 second ~ 0.0166666666666667 minute)":                                    "true",
		"(0.000000000000000001 hour + 1 second).toString()":                         "1.0000000000000036 second",
		"(0.0000000000000000001 day + 1 millisecond).toString()":                    "1.00000000000864 millisecond",
		"(29.999999999999999999 seconds ~ 1 minute)":                                "false",
		"(1 minute ~ 29.999999999999999999 seconds)":                                "false",
		"(29.999999999999999999999999999999999999 seconds ~ 1 minute)":              "false",
		"(1 minute ~ 29.999999999999999999999999999999999999 seconds)":              "false",
		"(29.999999999999999999999999999999999999 's' ~ 1 'min')":                   "false",
		"(1 'min' ~ 29.999999999999999999999999999999999999 's')":                   "false",
		"(30 seconds ~ 1 minute)":                                                   "true",
		"(1 minute ~ 30 seconds)":                                                   "true",
		"(-30 seconds ~ -1 minute)":                                                 "true",
		"(-1 minute ~ -30 seconds)":                                                 "true",
		"(150 seconds ~ 2 minutes)":                                                 "false",
		"(2 minutes ~ 150 seconds)":                                                 "false",
		"(150 seconds ~ 3 minutes)":                                                 "true",
		"(3 minutes ~ 150 seconds)":                                                 "true",
		"(0.000000000000000001 minute ~ 0.00000000000000006 second)":                "true",
		"(0.00000000000000006 second ~ 0.000000000000000001 minute)":                "true",
		"(1 year ~ 12 months)":                                                      "true",
		"(12 months ~ 1 year)":                                                      "true",
		"(1 year ~ 11 months)":                                                      "true",
		"(11 months ~ 1 year)":                                                      "true",
		"(1 second).toQuantity('minute').toString()":                                "0.0166666666666666666666666666666667 minute",
		"(10 months).toQuantity('year').toString()":                                 "0.8333333333333333333333333333333333 year",
		"(1 's').toQuantity('min').toString()":                                      "0.0166666666666666666666666666666667 'min'",
		"(0.000000000000000001 minute).toQuantity('second').toString()":             "0.00000000000000006 second",
		"(0.000000000000000001 minute).combine(1 second).sum().toString()":          "1.00000000000000006 second",
		"(0.000000000000000000000000000000000001 'min').toQuantity('s').toString()": "0.00000000000000000000000000000000006 's'",
		"(180 'deg').toQuantity('rad').toString()":                                  "3.1415926535897932384626433832795028841971693993751058209749445923 'rad'",
	}

	cases, err := loadBattery("batteries/calendar-conversion/battery.tsv", t.TempDir())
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

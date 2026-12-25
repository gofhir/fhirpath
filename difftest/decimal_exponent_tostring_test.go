package main

import (
	"regexp"
	"strings"
	"testing"
)

// Plan 039 (T5): las filas toString() de la batería decimal-exponent, contra
// la respuesta que dicen 2.0.0 ("(\\+|-)?\d+(.\d+)?") y 3.0.0 ("(-)?#0.0#",
// "3.14.toString() returns 3.14"), escrita a mano de los dígitos de cada valor
// antes de correr nada y comparada byte a byte: no pasa por threeWayValue, que
// iguala 15.0 con 15 y 1.5e20 con 1.5e2 (trimZeros). El motor da la forma plana
// con los lugares del valor (150, 15.0); fuera del rango, el texto (plan 010).
//
// fhirpath.js 5.2.0 escribe un número JavaScript (150 para 1.5e2, y 15 para
// 1.50e1, sin los lugares) y HL7 6.10.2 escribe el texto (1.5e2): ambos se
// registran en docs/upstream-findings.md y no se comparan aquí.
func TestTheDecimalExponentBatteryToStringRowsAreThePlainForm(t *testing.T) {
	zeros := func(n int) string { return strings.Repeat("0", n) }
	// o.json, component[i].valueQuantity.value, en el orden de la cabecera de la batería
	component := []string{
		"150", "150", "100", "100", "0." + zeros(16) + "1", "0.015", "150", "1.0", "1.5", "0", "-150", "12.34",
		"150" + zeros(18), "0." + zeros(19) + "25", "150", "0.150", "0", "0.000", "-0.10", "0.010",
		"1e-1001",          // fuera del rango: su texto
		"1." + zeros(1001), // sin exponente: su texto
		"0." + zeros(1000), // 0e-2000, un cero tomado al borde del rango
		"1e-2147483648",    // fuera del rango, aunque el exponente sea el menor de int32: su texto
		"0." + zeros(7) + "1", "150", "0." + zeros(6) + "250",
	}
	// r.json, prediction[i].probabilityDecimal
	prediction := []string{"150", "0.150", "100", "0.25"}

	rows := regexp.MustCompile(`^(?:Observation\.component\[(\d+)\]\.value\.value|RiskAssessment\.prediction\[(\d+)\]\.probability)\.toString\(\)$`)
	cases, err := loadBattery("batteries/decimal-exponent/battery.tsv", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	pairs := map[string]bool{}
	for _, c := range cases {
		m := rows.FindStringSubmatch(c.Expression)
		if m == nil {
			continue
		}
		var want []string
		index := func(s string, table []string) {
			n := 0
			for _, r := range s {
				n = n*10 + int(r-'0')
			}
			if n >= len(table) {
				t.Fatalf("%s: no expected answer for index %d", c.Expression, n)
			}
			if table[n] != "" {
				want = []string{table[n]}
			}
		}
		if m[1] != "" {
			index(m[1], component)
		} else {
			index(m[2], prediction)
		}
		got := evaluateHere(c.testCase)
		if got.Error != "" || len(got.Results) != len(want) || len(want) == 1 && got.Results[0] != want[0] {
			t.Errorf("%s (%s) = %.70v (%s), want %.70v", c.Expression, c.version, got.Results, got.Error, want)
		}
		key := c.Expression + "\x00" + c.version
		if pairs[key] {
			t.Errorf("%s (%s) appears twice in the battery", c.Expression, c.version)
		}
		pairs[key] = true
		checked++
	}
	// cada expresión en R4 y en R5, una vez
	for key := range pairs {
		expr, _, _ := strings.Cut(key, "\x00")
		if !pairs[expr+"\x004.0.1"] || !pairs[expr+"\x005.0.0"] {
			t.Errorf("%s lacks its R4 or its R5 row", expr)
		}
	}
	// 27 componentes y 4 predicciones, cada uno en R4 y en R5
	if checked != 2*(len(component)+len(prediction)) {
		t.Errorf("%d toString() rows checked, want %d", checked, 2*(len(component)+len(prediction)))
	}
}

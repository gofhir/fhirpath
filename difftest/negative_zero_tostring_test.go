package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Plan 040 (T4): las filas de la batería negative-zero contra la respuesta de
// cada ruta, escrita a mano de los textos escritos antes de correr nada y
// comparada byte a byte (no por threeWayValue, que iguala 0.0 con 0):
//   - un cero negado (literal, doble negación, iif, aggregate con semilla) no
//     lleva signo y conserva los lugares escritos; uno calculado escribe los
//     lugares que lleva (0.00, plan 041, H1);
//   - un cero escrito con signo en un recurso conserva su texto en el decimal y
//     en el valor de un Quantity; el Quantity entero escribe sin signo.
//
// Las respuestas de fhirpath.js 5.2.0 y del validador HL7 6.10.2 por fila, o
// su negativa, están en el plan 040 §5 y no se comparan aquí.
func TestTheNegativeZeroBatteryToStringRowsAreTheRouteAnswers(t *testing.T) {
	want := map[string]string{
		"(-0.0).toString()":                       "0.0",
		"(-0.00).toString()":                      "0.00",
		"(-0).toString()":                         "0",
		"(-(-0.0)).toString()":                    "0.0",
		"(-(0.00)).toString()":                    "0.00",
		"iif(true, -0.00, 1).toString()":          "0.00",
		"(1).aggregate($total, -0.00).toString()": "0.00",
		"(-(0.00).sum()).toString()":              "0.00",
		"(-(0.00 - 0.00)).toString()":             "0.00",
		"(-0.0 'mg').toString()":                  "0.0 'mg'",
		"(-0.5).toString()":                       "-0.5",
	}
	written := []string{"-0.0", "-0", "-0.00", "0.00"}
	negated := []string{"0.0", "0", "0.00", "0.00"}
	for i := range written {
		ext := fmt.Sprintf("Patient.extension[%d].value", i)
		comp := fmt.Sprintf("Observation.component[%d].value", i)
		want[ext+".toString()"] = written[i]
		want["(-"+ext+").toString()"] = negated[i]
		want["(-(-"+ext+")).toString()"] = negated[i]
		want["iif(true, -"+ext+", 1).toString()"] = negated[i]
		want[comp+".value.toString()"] = written[i]
		want["(-"+comp+".value).toString()"] = negated[i]
		want[comp+".toString()"] = negated[i] + " 'mg'"
	}

	cases, err := loadBattery("batteries/negative-zero/battery.tsv", t.TempDir())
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

// writeZeroBattery escribe una batería de una fila cuya respuesta es "0.00".
func writeZeroBattery(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.json"), []byte(`{"resourceType":"Patient"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	battery := filepath.Join(dir, "b.tsv")
	if err := os.WriteFile(battery, []byte("p.json\t(0.00).toString()\t4.0.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return battery
}

// withRaw pone -raw durante la prueba.
func withRaw(t *testing.T, on bool) {
	t.Helper()
	old := rawAnswers
	rawAnswers = on
	t.Cleanup(func() { rawAnswers = old })
}

// sameRaw distingue 0.00 de 0, que sameThreeWay iguala.
func TestSameRawTellsDecimalSpellingsApart(t *testing.T) {
	java := func(line string) answer {
		return answer{Results: splitJavaLine(line), javaLine: line, isJava: true}
	}
	here := func(items ...string) answer { return answer{Results: items} }
	for _, tc := range []struct {
		name       string
		a, b       answer
		raw, three bool
	}{
		{"0.00 against 0", here("0.00"), here("0"), false, true},
		{"0.00 against 0.0, Java", here("0.00"), java("0.0"), false, true},
		{"the same spelling", here("0.00"), here("0.00"), true, true},
		{"the same spelling, Java", here("0.00"), java("0.00"), true, true},
		{"a comma inside an item, Java", here("a,b", "c"), java("a,b,c"), true, true},
		{"two errors", answer{Error: "x"}, answer{Error: "y"}, true, true},
		{"an error against an answer", answer{Error: "x"}, here("0"), false, false},
		{"an empty line against none", here(), java(""), true, true},
	} {
		if got := sameRaw(tc.a, tc.b); got != tc.raw {
			t.Errorf("%s: sameRaw = %v, want %v", tc.name, got, tc.raw)
		}
		if got := sameThreeWay(tc.a, tc.b); got != tc.three {
			t.Errorf("%s: sameThreeWay = %v, want %v", tc.name, got, tc.three)
		}
	}
}

// Con -raw, la batería agrupa por igualdad exacta: 0.00 de este motor contra 0 de
// fhirpath.js difieren; sin -raw se igualan. Y -raw imprime una línea cruda por
// caso: sin ella (la bandera apagada) la prueba falla.
func TestRawModeGroupsByExactAnswersAndPrintsEachOne(t *testing.T) {
	engines := &stubEngines{}
	engines.install(t)
	evaluateJS = func(cases []testCase) (map[string]answer, error) {
		out := map[string]answer{}
		for _, c := range cases {
			out[c.ID] = answer{ID: c.ID, Results: []string{"0"}}
		}
		return out, nil
	}
	run := func(raw bool) string {
		withRaw(t, raw)
		out, err := captureOutput(t, func() error { return runBattery(writeZeroBattery(t), "", "", 1, true) })
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	plain, raw := run(false), run(true)
	if !strings.Contains(plain, "1 agree") || strings.Contains(plain, "raw ") {
		t.Errorf("without -raw, 0.00 and 0 agree and no raw line is printed:\n%s", plain)
	}
	if !strings.Contains(raw, "0 agree") || !strings.Contains(raw, "this engine and fhirpath.js differ") {
		t.Errorf("with -raw, 0.00 and 0 differ:\n%s", raw)
	}
	if !strings.Contains(raw, "\there: [\"0.00\"]\tfhirpath.js: [\"0\"]\n") {
		t.Errorf("with -raw, the raw answers of both engines are printed:\n%s", raw)
	}
	if strings.Contains(raw, "Java:") {
		t.Errorf("Java did not run and its answer must be left out:\n%s", raw)
	}
}

// Con jar, cada línea cruda lleva la respuesta de Java, y la de un jar sin fijar
// lleva su marca.
func TestRawLinesCarryTheJavaAnswerAndTheUnpinnedMark(t *testing.T) {
	dir := t.TempDir()
	_, pin := fakeJar(t, dir, []byte("pinned"))
	withPin(t, pin)
	other := filepath.Join(dir, "newer.jar")
	if err := os.WriteFile(other, []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	engines := &stubEngines{}
	engines.install(t)
	digest := digestFile(t, other)
	withRaw(t, true)
	out, err := captureOutput(t, func() error {
		return runBattery(writeZeroBattery(t), other, "sha256:"+digest, 1, true)
	})
	if err != nil {
		t.Fatal(err)
	}
	marker := "[UNPINNED sha256:" + digest[:12] + "]"
	found := 0
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "raw b.tsv") {
			continue
		}
		found++
		if !strings.HasPrefix(line, marker+" raw ") || !strings.Contains(line, "\tJava: line \"false\"") {
			t.Errorf("raw line without its mark or its Java answer: %q", line)
		}
	}
	if found != 1 {
		t.Errorf("%d raw lines, want 1:\n%s", found, out)
	}
}

// Una lista con un elemento "a, b" y una con dos, "a" y "b", se imprimen
// distintas; la línea de Java sale tal como llegó.
func TestRawLineTellsOneItemWithACommaFromTwo(t *testing.T) {
	c := batteryCase{testCase: testCase{ID: "b.tsv:1", Expression: "x"}, version: "4.0.1"}
	one, two := answer{Results: []string{"a, b"}}, answer{Results: []string{"a", "b"}}
	java := answer{Results: []string{"a", "b"}, javaLine: "a, b", isJava: true}
	got := rawLine(c, one, two, java, true, "")
	want := "raw b.tsv:1 [4.0.1]\tx\there: [\"a, b\"]\tfhirpath.js: [\"a\",\"b\"]\tJava: line \"a, b\""
	if got != want {
		t.Errorf("rawLine = %q, want %q", got, want)
	}
	if rawText(answer{}) != "[]" || rawText(answer{Error: "boom\nmore"}) != "error: boom" {
		t.Errorf("an empty answer is [] and an error its first line: %q, %q", rawText(answer{}), rawText(answer{Error: "boom\nmore"}))
	}
}

// Ronda 3: la línea de Java "a,b" coincide con ["a,b"] (este motor) y con
// ["a","b"] (fhirpath.js), que discrepan entre sí; el resumen no culpa a un motor:
// el caso iif((-0.00).toString().length() > 1, 'a,b', ('a' | 'b')) con respuestas
// simuladas. Si los dos motores dan la misma lista, Java coincide y es acuerdo.
func TestRawSummaryDoesNotBlameAnEngineForAJavaLineHoldingAComma(t *testing.T) {
	const expr = "iif((-0.00).toString().length() > 1, 'a,b', ('a' | 'b'))"
	run := func(ours, js []string) string {
		engines := &stubEngines{}
		engines.install(t)
		dir := t.TempDir()
		_, pin := fakeJar(t, dir, []byte("pinned"))
		withPin(t, pin)
		jar := filepath.Join(dir, "pinned.jar")
		if err := os.WriteFile(jar, []byte("pinned"), 0o600); err != nil {
			t.Fatal(err)
		}
		evaluateJS = func(cases []testCase) (map[string]answer, error) {
			out := map[string]answer{}
			for _, c := range cases {
				out[c.ID] = answer{ID: c.ID, Results: js}
			}
			return out, nil
		}
		evaluateJava = func(cases []batteryCase, _ string, _ int) (map[string]answer, error) {
			out := map[string]answer{}
			for _, c := range cases {
				out[c.ID] = answer{ID: c.ID, Results: []string{"a", "b"}, javaLine: "a,b", isJava: true}
			}
			return out, nil
		}
		oldHere := evaluateHereFn
		evaluateHereFn = func(c testCase) answer { return answer{ID: c.ID, Results: ours} }
		t.Cleanup(func() { evaluateHereFn = oldHere })
		dirB := t.TempDir()
		if err := os.WriteFile(filepath.Join(dirB, "p.json"), []byte(`{"resourceType":"Patient"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		battery := filepath.Join(dirB, "b.tsv")
		if err := os.WriteFile(battery, []byte("p.json\t"+expr+"\t4.0.1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		withRaw(t, true)
		out, err := captureOutput(t, func() error { return runBattery(battery, jar, "", 1, true) })
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := run([]string{"a,b"}, []string{"a", "b"})
	if !strings.Contains(out, "indeterminate") || strings.Contains(out, "this engine alone differs") || strings.Contains(out, "fhirpath.js alone differs") || strings.Contains(out, "the three differ") {
		t.Errorf("a Java line with a comma matching two arrays must be indeterminate, with no engine blamed:\n%s", out)
	}
	if out := run([]string{"a", "b"}, []string{"a", "b"}); !strings.Contains(out, "1 agree") {
		t.Errorf("two engines with the same list agree with Java's line:\n%s", out)
	}
}

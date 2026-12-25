package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Plan 038 (criterio de salida 2, C3): la respuesta del motor a cada fila de la
// batería oftype-system-type es la que dice expected.tsv, escrita desde las reglas
// del plan (H1-H4: un tipo System distinto de Any no conserva ningún primitivo
// FHIR, y Resource.id y HumanName.id son System.String en R4 y el tipo FHIR id en
// R5), no desde una corrida. Cada expectativa es empty, kept:v1|v2 (los ítems que
// conserva ofType, en orden, como los escribe el fixture), value:N (el entero que
// responde una fila count()) o error:type (un error de tipo, no otro fallo).
func TestTheOfTypeSystemTypeBatteryAnswersAsTheRulesSay(t *testing.T) {
	dir := filepath.Join("batteries", "oftype-system-type")
	cases, err := loadBattery(filepath.Join(dir, "battery.tsv"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var expected [][]string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		text := scanner.Text()
		if strings.TrimSpace(text) == "" || strings.HasPrefix(text, "#") {
			continue
		}
		expected = append(expected, strings.Split(text, "\t"))
	}
	if len(cases) != 620 || len(expected) != len(cases) {
		t.Fatalf("%d battery rows and %d expectations, want 620 of each", len(cases), len(expected))
	}
	for i, c := range cases {
		want := expected[i]
		if len(want) != 4 || want[1] != c.Expression || filepath.Join(dir, want[0]) != c.file || want[2] != c.version {
			t.Fatalf("row %d: the expectation %v is not for %s %s %s", i+1, want, c.file, c.Expression, c.version)
		}
		got := evaluateHere(c.testCase)
		if msg := compareExpected(want[3], got, strings.HasSuffix(c.Expression, ".count()")); msg != "" {
			t.Errorf("%s %s [%s]: %s (answered %s)", c.file, c.Expression, c.version, msg, got.text())
		}
	}
}

// compareExpected devuelve lo que difiere entre una expectativa y una respuesta, o "".
func compareExpected(want string, got answer, count bool) string {
	kind, rest, _ := strings.Cut(want, ":")
	switch kind {
	case "error":
		if !got.failed() {
			return "want an error"
		}
		if !strings.Contains(got.Error, "TypeError") || !strings.Contains(got.Error, "does not resolve to a type") {
			return "want a type error, got another failure"
		}
	case "empty":
		if got.failed() || len(got.Results) != 0 {
			return "want no item"
		}
	case "value":
		if got.failed() || !count || len(got.Results) != 1 || got.Results[0] != rest {
			return "want the count " + rest
		}
	case "kept":
		wantItems := strings.Split(rest, "|")
		if got.failed() || len(got.Results) != len(wantItems) {
			return "want the items " + rest
		}
		for i, item := range wantItems {
			if !sameItem(item, got.Results[i]) {
				return "want the items " + rest
			}
		}
	default:
		return "unknown expectation " + want
	}
	return ""
}

// sameItem compara un valor como se escribe; un objeto como JSON, sin importar el espaciado.
func sameItem(want, got string) bool {
	if strings.HasPrefix(want, "{") {
		var a, b any
		return json.Unmarshal([]byte(want), &a) == nil && json.Unmarshal([]byte(got), &b) == nil && reflect.DeepEqual(a, b)
	}
	return want == got
}

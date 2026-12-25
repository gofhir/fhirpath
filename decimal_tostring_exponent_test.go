package fhirpath_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/funcs"
	"github.com/gofhir/fhirpath/types"
)

// Plan 039, H2: toString() de un decimal escrito con exponente da la forma
// plana (2.0.0 y 3.0.0: la forma String no lleva exponente), pero
// Decimal.String() no cambia: es lo que trace() registra y lo que la medida de
// crecimiento de colecciones cuenta.

func TestTraceKeepsTheTextOfADecimalWrittenWithAnExponent(t *testing.T) {
	recorder := &traceRecorder{}
	previous := funcs.GetTraceLogger()
	funcs.SetTraceLogger(recorder)
	defer funcs.SetTraceLogger(previous)

	doc := []byte(`{"resourceType":"Patient","extension":[{"url":"http://example.org/d","valueDecimal":1.5e2}]}`)
	if _, err := fhirpath.Evaluate(doc, "Patient.extension.value.trace('d').toString()"); err != nil {
		t.Fatal(err)
	}
	if len(recorder.entries) != 1 {
		t.Fatalf("%d entries logged, want 1", len(recorder.entries))
	}
	if got := fmt.Sprint(recorder.entries[0].Input); got != "[1.5e2]" {
		t.Errorf("trace() logged %s, want [1.5e2]", got)
	}
}

// El piso de la medida de crecimiento de una raíz decimal 1e999 es el largo de
// su texto, 5 bytes, no el de su forma plana, 1000: con el límite 1 el
// toChars() de su toString() (1000 caracteres) supera el piso y falla. Con la
// forma plana en String() el piso sería 1000 y pasaría (A4).
func TestTheGrowthFloorOfADecimalIsItsTextNotItsPlainForm(t *testing.T) {
	d, err := types.ReadDecimal("1e999")
	if err != nil {
		t.Fatal(err)
	}
	ctx := eval.NewContextForRoot(types.Collection{d})
	ctx.SetLimit("maxCollectionSize", 1)
	_, err = fhirpath.MustCompile("toString().toChars()").EvaluateWithContext(ctx)
	if err == nil || !strings.Contains(err.Error(), "collection size") {
		t.Fatalf("toString().toChars() over 1e999 at limit 1: %v, want the collection size error", err)
	}
	// el piso es el largo del texto, 5: cinco caracteres caben y seis no, así que
	// cobrar 1 byte a una raíz Decimal también falla
	for expr, fits := range map[string]bool{"'abcde'.toChars()": true, "'abcdef'.toChars()": false} {
		ctx = eval.NewContextForRoot(types.Collection{d})
		ctx.SetLimit("maxCollectionSize", 1)
		got, err := fhirpath.MustCompile(expr).EvaluateWithContext(ctx)
		switch {
		case fits && (err != nil || len(got) != 5):
			t.Errorf("%s over a 1e999 root at limit 1: %v (%v), want 5 items", expr, got, err)
		case !fits && (err == nil || !strings.Contains(err.Error(), "collection size")):
			t.Errorf("%s over a 1e999 root at limit 1: %v (%v), want the collection size error", expr, got, err)
		}
	}
}

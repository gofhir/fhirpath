package eval_test

import (
	"sync"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/types"
)

// Un Document mide su raíz una vez, para el límite de colecciones, por muchas
// evaluaciones que haya (plan 030 §9).
const growthBundle = `{"resourceType":"Bundle","entry":[` +
	`{"resource":{"resourceType":"Basic","id":"1"}},` +
	`{"resource":{"resourceType":"Basic","id":"2"}},` +
	`{"resource":{"resourceType":"Basic","id":"3"}}]}`

func TestADocumentMeasuresItsRootOnce(t *testing.T) {
	doc, err := fhirpath.NewDocument([]byte(growthBundle))
	if err != nil {
		t.Fatal(err)
	}
	scans := 0
	defer eval.SetScanHook(func() { scans++ })()

	// Con límite 2, los 3 ids pasan el límite y el piso se pide.
	expr := fhirpath.MustCompile("entry.resource.id")
	for range 3 {
		got, err := doc.EvaluateWithOptions(expr, fhirpath.WithMaxCollectionSize(2))
		if err != nil || len(got) != 3 {
			t.Fatalf("%d items, %v; want 3, nil", len(got), err)
		}
	}
	if scans != 1 {
		t.Errorf("3 evaluations scanned the root %d times, want 1", scans)
	}
}

// Un RootSizes compartido entre usos de goroutines distintas, sobre una
// raíz de solo lectura, mide una vez y es seguro bajo -race. No se dice nada de
// un Document entre goroutines.
func TestARootSizesIsSafeForConcurrentUse(t *testing.T) {
	root, err := types.JSONToCollection([]byte(growthBundle))
	if err != nil {
		t.Fatal(err)
	}
	var sizes eval.RootSizes
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := eval.NewContextForRoot(root)
			ctx.UseRootSizes(&sizes)
			ctx.SetLimit("maxCollectionSize", 2)
			if checkErr := ctx.CheckGrowth(3); checkErr != nil {
				t.Error(checkErr)
			}
		}()
	}
	wg.Wait()
}

package fhirpath_test

import (
	"sync"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/types"
)

// Plan 027, revisión 5: un Context evalúa varias expresiones sobre una misma
// lectura del recurso, y el resultado de la primera pasa a otro goroutine que
// lo ubica (Location lee el role de la raíz). La segunda evaluación compara
// la raíz por tipo; lo que guarda de sí misma no puede escribirse donde otro
// goroutine lee. Con -race, una escritura así aparece como carrera.
func TestContextRootKeepsNothingOthersRead(t *testing.T) {
	data := []byte(`{"resourceType":"Patient","contact":[{"gender":"male","name":{"family":"x"}}],"value":3}`)
	contacts := fhirpath.MustCompile("Patient.contact")
	names := fhirpath.MustCompile("Patient.contact.name")
	union := fhirpath.MustCompile("Patient.contact | Patient | Patient.contact.name")
	for range 20 {
		ctx := eval.NewContextForValidJSON(data)
		first, err := contacts.EvaluateWithContext(ctx)
		if err != nil || len(first) != 1 {
			t.Fatal(err, first)
		}
		second, err := names.EvaluateWithContext(ctx)
		if err != nil || len(second) != 1 {
			t.Fatal(err, second)
		}
		contact := first[0].(*types.ObjectValue)
		name := second[0].(*types.ObjectValue)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 500 {
				_ = contact.Location()
				// Parent copia el role del padre, que el Context aún tiene
				_ = name.Parent()
			}
		}()
		if _, err := union.EvaluateWithContext(ctx); err != nil {
			t.Error(err)
		}
		wg.Wait()
	}
}

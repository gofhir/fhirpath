package conformance

import (
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/types"
	"github.com/gofhir/models/r4/v2"
	"github.com/gofhir/models/r4b/v2"
	"github.com/gofhir/models/r5/v2"
)

// Plan 030 (docs/plans/030-collection-size-limit.md), §5: una colección más
// larga que max(limit, nodos de la entrada) es un error, con el modelo de cada
// versión y sin él. Los nodos, contados a mano: un Patient con tres nombres,
// raíz 1 + resourceType 1 + 4 nombres + 5 given = 11; un Questionnaire anidado, abajo.
const (
	growthPatient = `{"resourceType":"Patient","name":[{"given":["a","b"]},{"given":["c"]},{"given":["d"]},{"given":["e"]}]}`
	// raíz 1 + resourceType 1 + status 1 + 4 item (objeto y linkId cada uno, anidados) = 11 nodos;
	// descendants() da 9 y descendants().descendants() da 7+5+3+1 = 16
	growthObs = `{"resourceType":"Questionnaire","status":"draft","item":[{"linkId":"1","item":[{"linkId":"2",` +
		`"item":[{"linkId":"3","item":[{"linkId":"4"}]}]}]}]}`
	growthEmpty = `{"resourceType":"Patient"}`
)

func TestCollectionGrowthWithTheGeneratedModels(t *testing.T) {
	models := []struct {
		name  string
		model fhirpath.Model
	}{
		{"no model", nil},
		{"r4", r4.FHIRPathModel()},
		{"r4b", r4b.FHIRPathModel()},
		{"r5", r5.FHIRPathModel()},
	}
	cases := []struct {
		name  string
		doc   string
		vars  map[string]string
		expr  string
		limit int
		want  int
		fails bool
	}{
		// navegación: cuatro nombres, select(%resource) cuatro veces la raíz
		{name: "navigation above the limit answers", doc: growthPatient, expr: "name", limit: 2, want: 4},
		{name: "navigation squared passes the floor", doc: growthPatient, expr: "name.select(%resource).name", limit: 3, fails: true},
		{name: "navigation squared, limit equal to the count answers", doc: growthPatient, expr: "name.select(%resource).name", limit: 16, want: 16},
		{name: "navigation squared, limit one short errors", doc: growthPatient, expr: "name.select(%resource).name", limit: 15, fails: true},
		{name: "navigation squared, limit 0 never errors", doc: growthPatient, expr: "name.select(%resource).name", limit: 0, want: 16},
		// children(): la raíz tiene 4 hijos; cuatro copias dan 16 contra 11 nodos
		{name: "children passes the floor", doc: growthPatient, expr: "name.select(%resource).children()", limit: 3, fails: true},
		{name: "children of one answers", doc: growthPatient, expr: "children()", limit: 2, want: 4},
		// descendants(): Questionnaire, piso 11; descendants() da 9, y dos veces da 16
		{name: "descendants below the floor answers", doc: growthObs, expr: "descendants()", limit: 2, want: 9},
		{name: "descendants twice passes the floor", doc: growthObs, expr: "descendants().descendants()", limit: 2, fails: true},
		{name: "descendants twice, limit equal to the count answers", doc: growthObs, expr: "descendants().descendants()", limit: 16, want: 16},
		{name: "descendants twice, limit one short errors", doc: growthObs, expr: "descendants().descendants()", limit: 15, fails: true},
		// el piso viene de %resource puesto con SetVariable: raíz 2 + 11 = 13
		{name: "floor from %resource as a variable answers", doc: growthEmpty, vars: map[string]string{"resource": growthPatient},
			expr: "%resource.name.take(3).select(%resource).name", limit: 3, want: 12},
		{name: "floor from the variable, past it errors", doc: growthEmpty, vars: map[string]string{"resource": growthPatient},
			expr: "%resource.name.select(%resource).name.select(%resource).name", limit: 13, fails: true},
	}
	for _, m := range models {
		for _, tc := range cases {
			t.Run(m.name+"/"+tc.name, func(t *testing.T) {
				opts := []fhirpath.EvalOption{fhirpath.WithMaxCollectionSize(tc.limit)}
				if m.model != nil {
					opts = append(opts, fhirpath.WithModel(m.model))
				}
				for name, doc := range tc.vars {
					col, err := types.JSONToCollection([]byte(doc))
					if err != nil {
						t.Fatal(err)
					}
					opts = append(opts, fhirpath.WithVariable(name, col))
				}
				got, err := fhirpath.MustCompile(tc.expr).EvaluateWithOptions([]byte(tc.doc), opts...)
				if tc.fails {
					if err == nil || !strings.Contains(err.Error(), "exceeds maximum allowed") {
						t.Fatalf("%s at limit %d: %d items, error %v; want the collection size error", tc.expr, tc.limit, len(got), err)
					}
					return
				}
				if err != nil {
					t.Fatalf("%s at limit %d: %v", tc.expr, tc.limit, err)
				}
				if len(got) != tc.want {
					t.Fatalf("%s at limit %d: %d items, want %d", tc.expr, tc.limit, len(got), tc.want)
				}
			})
		}
	}
}

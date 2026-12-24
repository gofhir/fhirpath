package conformance

import (
	"sort"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/types"
	"github.com/gofhir/models/r4/v2"
	"github.com/gofhir/models/r4b/v2"
	"github.com/gofhir/models/r5/v2"
)

// modelTypeUniverse reúne los nombres de tipo que declara un modelo: parte de
// todos los recursos y camina a lo ancho los hijos de cada tipo o elemento
// backbone (ChildElements), tomando el tipo de cada hijo (TypeOf) y, si es una
// elección, sus tipos (ChoiceTypes). De cada tipo recogido encola también su
// cadena de ancestros (ParentType: Element, BackboneElement, DomainResource...).
// Los contentReference se resuelven con ResolvePath y los ciclos se cortan con
// el conjunto de rutas visitadas.
func modelTypeUniverse(model interface {
	fhirpath.Model
	fhirpath.ElementOrder
}, resources []string) []string {
	visited := map[string]bool{}
	found := map[string]bool{}
	queue := append([]string(nil), resources...)
	for len(queue) > 0 {
		p := model.ResolvePath(queue[0])
		queue = queue[1:]
		if visited[p] {
			continue
		}
		visited[p] = true
		if !strings.Contains(p, ".") {
			found[p] = true
			// ancestros: tipos que ningún elemento declara como tipo
			if parent := model.ParentType(p); parent != "" {
				queue = append(queue, parent)
			}
		}
		for _, child := range model.ChildElements(p) {
			cp := p + "." + strings.TrimSuffix(child, "[x]")
			queue = append(queue, cp)
			if ty := model.TypeOf(cp); ty != "" {
				queue = append(queue, ty)
			}
			queue = append(queue, model.ChoiceTypes(cp)...)
		}
	}
	names := make([]string, 0, len(found))
	for n := range found {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// walkSeeds son las semillas de modelTypeUniverse que comparten los tests de
// los planes 033 y 035, para que ambos cubran el mismo universo: los recursos;
// los siete nombres de cantidad, porque SimpleQuantity y MoneyQuantity son
// perfiles que ningún elemento declara como tipo y no se alcanzan caminando; y
// los abstractos MetadataResource y CanonicalResource, a los que no llega ningún
// elemento ni cadena de ancestros (hallados en la ronda 3 de la revisión del
// plan 033). Entran solo los que el modelo declara.
func walkSeeds(model interface{ HasType(string) bool }, resources []string) []string {
	seeds := append([]string(nil), resources...)
	for _, n := range []string{"Quantity", "Age", "Count", "Distance", "Duration", "SimpleQuantity", "MoneyQuantity", "MetadataResource", "CanonicalResource"} {
		if model.HasType(n) {
			seeds = append(seeds, n)
		}
	}
	return seeds
}

// TestQuantityTypesFollowTheModels es el T2 del plan 033 (FP-29): para todo
// tipo que declara cada modelo (R4, R4B, R5), el IsSubtype(T, "Quantity") del
// modelo y el AsQuantity de un objeto tipado T coinciden, de modo que añadir a
// quantityTypes un nombre que no deriva de Quantity (o quitar uno que sí)
// rompe el test. corpusdiff/TestQuantityTypesAreTheSpecifications lo deriva de
// los paquetes; aquí, donde corre el CI, el universo sale de los modelos.
func TestQuantityTypesFollowTheModels(t *testing.T) {
	models := map[string]struct {
		model interface {
			fhirpath.Model
			fhirpath.ElementOrder
			HasType(string) bool
		}
		resources []string
	}{
		"r4":  {r4.FHIRPathModel(), r4.AllResourceTypes()},
		"r4b": {r4b.FHIRPathModel(), r4b.AllResourceTypes()},
		"r5":  {r5.FHIRPathModel(), r5.AllResourceTypes()},
	}
	quantities := []string{"Quantity", "Age", "Count", "Distance", "Duration", "SimpleQuantity", "MoneyQuantity"}
	unreachable := []string{"MetadataResource", "CanonicalResource"}
	const body = `{"value":1,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}`

	for version, m := range models {
		seeds := walkSeeds(m.model, m.resources)
		universe := modelTypeUniverse(m.model, seeds)
		t.Logf("%s: %d types in the universe", version, len(universe))
		in := map[string]bool{}
		for _, n := range universe {
			in[n] = true
		}
		// Guardas: un universo que no alcance los tipos que importan haría
		// pasar cualquier lista; cada nombre prueba una ruta del recorrido:
		// Patient (recursos), HumanName y Money (tipo de un elemento),
		// SampledData, oid y uuid (solo alcanzables por ChoiceTypes),
		// Element y DomainResource (solo alcanzables por la cadena de
		// ParentType) y los siete nombres de cantidad (semillas y perfiles)
		guards := []string{"HumanName", "Money", "Patient", "SampledData", "oid", "uuid", "Element", "DomainResource"}
		for _, n := range append(guards, quantities...) {
			if !in[n] {
				t.Errorf("%s: the universe lacks %s", version, n)
			}
		}
		for _, n := range unreachable {
			if m.model.HasType(n) && !in[n] {
				t.Errorf("%s: the universe lacks %s", version, n)
			}
		}
		if len(universe) < 100 {
			t.Errorf("%s: the universe holds %d types, want at least 100", version, len(universe))
		}
		for _, n := range universe {
			want := m.model.IsSubtype(n, "Quantity")
			_, ok, err := types.NewObjectValueWithType([]byte(body), n).AsQuantity()
			if got := ok && err == nil; got != want {
				t.Errorf("%s %s: AsQuantity ok=%v err=%v, the model's IsSubtype(Quantity) is %v", version, n, ok, err, want)
			}
		}
		for _, n := range quantities {
			if !m.model.IsSubtype(n, "Quantity") {
				t.Errorf("%s %s: IsSubtype(Quantity) = false, want true", version, n)
			}
		}
	}
}

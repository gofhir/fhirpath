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

// TestAbstractResourceTypesFollowTheModels es el T2 del plan 035 (FP-18): sobre
// el universo de tipos que camina modelTypeUniverse en cada modelo (R4, R4B,
// R5), todo tipo que IsAbstractResourceType reporta es Resource o un subtipo
// suyo, ningún recurso concreto (AllResourceTypes) se reporta, y todo elemento
// cuyo tipo declarado la función reporta está declarado Resource. Los modelos no
// listan todos sus tipos, así que el recorrido es un alcance parcial;
// corpusdiff/TestAbstractResourceTypesAreTheSpecifications revisa todos los
// tipos de los paquetes, localmente.
func TestAbstractResourceTypesFollowTheModels(t *testing.T) {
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
	// Guarda: quitar un modelo del mapa no debe dejar pasar el test
	if len(models) != 3 || models["r4"].model == nil || models["r4b"].model == nil || models["r5"].model == nil {
		t.Fatalf("models checked = %d, want exactly r4, r4b, r5", len(models))
	}
	// Un tipo desconocido que devuelve TypeOf es "": la función no debe
	// reportarlo, o cada elemento sin tipo pasaría por una base de recursos
	if types.IsAbstractResourceType("") {
		t.Error(`IsAbstractResourceType("") = true, want false`)
	}
	// Los nombres de tipo FHIR distinguen mayúsculas: una versión que compare
	// sin distinguirlas reportaría "resource" o "RESOURCE"
	for _, n := range []string{"Resource", "DomainResource", "CanonicalResource", "MetadataResource"} {
		for _, w := range []string{strings.ToLower(n), strings.ToUpper(n)} {
			if types.IsAbstractResourceType(w) {
				t.Errorf("IsAbstractResourceType(%q) = true, want false: FHIR type names are case-sensitive", w)
			}
		}
	}
	// Guarda: cada etiqueta debe tener el modelo de su versión, no el de otra
	// repetido. Los modelos no exponen su versión; la huella son tres tipos que
	// solo existen en algunas: MedicinalProduct (solo R4), Citation (R4B y R5)
	// y Transport (solo R5)
	fingerprint := map[string][3]bool{"r4": {true, false, false}, "r4b": {false, true, false}, "r5": {false, true, true}}
	for version, m := range models {
		got := [3]bool{m.model.HasType("MedicinalProduct"), m.model.HasType("Citation"), m.model.HasType("Transport")}
		if got != fingerprint[version] {
			t.Fatalf("%s: the model has (MedicinalProduct, Citation, Transport) = %v, want %v: it is another version's model", version, got, fingerprint[version])
		}
		// Las mismas semillas que TestQuantityTypesFollowTheModels (walkSeeds)
		seeds := walkSeeds(m.model, m.resources)
		universe := modelTypeUniverse(m.model, seeds)
		in := map[string]bool{}
		for _, n := range universe {
			in[n] = true
		}
		// Guardas: un universo sin los abstractos, o sin elementos Resource,
		// haría pasar cualquier lista
		for _, n := range []string{"Resource", "DomainResource", "Element", "BackboneElement", "Patient", "Bundle"} {
			if !in[n] {
				t.Errorf("%s: the universe lacks %s", version, n)
			}
		}

		reported := 0
		for _, n := range universe {
			if !types.IsAbstractResourceType(n) {
				continue
			}
			reported++
			if n != "Resource" && !m.model.IsSubtype(n, "Resource") {
				t.Errorf("%s %s: reported as an abstract resource, but the model says it is not a Resource subtype", version, n)
			}
		}
		for _, n := range m.resources {
			if types.IsAbstractResourceType(n) {
				t.Errorf("%s %s: a concrete resource reported as abstract", version, n)
			}
		}
		if reported < 2 {
			t.Errorf("%s: %d abstract resource types reported in the universe, want at least Resource and DomainResource", version, reported)
		}

		// Los elementos, en TODA ruta que alcanza el recorrido (los hijos de cada
		// tipo y los de cada backbone anidado, como Bundle.entry.resource): el
		// tipo declarado (o cada tipo de una elección) que la función reporta
		// debe ser Resource, el único de los abstractos que declara un elemento.
		// Las rutas se resuelven con ResolvePath (contentReference) y los ciclos
		// se cortan con las visitadas.
		elements, resourceElements := 0, 0
		visited := map[string]bool{}
		// walked guarda el tipo declarado que el recorrido vio en cada ruta
		walked := map[string][]string{}
		queue := append([]string(nil), universe...)
		for len(queue) > 0 {
			p := m.model.ResolvePath(queue[0])
			queue = queue[1:]
			if visited[p] {
				continue
			}
			visited[p] = true
			for _, child := range m.model.ChildElements(p) {
				path := p + "." + strings.TrimSuffix(child, "[x]")
				queue = append(queue, path)
				declared := append([]string{m.model.TypeOf(path)}, m.model.ChoiceTypes(path)...)
				walked[path] = declared
				// La navegación lee la variante concreta de una elección
				// (Observation.valueQuantity), no la elección: su tipo
				// declarado también cuenta, y la ruta se camina como cualquier otra
				for _, ty := range m.model.ChoiceTypes(path) {
					if ty == "" {
						continue
					}
					variant := path + strings.ToUpper(ty[:1]) + ty[1:]
					queue = append(queue, variant)
					vt := m.model.TypeOf(variant)
					walked[variant] = []string{vt}
					if vt == "" {
						continue
					}
					elements++
					if types.IsAbstractResourceType(vt) {
						resourceElements++
						if vt != "Resource" {
							t.Errorf("%s %s: element declared %s, reported as an abstract resource; only Resource is declared by an element", version, variant, vt)
						}
					}
				}
				for _, ty := range declared {
					if ty == "" {
						continue
					}
					elements++
					if !types.IsAbstractResourceType(ty) {
						continue
					}
					resourceElements++
					if ty != "Resource" {
						t.Errorf("%s %s: element declared %s, reported as an abstract resource; only Resource is declared by an element", version, path, ty)
					}
				}
			}
		}
		// Guarda: el recorrido mismo (no una consulta aparte al modelo) debe
		// haber pasado por Bundle.entry.resource y visto que declara Resource
		if got := walked["Bundle.entry.resource"]; len(got) == 0 || got[0] != "Resource" {
			t.Errorf("%s: the walk saw Bundle.entry.resource declared %v, want Resource: it does not reach nested paths", version, got)
		}
		if resourceElements == 0 {
			t.Errorf("%s: no element declared Resource among %d: the walk reaches none", version, elements)
		}
		t.Logf("%s: %d types in the universe, %d abstract resources reported, %d paths walked, %d elements (%d declare Resource)", version, len(universe), reported, len(visited), elements, resourceElements)
	}
}

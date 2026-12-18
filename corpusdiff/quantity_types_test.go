package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/gofhir/fhirpath/types"
)

const quantityURL = "http://hl7.org/fhir/StructureDefinition/Quantity"

// quantityDefinition es lo que el test lee de cada StructureDefinition.
type quantityDefinition struct {
	URL            string `json:"url"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Kind           string `json:"kind"`
	Derivation     string `json:"derivation"`
	BaseDefinition string `json:"baseDefinition"`
}

// TestQuantityTypesAreTheSpecifications ata quantityTypes (types/object.go) a
// los paquetes core fijados: el oráculo son los nombres cuya cadena de
// baseDefinition llega a Quantity, y tanto AsQuantity sobre un objeto tipado
// como IsSubtype del modelo deben coincidir con él, para cada StructureDefinition
// no lógica del paquete (recursos, primitivos, complejos y perfiles) (FP-29, plan 033). Descarga los paquetes como
// TestCoreConstraintsAnalyze y se omite si falla.
func TestQuantityTypesAreTheSpecifications(t *testing.T) {
	cache := filepath.Join("..", "build", "corpusdiff", "cache")
	names := make([]string, 0, len(versions))
	for name := range versions {
		names = append(names, name)
	}
	sort.Strings(names)

	const body = `{"value":1,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}`
	for _, name := range names {
		version := versions[name]
		t.Run(name, func(t *testing.T) {
			dir, err := fetch(cache, version.core)
			coreDir := fetchedOrSkip(t, dir, err)
			files, err := filepath.Glob(filepath.Join(coreDir, "StructureDefinition-*.json"))
			if err != nil {
				t.Fatal(err)
			}
			byURL := map[string]quantityDefinition{}
			// allTypes: todo nombre no lógico del paquete (recursos, primitivos,
			// complejos y perfiles); kinds guarda el conteo por clase
			var allTypes []string
			kinds := map[string]int{}
			for _, file := range files {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				var sd quantityDefinition
				if json.Unmarshal(data, &sd) != nil || sd.Kind == "logical" || sd.URL == "" {
					continue
				}
				byURL[sd.URL] = sd
				allTypes = append(allTypes, sd.Name)
				kinds[sd.Kind]++
			}

			// reaches camina la cadena de baseDefinition hasta Quantity y
			// cuenta los pasos; un ciclo corta la búsqueda
			reaches := func(sd quantityDefinition) (steps int, ok bool) {
				seen := map[string]bool{}
				for cur := sd; !seen[cur.URL]; {
					if cur.URL == quantityURL {
						return steps, true
					}
					seen[cur.URL] = true
					next, found := byURL[cur.BaseDefinition]
					if !found {
						return 0, false
					}
					cur = next
					steps++
				}
				return 0, false
			}
			oracle := map[string]bool{}
			deep := 0
			for _, sd := range byURL {
				if steps, ok := reaches(sd); ok {
					oracle[sd.Name] = true
					if steps >= 1 {
						deep++
					}
				}
			}
			// Guardas: un oráculo vacío, o uno que solo tenga a Quantity (una
			// cadena que no camina), haría pasar cualquier lista
			if !oracle["Quantity"] || deep == 0 {
				t.Fatalf("oracle %v: it must hold Quantity and a name reached through its chain", oracle)
			}

			model := version.model()
			sort.Strings(allTypes)
			for _, n := range allTypes {
				_, ok, err := types.NewObjectValueWithType([]byte(body), n).AsQuantity()
				if got := ok && err == nil; got != oracle[n] {
					t.Errorf("%s: AsQuantity ok=%v err=%v, the packages say a Quantity is %v", n, ok, err, oracle[n])
				}
				if got := model.IsSubtype(n, "Quantity"); got != oracle[n] {
					t.Errorf("%s: model IsSubtype(Quantity) = %v, the packages say %v", n, got, oracle[n])
				}
			}
			set := make([]string, 0, len(oracle))
			for n := range oracle {
				set = append(set, n)
			}
			sort.Strings(set)
			t.Logf("%s: %d types checked (%v), oracle %v", name, len(allTypes), kinds, set)
		})
	}
}

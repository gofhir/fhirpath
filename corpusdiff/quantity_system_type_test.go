package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/buger/jsonparser"

	"github.com/gofhir/fhirpath"
)

// Pisos por versión y tipo declarado de los items Quantity que tienen los
// ejemplos fijados (plan 036, T2): son los conteos de los paquetes fijados,
// escritos aquí e independientes del recorrido. Count y Distance no están en
// ningún ejemplo; un tipo ausente del conteo vale cero, y un recorrido que
// omita un tipo con datos (Age, por ejemplo) cae bajo su piso.
var quantitySystemTypeFloors = map[string]map[string]int{
	"r4":  {"Quantity": 1822, "Age": 35, "Duration": 36},
	"r4b": {"Quantity": 1870, "Age": 35, "Duration": 37},
	"r5":  {"Quantity": 1976, "Age": 35, "Duration": 40},
}

// TestQuantityIsNoSystemQuantityInTheCorpus es el T2 del plan 036: cada lugar
// de cada ejemplo del paquete fijado cuyo tipo declarado es Quantity, o una
// especialización suya, responde is(System.Quantity) false, as(System.Quantity)
// vacío, is(FHIR.Quantity) y is(Quantity) true.
//
// Los lugares salen de un recorrido del JSON fuente contra los
// StructureDefinition del paquete (recursos, tipos de dato, metadatos de
// primitivos y recursos embebidos), sin consultar al motor: el conteo por
// versión y tipo declarado es independiente de lo que el motor navega y se
// compara con los pisos. Cada lugar se guarda con su ruta FHIRPath indexada
// desde la raíz y las comprobaciones se evalúan sobre esa ruta, con el modelo
// de la versión: una navegación que pierde el lugar falla antes de las
// comprobaciones. Se leen todos los ejemplos, uno a uno, sin tope de tamaño.
// Se omite si los paquetes no están.
func TestQuantityIsNoSystemQuantityInTheCorpus(t *testing.T) {
	cache := filepath.Join("..", "build", "corpusdiff", "cache")
	names := make([]string, 0, len(versions))
	for name := range versions {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		version := versions[name]
		t.Run(name, func(t *testing.T) {
			dir, err := fetch(cache, version.core)
			coreDir := fetchedOrSkip(t, dir, err)
			exDir, err := fetch(cache, version.examples)
			examplesDir := fetchedOrSkip(t, exDir, err)

			schema := loadQuantitySchema(t, coreDir)
			files, err := filepath.Glob(filepath.Join(examplesDir, "*.json"))
			if err != nil || len(files) == 0 {
				t.Fatalf("no examples in %s: %v", examplesDir, err)
			}
			sort.Strings(files)

			model := version.model()
			count := map[string]int{}
			for _, file := range files {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				var doc *fhirpath.Document
				schema.walkResource(data, func(declared, path string) {
					count[declared]++
					if doc == nil {
						if doc, err = fhirpath.NewDocument(data); err != nil {
							t.Fatalf("%s: %v", filepath.Base(file), err)
						}
					}
					checkQuantityPlace(t, doc, model, filepath.Base(file), path, declared)
				})
				// los datos del archivo se sueltan antes del siguiente
			}
			t.Logf("%s: places by declared type %v", name, count)
			for declared, floor := range quantitySystemTypeFloors[name] {
				if count[declared] < floor {
					t.Errorf("%s: %d %s places in the examples, want at least %d", name, count[declared], declared, floor)
				}
			}
		})
	}
}

// checkQuantityPlace afirma, sobre la ruta indexada de un lugar, que la
// navegación llega a un solo item y que ese item responde como el plan 036.
func checkQuantityPlace(t *testing.T, doc *fhirpath.Document, model fhirpath.Model, file, path, declared string) {
	t.Helper()
	evaluate := func(expr string) string {
		got, err := doc.EvaluateWithOptions(fhirpath.MustCompile(expr), fhirpath.WithModel(model))
		if err != nil {
			t.Errorf("%s: %s: %v", file, expr, err)
			return ""
		}
		return got.String()
	}
	if got := evaluate("(" + path + ").count()"); got != "[1]" {
		t.Errorf("%s: %s (declared %s) reaches %s items, want [1]", file, path, declared, got)
		return
	}
	for _, c := range []struct{ expr, want string }{
		{"(%s).is(System.Quantity)", "[false]"},
		{"(%s) is System.Quantity", "[false]"},
		{"(%s).as(System.Quantity).count()", "[0]"},
		{"((%s) as System.Quantity).count()", "[0]"},
		{"(%s).is(FHIR.Quantity)", "[true]"},
		{"(%s).is(Quantity)", "[true]"},
		{"(%s).as(Quantity).count()", "[1]"},
		// plan 037 (FP-35): ofType(System.Quantity) no conserva ningún ítem FHIR
		{"(%s).ofType(System.Quantity).count()", "[0]"},
		{"(%s).ofType(FHIR.Quantity).count()", "[1]"},
	} {
		expr := fmt.Sprintf(c.expr, path)
		if got := evaluate(expr); got != c.want {
			t.Errorf("%s: %s over a %s = %s, want %s", file, expr, declared, got, c.want)
		}
	}
}

// TestQuantityWalkReachesPrimitiveMetadata: el recorrido camina los metadatos
// de un primitivo (_birthDate) como un Element, con la ruta que la navegación
// usa (birthDate.extension), y el lugar hallado se comprueba.
func TestQuantityWalkReachesPrimitiveMetadata(t *testing.T) {
	cache := filepath.Join("..", "build", "corpusdiff", "cache")
	dir, err := fetch(cache, versions["r4"].core)
	coreDir := fetchedOrSkip(t, dir, err)
	schema := loadQuantitySchema(t, coreDir)
	data := []byte(`{"resourceType":"Patient","birthDate":"2000-01-01","_birthDate":{"extension":[{"url":"http://x/u","valueQuantity":{"value":1,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}}]}}`)
	doc, err := fhirpath.NewDocument(data)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	schema.walkResource(data, func(declared, path string) {
		if declared != "Quantity" {
			t.Errorf("declared %s, want Quantity", declared)
		}
		paths = append(paths, path)
		checkQuantityPlace(t, doc, versions["r4"].model(), "inline", path, declared)
	})
	if want := []string{"Patient.birthDate.extension[0].value"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("places %v, want %v", paths, want)
	}
}

// quantitySchema son los StructureDefinition de un paquete que el recorrido
// necesita: por nombre de tipo, sus elementos por ruta.
type quantitySchema struct {
	elements map[string]map[string]schemaElement // tipo -> ruta -> elemento
	quantity map[string]bool                     // tipos que llegan a Quantity
}

type schemaElement struct {
	types      []string
	contentRef string
}

// loadQuantitySchema lee los StructureDefinition de recursos y tipos de dato, y
// calcula qué tipos llegan a Quantity por su cadena de baseDefinition.
func loadQuantitySchema(t *testing.T, coreDir string) *quantitySchema {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(coreDir, "StructureDefinition-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	type definition struct {
		URL            string `json:"url"`
		Name           string `json:"name"`
		Kind           string `json:"kind"`
		Derivation     string `json:"derivation"`
		BaseDefinition string `json:"baseDefinition"`
		Snapshot       struct {
			Element []struct {
				Path             string `json:"path"`
				ContentReference string `json:"contentReference"`
				Type             []struct {
					Code string `json:"code"`
				} `json:"type"`
			} `json:"element"`
		} `json:"snapshot"`
	}
	byURL := map[string]definition{}
	schema := &quantitySchema{elements: map[string]map[string]schemaElement{}, quantity: map[string]bool{}}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var sd definition
		if json.Unmarshal(data, &sd) != nil || sd.URL == "" {
			continue
		}
		byURL[sd.URL] = sd
		// solo los tipos y recursos base; los perfiles no son un tipo
		if (sd.Kind != "resource" && sd.Kind != "complex-type") || sd.Derivation == "constraint" {
			continue
		}
		els := map[string]schemaElement{}
		for _, el := range sd.Snapshot.Element {
			codes := make([]string, 0, len(el.Type))
			for _, ty := range el.Type {
				codes = append(codes, ty.Code)
			}
			els[el.Path] = schemaElement{codes, el.ContentReference}
		}
		schema.elements[sd.Name] = els
	}
	for _, sd := range byURL {
		if sd.Kind != "complex-type" || sd.Derivation == "constraint" {
			continue
		}
		seen := map[string]bool{}
		for cur := sd; !seen[cur.URL]; {
			if cur.URL == quantityURL {
				schema.quantity[sd.Name] = true
				break
			}
			seen[cur.URL] = true
			next, ok := byURL[cur.BaseDefinition]
			if !ok {
				break
			}
			cur = next
		}
	}
	if !schema.quantity["Quantity"] || !schema.quantity["Age"] || len(schema.elements["Observation"]) == 0 {
		t.Fatalf("the schema is incomplete: %v", schema.quantity)
	}
	return schema
}

// walkResource camina un recurso y llama a found por cada lugar cuyo tipo
// declarado es Quantity o una especialización suya, con su ruta FHIRPath
// indexada desde la raíz.
func (s *quantitySchema) walkResource(data []byte, found func(declared, path string)) {
	rt, err := jsonparser.GetString(data, "resourceType")
	if err != nil || s.elements[rt] == nil {
		return
	}
	s.walk(data, rt, rt, rt, found)
}

// walk camina un objeto cuyos elementos se declaran bajo schemaPath en el tipo
// owner, y que la navegación alcanza por path.
func (s *quantitySchema) walk(raw []byte, owner, schemaPath, path string, found func(string, string)) {
	els := s.elements[owner]
	jsonparser.ObjectEach(raw, func(keyBytes, value []byte, dt jsonparser.ValueType, _ int) error {
		key := string(keyBytes)
		if key == "resourceType" {
			return nil
		}
		// _x lleva los metadatos del primitivo x: un Element, que la
		// navegación alcanza por x.extension
		meta := strings.HasPrefix(key, "_")
		el, code, base, ok := resolveKey(els, schemaPath, strings.TrimPrefix(key, "_"))
		if !ok {
			return nil
		}
		visit := func(item []byte, itemType jsonparser.ValueType, itemPath string) {
			if itemType != jsonparser.Object {
				return
			}
			if meta {
				s.walk(item, "Element", "Element", itemPath, found)
				return
			}
			if s.quantity[code] {
				found(code, itemPath)
			}
			switch {
			case el.contentRef != "":
				// #Questionnaire.item: los hijos se declaran bajo esa ruta
				ref := strings.TrimPrefix(el.contentRef, "#")
				root, _, _ := strings.Cut(ref, ".")
				s.walk(item, root, ref, itemPath, found)
			case code == "BackboneElement" || code == "Element":
				s.walk(item, owner, schemaPath+"."+key, itemPath, found)
			case code == "Resource" || code == "DomainResource":
				// recurso embebido: Bundle.entry.resource, contained, Parameters
				if rt, err := jsonparser.GetString(item, "resourceType"); err == nil && s.elements[rt] != nil {
					s.walk(item, rt, rt, itemPath, found)
				}
			default:
				if s.elements[code] != nil {
					s.walk(item, code, code, itemPath, found)
				}
			}
		}
		itemPath := path + "." + base
		if dt == jsonparser.Array {
			i := 0
			jsonparser.ArrayEach(value, func(item []byte, itemType jsonparser.ValueType, _ int, _ error) {
				visit(item, itemType, fmt.Sprintf("%s[%d]", itemPath, i))
				i++
			})
		} else {
			visit(value, dt, itemPath)
		}
		return nil
	})
}

// resolveKey busca el elemento que declara una clave del JSON bajo path: por su
// nombre, o, en una elección, por el sufijo de tipo (valueQuantity, onsetAge).
// Devuelve el elemento, el código de tipo con que se lee y el nombre con que la
// navegación lo alcanza (value para valueQuantity).
func resolveKey(els map[string]schemaElement, path, key string) (el schemaElement, code, base string, ok bool) {
	if found, exists := els[path+"."+key]; exists {
		if len(found.types) == 1 {
			code = found.types[0]
		}
		return found, code, key, true
	}
	for i := 1; i < len(key); i++ {
		choice, exists := els[path+"."+key[:i]+"[x]"]
		if !exists {
			continue
		}
		suffix := key[i:]
		for _, c := range choice.types {
			if c != "" && strings.EqualFold(c[:1], suffix[:1]) && c[1:] == suffix[1:] {
				return choice, c, key[:i], true
			}
		}
	}
	return schemaElement{}, "", "", false
}

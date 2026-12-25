package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
)

// Plan 038 (T2, T3): ofType(System.X) no conserva ningún primitivo FHIR que el
// modelo no tipe como System, como dice el build R6 (FHIR-53948, f9c7a1c:
// ofType(System.String) "returns the empty set, as these are not System.String
// values"). Sobre todo ejemplo oficial de R4, R4B y R5 el recorrido de 037 halla
// cada lugar primitivo por el código de tipo declarado en la StructureDefinition,
// sin preguntarle al motor, y las respuestas esperadas salen de las definiciones:
//
//   - un lugar cuyo tipo declarado es un primitivo FHIR (string, code, date...) lo
//     sueltan todos los tipos System;
//   - un lugar cuyo código de tipo es System.String (Resource.id, Element.id,
//     Extension.url) es el tipo FHIR que nombra su structuredefinition-fhir-type
//     (string, id, uri), y System.String lo conserva exactamente cuando es
//     "string" o falta la extensión: la respuesta que da is(), como registra
//     CONFORMANCE.md "Resource.id, Element.id and Extension.url".
//
// La cantidad de lugares por versión y tipo se sostiene contra pisos medidos en los
// paquetes fijados, igual que la de lugares bajo metadatos primitivos (_x): un
// recorrido que se salta alguno, o se detiene antes, cae bajo ellos.
var primitiveSystemTypes = []string{"Boolean", "String", "Integer", "Long", "Decimal", "Date", "DateTime", "Time", "Quantity"}

// systemLiterals: un valor System de cada tipo que tiene literal, para las
// entradas mixtas de un lugar (no hay literal Long aquí).
var systemLiterals = map[string]string{
	"Boolean": "true", "String": "'x'", "Integer": "1", "Decimal": "1.5", "Date": "@2020-01-01",
	"DateTime": "@2020-01-01T00:00:00Z", "Time": "@T10:00:00", "Quantity": "1 'mg'",
}

// primitivePlaceFloors: lugares de los ejemplos fijados, por versión y tipo. El
// tipo es el primitivo FHIR declarado, "system:<tipo fhir>" para un código de tipo
// System con el tipo FHIR que nombra su definición, y "meta" para los lugares bajo
// metadatos _x. Son conteos de los paquetes, independientes del consumidor del
// recorrido; un tipo ausente del mapa no tiene piso.
var primitivePlaceFloors = map[string]map[string]int{
	"r4": {
		"base64Binary": 47, "boolean": 128596, "canonical": 66127, "code": 374946, "date": 138, "dateTime": 19807,
		"decimal": 2370, "id": 107088, "instant": 11206, "integer": 7424, "markdown": 107703, "meta": 13160,
		"positiveInt": 355, "string": 793975, "system:string": 66828, "system:uri": 57456, "time": 9,
		"unsignedInt": 78199, "uri": 202750, "url": 10507, "xhtml": 6563,
	},
	"r4b": {
		"base64Binary": 54, "boolean": 109559, "canonical": 56223, "code": 156814, "date": 368, "dateTime": 6272,
		"decimal": 2421, "id": 79361, "instant": 3707, "integer": 4066, "markdown": 77194, "meta": 84,
		"positiveInt": 355, "string": 448212, "system:id": 48960, "system:string": 42, "system:uri": 27980, "time": 9,
		"unsignedInt": 64643, "uri": 76720, "url": 3881, "xhtml": 4530,
	},
	"r5": {
		"base64Binary": 53, "boolean": 205852, "canonical": 68015, "code": 231007, "date": 402, "dateTime": 6368,
		"decimal": 2510, "id": 95115, "instant": 3773, "integer": 14952, "integer64": 37, "markdown": 100351, "meta": 329,
		"positiveInt": 350, "string": 567896, "system:id": 53530, "system:string": 52, "system:uri": 73829, "time": 11,
		"unsignedInt": 75617, "uri": 102806, "url": 3023, "xhtml": 4676,
	},
}

// Las evaluaciones están acotadas: por archivo, a lo más primitiveSampleCap
// lugares de cada tipo se evalúan, y por versión a lo más primitiveSampleTotal de
// cada tipo, los primeros en orden de documento; todo lugar se cuenta. La muestra
// midió 97 s con dos por archivo y sin total (78.506 lugares en R4).
//
// FHIRPATH_CORPUS_EXHAUSTIVE=1 evalúa todo lugar (solo las comprobaciones base: las
// de cada tipo corren sobre la muestra); FHIRPATH_CORPUS_REQUIRED=1, que fija make
// check, hace fallar el test donde los paquetes no están en vez de saltarlo.
const (
	primitiveSampleCap   = 1
	primitiveSampleTotal = 150
)

// primitiveEvaluatedFloors: lugares evaluados por versión y tipo en la muestra,
// medidos en los paquetes fijados. Los pisos de conteo de arriba guardan el
// recorrido; estos guardan la evaluación, que un tope menor encogería sin avisar.
var primitiveEvaluatedFloors = map[string]map[string]int{
	"r4": {
		"base64Binary": 41, "boolean": 150, "canonical": 150, "code": 150, "date": 94, "dateTime": 150, "decimal": 150,
		"id": 150, "instant": 150, "integer": 150, "markdown": 150, "positiveInt": 135, "string": 150, "system:string": 150,
		"system:uri": 150, "time": 3, "unsignedInt": 150, "uri": 150, "url": 150, "xhtml": 150,
	},
	"r4b": {
		"base64Binary": 44, "boolean": 150, "canonical": 150, "code": 150, "date": 98, "dateTime": 150, "decimal": 150,
		"id": 150, "instant": 150, "integer": 150, "markdown": 150, "positiveInt": 135, "string": 150, "system:id": 150,
		"system:string": 21, "system:uri": 150, "time": 3, "unsignedInt": 150, "uri": 150, "url": 150, "xhtml": 150,
	},
	"r5": {
		"base64Binary": 47, "boolean": 150, "canonical": 150, "code": 150, "date": 128, "dateTime": 150, "decimal": 150,
		"id": 150, "instant": 150, "integer": 150, "integer64": 20, "markdown": 150, "positiveInt": 133, "string": 150,
		"system:id": 150, "system:string": 26, "system:uri": 150, "time": 4, "unsignedInt": 150, "uri": 150, "url": 150, "xhtml": 150,
	},
}

// primitiveValuelessFloor y primitiveValuelessEvaluatedFloor: primitivos que solo
// tienen _x (sin valor), hallados y evaluados en la muestra, por versión.
var (
	primitiveValuelessFloor          = map[string]int{"r4": 21, "r4b": 9, "r5": 10}
	primitiveValuelessEvaluatedFloor = map[string]int{"r4": 15, "r4b": 9, "r5": 10}
)

// primitiveMetaEvaluatedFloor: lugares bajo metadatos _x evaluados en la muestra.
var primitiveMetaEvaluatedFloor = map[string]int{"r4": 290, "r4b": 77, "r5": 92}

func TestOfTypeSystemTypeKeepsNoFHIRPrimitiveInTheCorpus(t *testing.T) {
	cache := filepath.Join("..", "build", "corpusdiff", "cache")
	names := make([]string, 0, len(versions))
	for name := range versions {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		version := versions[name]
		t.Run(name, func(t *testing.T) {
			required := os.Getenv("FHIRPATH_CORPUS_REQUIRED") != ""
			exhaustive := os.Getenv("FHIRPATH_CORPUS_EXHAUSTIVE") != ""
			dir, err := fetch(cache, version.core)
			if err != nil && required && !errors.Is(err, errNotPinned) {
				t.Fatalf("FHIRPATH_CORPUS_REQUIRED is set and the package is unavailable: %v", err)
			}
			coreDir := fetchedOrSkip(t, dir, err)
			exDir, err := fetch(cache, version.examples)
			if err != nil && required && !errors.Is(err, errNotPinned) {
				t.Fatalf("FHIRPATH_CORPUS_REQUIRED is set and the package is unavailable: %v", err)
			}
			examplesDir := fetchedOrSkip(t, exDir, err)

			schema := loadQuantitySchema(t, coreDir)
			files, err := filepath.Glob(filepath.Join(examplesDir, "*.json"))
			if err != nil || len(files) == 0 {
				t.Fatalf("no examples in %s: %v", examplesDir, err)
			}
			sort.Strings(files)

			model := version.model()
			count := map[string]int{}
			evaluated := 0
			sampled := map[string]int{}
			for _, file := range files {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				var doc *fhirpath.Document
				perKind := map[string]int{}
				schema.walkResourceWith(data, &placeVisitor{valueless: func(el schemaElement, declared, path string, inMeta bool) {
					// un primitivo que solo tiene _x: nadie lo conserva bajo un tipo System
					kind := "valueless:" + declared
					if strings.HasPrefix(declared, "http://hl7.org/fhirpath/System.") {
						kind = "valueless:system:" + el.fhirType
					}
					count[kind]++
					count["valueless"]++
					if perKind[kind] >= primitiveSampleCap && !exhaustive || sampled[kind] >= primitiveSampleTotal && !exhaustive {
						return
					}
					perKind[kind]++
					sampled[kind]++
					if doc == nil {
						if doc, err = fhirpath.NewDocument(data); err != nil {
							t.Fatalf("%s: %v", filepath.Base(file), err)
						}
					}
					evaluated++
					checkValuelessPlace(t, doc, model, filepath.Base(file), path, declared)
				}, leaf: func(el schemaElement, declared, path string, inMeta bool) {
					kind := declared
					if strings.HasPrefix(declared, "http://hl7.org/fhirpath/System.") {
						kind = "system:" + el.fhirType
					}
					count[kind]++
					if inMeta {
						count["meta"]++
					}
					// un lugar bajo metadatos primitivos es su propia muestra
					key := kind
					if inMeta {
						key = "meta:" + kind
					}
					deep := perKind[key] < primitiveSampleCap && sampled[key] < primitiveSampleTotal
					if !deep && !exhaustive {
						return
					}
					perKind[key]++
					sampled[key]++
					if doc == nil {
						if doc, err = fhirpath.NewDocument(data); err != nil {
							t.Fatalf("%s: %v", filepath.Base(file), err)
						}
					}
					evaluated++
					checkPrimitivePlace(t, doc, model, filepath.Base(file), path, declared, el.fhirType, deep)
				}})
				// los datos del archivo se sueltan antes del siguiente
			}
			t.Logf("%s: %d places evaluated; places by kind %v; evaluated by kind %v", name, evaluated, count, sampled)
			for kind, floor := range primitivePlaceFloors[name] {
				if count[kind] < floor {
					t.Errorf("%s: %d %s places in the examples, want at least %d", name, count[kind], kind, floor)
				}
			}
			for kind, floor := range primitiveEvaluatedFloors[name] {
				if sampled[kind] < floor {
					t.Errorf("%s: %d %s places evaluated, want at least %d", name, sampled[kind], kind, floor)
				}
			}
			if exhaustive {
				for _, gap := range exhaustiveGaps(count, sampled) {
					t.Errorf("%s: %s", name, gap)
				}
			}
			valuelessSampled := 0
			for key, n := range sampled {
				if strings.HasPrefix(key, "valueless:") {
					valuelessSampled += n
				}
			}
			if valuelessSampled == 0 || valuelessSampled < primitiveValuelessEvaluatedFloor[name] {
				t.Errorf("%s: %d primitives with only their _x evaluated, want at least %d and some", name, valuelessSampled, primitiveValuelessEvaluatedFloor[name])
			}
			if count["valueless"] < primitiveValuelessFloor[name] {
				t.Errorf("%s: %d primitives with only their _x in the examples, want at least %d", name, count["valueless"], primitiveValuelessFloor[name])
			}
			mustHave := []string{"string", "code", "dateTime", "boolean", "meta", "system:uri", "system:string"}
			if name != "r4" {
				// el Resource.id y el Element.id de R4 son strings: no hay tipo FHIR id
				mustHave = append(mustHave, "system:id")
			}
			for _, kind := range mustHave {
				if count[kind] == 0 {
					t.Errorf("%s: the walk found no %s place", name, kind)
				}
				if kind != "meta" && sampled[kind] == 0 {
					t.Errorf("%s: no %s place was evaluated", name, kind)
				}
			}
			metaSampled := 0
			for key, n := range sampled {
				if strings.HasPrefix(key, "meta:") {
					metaSampled += n
				}
			}
			if metaSampled == 0 || metaSampled < primitiveMetaEvaluatedFloor[name] {
				t.Errorf("%s: %d places under primitive metadata (_x) evaluated, want at least %d and some", name, metaSampled, primitiveMetaEvaluatedFloor[name])
			}
		})
	}
}

// checkPrimitivePlace afirma, sobre la ruta indexada de un lugar, que la
// navegación llega a un solo ítem y que ofType(System.X) responde como dice la
// definición, y como where($this is System.X) (T3), solo y sobre la unión con un
// literal System.
func checkPrimitivePlace(t *testing.T, doc *fhirpath.Document, model fhirpath.Model, file, path, declared, fhirType string, deep bool) {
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
	// el único tipo System que conserva un lugar de código System, según su definición
	keptBy := ""
	if strings.HasPrefix(declared, "http://hl7.org/fhirpath/System.") && (fhirType == "" || fhirType == "string") {
		keptBy = "String"
	}
	sum := func(form string) string {
		parts := make([]string, len(primitiveSystemTypes))
		for i, system := range primitiveSystemTypes {
			parts[i] = fmt.Sprintf(form, path, system)
		}
		return evaluate(strings.Join(parts, " + "))
	}
	want := "[0]"
	if keptBy != "" {
		want = "[1]"
	}
	if got := sum("(%s).ofType(System.%s).count()"); got != want {
		t.Errorf("%s: ofType(System.X) over %s (declared %s, FHIR type %q) kept %s items in all, want %s", file, path, declared, fhirType, got, want)
	}
	if got := sum("(%s).where($this is System.%s).count()"); got != want {
		t.Errorf("%s: where($this is System.X) over %s (declared %s, FHIR type %q) kept %s items in all, want %s", file, path, declared, fhirType, got, want)
	}
	// la unión con un literal System: se conserva el literal, el lugar por su tipo
	literal := "[1]"
	if keptBy != "" {
		literal = "[2]"
	}
	for _, c := range []string{
		"(%s).combine('x').ofType(System.String).count()",
		"(%s).combine('x').where($this is System.String).count()",
	} {
		if got := evaluate(fmt.Sprintf(c, path)); got != literal {
			t.Errorf("%s: %s over %s = %s, want %s", file, fmt.Sprintf(c, path), declared, got, literal)
		}
	}
	// lo mismo, un tipo System a la vez con un literal de ese tipo mezclado: los
	// que sobreviven son el literal y, para System.String sobre un lugar de código
	// System que la definición llama string, el lugar mismo; el literal va al final,
	// así que es el primero solo cuando el lugar se suelta
	if deep {
		for _, system := range primitiveSystemTypes {
			literal, ok := systemLiterals[system]
			if !ok {
				continue
			}
			mixed := fmt.Sprintf("(%s).combine(%s)", path, literal)
			wantCount := "[1]"
			if system == keptBy {
				wantCount = "[2]"
			}
			if got := evaluate(mixed + ".ofType(System." + system + ").count()"); got != wantCount {
				t.Errorf("%s: %s.ofType(System.%s) over a %s place kept %s, want %s", file, mixed, system, declared, got, wantCount)
			}
			if got := evaluate(mixed + ".where($this is System." + system + ").count()"); got != wantCount {
				t.Errorf("%s: %s.where($this is System.%s) over a %s place kept %s, want %s", file, mixed, system, declared, got, wantCount)
			}
			if got := evaluate(mixed + ".ofType(System." + system + ").last() = " + literal); got != "[true]" {
				t.Errorf("%s: the last survivor of %s.ofType(System.%s) is not the literal: %s", file, mixed, system, got)
			}
		}
	}
	// el control: el nombre del primitivo FHIR declarado conserva el ítem
	if !strings.HasPrefix(declared, "http://hl7.org/fhirpath/System.") {
		if got := evaluate(fmt.Sprintf("(%s).ofType(%s).count()", path, declared)); got != "[1]" {
			t.Errorf("%s: ofType(%s) over %s = %s, want [1]", file, declared, path, got)
		}
	}
}

// exhaustiveGaps devuelve, ordenados, los tipos de lugar que una corrida
// exhaustiva dejó sin evaluar por completo. Los agregados "meta" y "valueless"
// solo suman otros contadores (los lugares bajo _x y los primitivos sin valor):
// no se evalúan por sí mismos y se omiten; los valueless:* se comparan uno a uno.
func exhaustiveGaps(count, sampled map[string]int) []string {
	var gaps []string
	for kind, n := range count {
		if kind == "meta" || kind == "valueless" {
			continue
		}
		if got := sampled[kind] + sampledMeta(sampled, kind); got < n {
			gaps = append(gaps, fmt.Sprintf("exhaustive run evaluated %d of %d %s places", got, n, kind))
		}
	}
	sort.Strings(gaps)
	return gaps
}

// sampledMeta es la cantidad de lugares de un tipo evaluados bajo metadatos _x.
func sampledMeta(sampled map[string]int, kind string) int { return sampled["meta:"+kind] }

// checkValuelessPlace: un primitivo que solo tiene _x se alcanza como un ítem y
// lo suelta todo tipo System que no sea Any (H4), solo y con where($this is ...),
// mientras Any y el nombre FHIR declarado lo conservan. El resultado esperado sale
// de las reglas, no de otra evaluación.
func checkValuelessPlace(t *testing.T, doc *fhirpath.Document, model fhirpath.Model, file, path, declared string) {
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
		t.Errorf("%s: the valueless primitive %s (declared %s) reaches %s items, want [1]", file, path, declared, got)
		return
	}
	for _, system := range primitiveSystemTypes {
		for _, form := range []string{"(%s).ofType(System.%s).count()", "(%s).where($this is System.%s).count()"} {
			expr := fmt.Sprintf(form, path, system)
			if got := evaluate(expr); got != "[0]" {
				t.Errorf("%s: %s = %s, want [0] (a primitive with no value is no System value)", file, expr, got)
			}
		}
	}
	if got := evaluate(fmt.Sprintf("(%s).ofType(System.Any).count()", path)); got != "[1]" {
		t.Errorf("%s: ofType(System.Any) over the valueless %s = %s, want [1]", file, path, got)
	}
	if !strings.HasPrefix(declared, "http://hl7.org/fhirpath/System.") {
		if got := evaluate(fmt.Sprintf("(%s).ofType(%s).count()", path, declared)); got != "[1]" {
			t.Errorf("%s: ofType(%s) over the valueless %s = %s, want [1]", file, declared, path, got)
		}
	}
}

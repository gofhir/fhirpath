package conformance

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode"

	"github.com/gofhir/fhirpath"
)

// ofType(S), con S un tipo System que no sea Any, no conserva ningún primitivo
// FHIR: un filtro de tipo no exige un tipo System, así que el motor no convierte
// nada, y un primitivo FHIR "is not a System.String value" (plan 038). El build R6
// de la página de FHIR, FHIR-53948, commit f9c7a1c, anota los dos ejemplos del
// "both of the following are valid" de R5:
//
//	Patient.name.given.ofType(FHIR.string)   // returns all the given names (as they are fhir strings)
//	Patient.name.given.ofType(System.String) // {} ; returns the empty set, as these are not System.String values
//
// R4, R4B y R5 no dicen el resultado del segundo (R4 y R4B lo dicen de as()):
// aplicar el de R6 es la lectura elegida por el proyecto (CONFORMANCE.md), que
// revierte las respuestas de la tabla de conversión del plan 017. Toda
// expectativa de abajo sale de ese texto, nunca del motor; las tablas de
// conversión las ata al texto de cada versión TestConversionTable.
// Quantity está en la lista: un primitivo FHIR tampoco es un System.Quantity
// (revisión de código del plan 038). El Quantity sin calificar conserva su sentido
// FHIR (plan 037) y tampoco conserva ningún primitivo.
var systemTypeOrder = []string{"Boolean", "String", "Integer", "Long", "Decimal", "Date", "DateTime", "Time", "Quantity"}

// spellings are the ways a System type is asked for: qualified, unqualified
// as FHIRPath capitalizes its types, and qualified in lower case, as R5 writes
// the example ofType(System.string). Unqualified Long is an error with a model
// and is out of scope (plan 017, D4).
func spellings(system string) []string {
	out := []string{"System." + system, "System." + strings.ToLower(system)}
	if system != "Long" {
		out = append(out, system)
	}
	return out
}

func countOf(doc, expr string, opts ...fhirpath.EvalOption) string {
	return evaluateRendered(doc, expr+".count()", opts...)
}

func versionOptions(version string) []fhirpath.EvalOption {
	for _, v := range versionModels {
		if v.name == version {
			return []fhirpath.EvalOption{fhirpath.WithModel(v.model)}
		}
	}
	return nil
}

func isPrimitiveName(name string) bool { return unicode.IsLower(rune(name[0])) }

// choiceDocument writes one extension for every primitive the version's
// Extension.value[x] allows.
func choiceDocument(t *testing.T, types []string) string {
	t.Helper()
	extensions := make([]map[string]any, 0, len(types))
	for _, typ := range types {
		sample, ok := primitiveSamples[typ]
		if !ok {
			t.Fatalf("no sample value for the primitive %s", typ)
		}
		field := "value" + strings.ToUpper(typ[:1]) + typ[1:]
		extensions = append(extensions, map[string]any{"url": "u/" + typ, field: json.RawMessage(sample)})
	}
	doc, err := json.Marshal(map[string]any{"resourceType": "Patient", "extension": extensions})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

func primitiveChoices(version string) []string {
	var out []string
	for _, v := range versionModels {
		if v.name == version {
			for _, typ := range v.model.ChoiceTypes("Extension.value") {
				if isPrimitiveName(typ) {
					out = append(out, typ)
				}
			}
		}
	}
	return out
}

// Una elección lleva su tipo FHIR por su clave, y un primitivo FHIR no es un
// valor System: todo primitivo que la versión admite en value[x] lo suelta todo
// tipo System, en las tres ortografías, en R4, R4B, R5 y sin modelo (plan 038, H1 y
// H3; la elección sin modelo se tipa por su clave, como la lee is()). El control: el
// nombre FHIR conserva el ítem.
func TestOfTypeSystemTypeAChoiceKeepsNoFHIRPrimitive(t *testing.T) {
	for _, version := range []string{"r4", "r4b", "r5", "no model"} {
		choices := primitiveChoices(version)
		if version == "no model" {
			choices = primitiveChoices("r4")
		}
		if len(choices) < 15 {
			t.Fatalf("%s: %d primitives in Extension.value", version, len(choices))
		}
		doc := choiceDocument(t, choices)
		for _, typ := range choices {
			control := fmt.Sprintf("Patient.extension.where(url='u/%s').value.ofType(%s)", typ, typ)
			if got := countOf(doc, control, versionOptions(version)...); got != "[Integer 1]" {
				t.Errorf("%s: %s = %s, want 1: the FHIR name keeps the item", version, control, got)
			}
			for _, system := range systemTypeOrder {
				for _, spelling := range spellings(system) {
					expr := fmt.Sprintf("Patient.extension.where(url='u/%s').value.ofType(%s)", typ, spelling)
					if got := countOf(doc, expr, versionOptions(version)...); got != "[Integer 0]" {
						t.Errorf("%s: %s = %s, want 0 (R6 f9c7a1c: %s is no %s value)", version, expr, got, typ, system)
					}
				}
			}
		}
	}
}

// plainFixtures are elements the models type with a FHIR primitive, one per
// type the Go-side models give a plain element, with the resource that holds
// it. oid, uuid, integer64 and sid have no plain element in the resources, and
// are answered as choices above.
var plainFixtures = []struct{ fhirType, doc, expr string }{
	{"boolean", `{"resourceType":"Patient","active":true}`, "Patient.active"},
	{"string", `{"resourceType":"Patient","name":[{"family":"F"}]}`, "Patient.name.family"},
	{"uri", `{"resourceType":"Patient","implicitRules":"urn:r"}`, "Patient.implicitRules"},
	{"code", `{"resourceType":"Patient","gender":"male"}`, "Patient.gender"},
	{"canonical", `{"resourceType":"Patient","meta":{"profile":["http://example.org/p"]}}`, "Patient.meta.profile"},
	{"positiveInt", `{"resourceType":"Patient","telecom":[{"rank":2}]}`, "Patient.telecom.rank"},
	{"unsignedInt", `{"resourceType":"Bundle","type":"collection","total":3}`, "Bundle.total"},
	{"integer", `{"resourceType":"Questionnaire","status":"draft","item":[{"linkId":"a","type":"string","maxLength":9}]}`, "Questionnaire.item.maxLength"},
	{"instant", `{"resourceType":"Patient","meta":{"lastUpdated":"2020-02-03T04:05:06.007Z"}}`, "Patient.meta.lastUpdated"},
	{"date", `{"resourceType":"Patient","birthDate":"1974-12-25"}`, "Patient.birthDate"},
	{"dateTime", `{"resourceType":"Patient","contact":[{"period":{"start":"2020-02-03T04:05:06Z"}}]}`, "Patient.contact.period.start"},
	{"decimal", `{"resourceType":"Observation","status":"final","code":{"text":"c"},"valueQuantity":{"value":1.5}}`, "Observation.value.ofType(Quantity).value"},
	{"markdown", `{"resourceType":"Questionnaire","status":"draft","description":"**m**"}`, "Questionnaire.description"},
	{"base64Binary", `{"resourceType":"Patient","photo":[{"data":"aGVsbG8="}]}`, "Patient.photo.data"},
	{"time", `{"resourceType":"Patient","extension":[{"url":"u","valueTiming":{"repeat":{"timeOfDay":["04:05:06"]}}}]}`, "Patient.extension.value.ofType(Timing).repeat.timeOfDay"},
	{"url", `{"resourceType":"CapabilityStatement","status":"draft","date":"2020-01-01","kind":"instance","fhirVersion":"4.0.1","format":["json"],"implementation":{"description":"d","url":"http://example.org/u"}}`, "CapabilityStatement.implementation.url"},
	{"xhtml", `{"resourceType":"Patient","text":{"status":"generated","div":"<div xmlns=\"http://www.w3.org/1999/xhtml\">x</div>"}}`, "Patient.text.`div`"},
}

// Un elemento plano leído con modelo tiene el tipo FHIR que le da su definición,
// y ningún tipo System lo conserva. El tipo del fixture se comprueba antes, con
// type(), que no pasa por ofType, y el nombre FHIR es el control que conserva.
func TestOfTypeSystemTypePlainElementsKeepNoFHIRPrimitive(t *testing.T) {
	for _, version := range []string{"r4", "r4b", "r5"} {
		opts := versionOptions(version)
		for _, fx := range plainFixtures {
			if got := evaluateRendered(fx.doc, fx.expr+".type().name", opts...); got != "[String "+fx.fhirType+"]" {
				t.Errorf("%s: %s.type().name = %s, want the fixture's type %s", version, fx.expr, got, fx.fhirType)
				continue
			}
			if got := countOf(fx.doc, fx.expr+".ofType("+fx.fhirType+")", opts...); got != "[Integer 1]" {
				t.Errorf("%s: %s.ofType(%s) = %s, want 1", version, fx.expr, fx.fhirType, got)
			}
			for _, system := range systemTypeOrder {
				for _, spelling := range spellings(system) {
					expr := fx.expr + ".ofType(" + spelling + ")"
					if got := countOf(fx.doc, expr, opts...); got != "[Integer 0]" {
						t.Errorf("%s: %s = %s, want 0 (R6 f9c7a1c: %s is no %s value)", version, expr, got, fx.fhirType, system)
					}
				}
			}
		}
	}
}

// Los ejemplos del texto. R5 fhirpath.html 2.1.9.1.2: "Note that ofType()
// does not have such restrictions - both of the following are valid:
// Patient.name.given.ofType(FHIR.string); Patient.name.given.ofType(System.string);",
// que no dice el resultado del segundo. El build R6 los anota: el primero
// "returns all the given names (as they are fhir strings)", el segundo "{} ;
// returns the empty set, as these are not System.String values" (f9c7a1c).
// El plan 038 aplica esa respuesta a R4, R4B y R5. Sin modelo un elemento plano se
// tipa por su JSON, String, y lo conserva ese nombre System (017 D6, H3).
func TestOfTypeSystemTypeTheSpecificationExamples(t *testing.T) {
	const doc = `{"resourceType":"Patient","name":[{"given":["Ewout","E"]}]}`
	for _, version := range []string{"r4", "r4b", "r5"} {
		opts := versionOptions(version)
		for _, tt := range []struct{ expr, want string }{
			{"Patient.name.given.ofType(FHIR.string)", "[Integer 2]"},
			{"Patient.name.given.ofType(System.string)", "[Integer 0]"},
			{"Patient.name.given.ofType(System.String)", "[Integer 0]"},
		} {
			if got := countOf(doc, tt.expr, opts...); got != tt.want {
				t.Errorf("%s: %s = %s, want %s", version, tt.expr, got, tt.want)
			}
		}
	}
	for _, tt := range []struct{ expr, want string }{
		{"Patient.name.given.ofType(FHIR.string)", "[Integer 2]"},
		{"Patient.name.given.ofType(System.string)", "[Integer 2]"},
	} {
		if got := countOf(doc, tt.expr); got != tt.want {
			t.Errorf("no model: %s = %s, want %s", tt.expr, got, tt.want)
		}
	}
}

// ofType sobre una colección que mezcla primitivos FHIR de todo tipo no conserva
// ninguno bajo un tipo System, y conserva cada uno bajo su propio nombre FHIR.
func TestOfTypeSystemTypeAMixedCollection(t *testing.T) {
	const doc = `{"resourceType":"Patient","active":true,"gender":"male","birthDate":"1970-01-01",` +
		`"name":[{"family":"F","given":["G"]}],"telecom":[{"rank":2}],` +
		`"meta":{"lastUpdated":"2020-01-01T00:00:00Z","profile":["http://example.org/p"]},` +
		`"implicitRules":"urn:r","multipleBirthInteger":3}`
	for _, version := range []string{"r4", "r4b", "r5"} {
		for _, system := range systemTypeOrder {
			result, err := fhirpath.MustCompile("Patient.descendants().ofType(System."+system+")").
				EvaluateWithOptions([]byte(doc), versionOptions(version)...)
			if err != nil {
				t.Fatal(err)
			}
			if len(result) != 0 {
				t.Errorf("%s: descendants().ofType(System.%s) holds %d items, want none", version, system, len(result))
			}
		}
		for fhirType, want := range map[string][]string{
			"code": {"code"}, "date": {"date"}, "instant": {"instant"}, "boolean": {"boolean"},
			"string": {"string", "string"}, "uri": {"uri"}, "positiveInt": {"positiveInt"}, "canonical": {"canonical"},
		} {
			result, err := fhirpath.MustCompile("Patient.descendants().ofType("+fhirType+")").
				EvaluateWithOptions([]byte(doc), versionOptions(version)...)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(result))
			for _, item := range result {
				got = append(got, item.Type())
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s: descendants().ofType(%s) holds %v, want %v", version, fhirType, got, want)
			}
		}
	}
}

// El ítem que conserva un nombre FHIR es el primitivo FHIR mismo: guarda su tipo
// FHIR y lo que lleva su elemento _x. Un nombre System no conserva nada de él
// (plan 038).
func TestOfTypeSystemTypeTheItemKeptKeepsItsTypeAndExtensions(t *testing.T) {
	const doc = `{"resourceType":"Patient","birthDate":"1970-01-01","gender":"male",` +
		`"_birthDate":{"extension":[{"url":"http://example.org/e","valueString":"x"}]},` +
		`"_gender":{"extension":[{"url":"http://example.org/g","valueString":"y"}]}}`
	for _, version := range []string{"r4", "r4b", "r5"} {
		opts := versionOptions(version)
		for _, tt := range []struct{ expr, want string }{
			{"Patient.birthDate.ofType(date).type().name", "[String date]"},
			{"Patient.birthDate.ofType(FHIR.date).extension.value", "[string x]"},
			{"Patient.gender.ofType(code).type().name", "[String code]"},
			{"Patient.gender.ofType(FHIR.code).extension.value", "[string y]"},
			{"Patient.gender.ofType(code).extension.count()", "[Integer 1]"},
			{"Patient.birthDate.ofType(System.DateTime).extension.value", "[]"},
			{"Patient.gender.ofType(System.string).extension.value", "[]"},
			{"Patient.gender.ofType(String).extension.count()", "[Integer 0]"},
		} {
			if got := evaluateRendered(doc, tt.expr, opts...); got != tt.want {
				t.Errorf("%s: %s = %s, want %s", version, tt.expr, got, tt.want)
			}
		}
	}
}

// R5 fhirpath.html 2.1.9.1.2 manda FHIR.integer64 a System.Long, pero desde el
// plan 038 ningún operador de tipo convierte: ofType(System.Long) y
// ofType(System.Integer) sueltan el primitivo en toda versión, y el nombre FHIR lo
// conserva desde R5. R4 y R4B no nombran integer64.
func TestOfTypeSystemTypeInteger64(t *testing.T) {
	const doc = `{"resourceType":"Patient","extension":[{"url":"u","valueInteger64":"9007199254740993"}]}`
	for _, tt := range []struct{ expr, want string }{
		{"Patient.extension.value.ofType(System.Long).count()", "[Integer 0]"},
		{"Patient.extension.value.ofType(System.long).count()", "[Integer 0]"},
		{"Patient.extension.value.ofType(System.Integer).count()", "[Integer 0]"},
		{"Patient.extension.value.ofType(integer64).count()", "[Integer 1]"},
		{"Patient.extension.value.type().name", "[String integer64]"},
	} {
		if got := evaluateRendered(doc, tt.expr, versionOptions("r5")...); got != tt.want {
			t.Errorf("r5: %s = %s, want %s", tt.expr, got, tt.want)
		}
	}
	// Con un modelo R4 o R4B valueInteger64 no es una elección de Extension.value[x],
	// así que la clave no se lee como valor; sin modelo es una elección tipada por su
	// clave, integer64, y ningún tipo System la conserva.
	for _, version := range []string{"r4", "r4b", "no model"} {
		for _, expr := range []string{
			"Patient.extension.value.ofType(System.Long).count()",
			"Patient.extension.value.ofType(System.Integer).count()",
		} {
			if got := evaluateRendered(doc, expr, versionOptions(version)...); got != "[Integer 0]" {
				t.Errorf("%s: %s = %s, want 0", version, expr, got)
			}
		}
	}
}

// Plan 038, H2: un elemento que el modelo tipa como System no tiene tipo
// primitivo FHIR, y se responde por el tipo que el motor le da, como lo hace is():
// con un modelo que nombra el tipo FHIR (FHIRTypes), por el
// structuredefinition-fhir-type de la definición, y un "string" sigue siendo
// System.String (CONFORMANCE.md, "Resource.id, Element.id and Extension.url"). Cada
// oráculo es la extensión de esa ruta en los paquetes núcleo fijados, leída con un
// script al escribir el test: Resource.id y HumanName.id son string en R4 e id en
// R4B y R5; Patient.contact.id y Observation.component.id son string en toda
// versión; Extension.url es uri; string.id es string. Un modelo sin FHIRTypes los
// lee todos como System.String. El nombre System se canoniza primero (017 D4d), así
// que System.string responde como System.String.
func TestOfTypeSystemTypeItemsTypedByASystemName(t *testing.T) {
	const doc = `{"resourceType":"Patient","id":"p1","name":[{"id":"n1","family":"F"}],"gender":"male","_gender":{"id":"g1"},` +
		`"contact":[{"id":"c1"}],"extension":[{"url":"http://example.org/x","valueString":"v"}]}`
	const obs = `{"resourceType":"Observation","status":"final","code":{"text":"c"},"component":[{"id":"k1","code":{"text":"d"}}]}`
	type oracle struct{ r4, r4b, r5 bool } // kept by System.String
	paths := []struct {
		resource, expr string
		kept           oracle
	}{
		{doc, "Patient.id", oracle{true, false, false}},
		{doc, "Patient.name.id", oracle{true, false, false}},
		{doc, "Patient.contact.id", oracle{true, true, true}},
		{doc, "Patient.gender.id", oracle{true, true, true}},
		{doc, "Patient.extension.url", oracle{false, false, false}},
		{obs, "Observation.component.id", oracle{true, true, true}},
	}
	type mode struct {
		name  string
		model fhirpath.Model
		keeps func(oracle) bool
		all   bool // a model without FHIRTypes: every path is System.String
	}
	modes := make([]mode, 0, 2*len(versionModels))
	for _, v := range versionModels {
		modes = append(modes,
			mode{v.name, v.model, func(o oracle) bool {
				return map[string]bool{"r4": o.r4, "r4b": o.r4b, "r5": o.r5}[v.name]
			}, false},
			mode{v.name + " without FHIRTypes", baseModel{v.model}, nil, true})
	}
	for _, m := range modes {
		for _, p := range paths {
			want := "[Integer 1]"
			if !m.all && !m.keeps(p.kept) {
				want = "[Integer 0]"
			}
			for _, name := range []string{"System.String", "System.string", "String"} {
				expr := fmt.Sprintf("%s.ofType(%s).count()", p.expr, name)
				if got := evaluateRendered(p.resource, expr, fhirpath.WithModel(m.model)); got != want {
					t.Errorf("%s: %s = %s, want %s", m.name, expr, got, want)
				}
			}
			// ofType sigue a is(): el nombre canónico, la misma respuesta
			isExpr := fmt.Sprintf("%s.where($this.is(System.String)).count()", p.expr)
			if got := evaluateRendered(p.resource, isExpr, fhirpath.WithModel(m.model)); got != want {
				t.Errorf("%s: %s = %s, want %s", m.name, isExpr, got, want)
			}
			for _, other := range []string{"System.Integer", "System.DateTime", "System.Boolean"} {
				expr := fmt.Sprintf("%s.ofType(%s).count()", p.expr, other)
				if got := evaluateRendered(p.resource, expr, fhirpath.WithModel(m.model)); got != "[Integer 0]" {
					t.Errorf("%s: %s = %s, want 0", m.name, expr, got)
				}
			}
		}
	}
}

// baseModel oculta todo salvo la interfaz Model, así que no implementa
// FHIRTypes: un elemento tipado System se lee como el tipo System.
type baseModel struct{ fhirpath.Model }

// Plan 017, D4c: a primitive written with only its element has no value to
// convert, so ofType(System.X) drops it; ofType(date) and ofType(System.Any)
// keep it, as before.
func TestOfTypeSystemTypeAPrimitiveWithNoValue(t *testing.T) {
	const doc = `{"resourceType":"Patient","_birthDate":{"extension":[{"url":"http://hl7.org/fhir/StructureDefinition/data-absent-reason","valueCode":"unknown"}]}}`
	for _, version := range []string{"r4", "r4b", "r5"} {
		opts := versionOptions(version)
		for _, tt := range []struct{ expr, want string }{
			{"Patient.birthDate.ofType(System.DateTime).count()", "[Integer 0]"},
			{"Patient.birthDate.ofType(System.datetime).count()", "[Integer 0]"},
			{"Patient.birthDate.ofType(DateTime).count()", "[Integer 0]"},
			{"Patient.birthDate.ofType(System.Date).count()", "[Integer 0]"},
			{"Patient.birthDate.ofType(date).count()", "[Integer 1]"},
			{"Patient.birthDate.ofType(System.Any).count()", "[Integer 1]"},
		} {
			if got := evaluateRendered(doc, tt.expr, opts...); got != tt.want {
				t.Errorf("%s: %s = %s, want %s", version, tt.expr, got, tt.want)
			}
		}
	}
	for _, expr := range []string{
		"Patient.birthDate.ofType(System.DateTime).count()",
		"Patient.birthDate.ofType(System.Date).count()",
	} {
		if got := evaluateRendered(doc, expr); got != "[Integer 0]" {
			t.Errorf("no model: %s = %s, want 0", expr, got)
		}
	}
}

// Plan 017, D4d: the namespace is System exactly, and the name ignores case.
// system.String and SYSTEM.String name no System type: with a model they are
// not a type of it either, so asking is an error, as for any unknown namespace
// and name; with none, nothing is of them.
func TestOfTypeSystemTypeSpelling(t *testing.T) {
	const doc = `{"resourceType":"Patient","gender":"male"}`
	const spellingDoc = `{"resourceType":"Patient","id":"p1","gender":"male"}`
	for _, version := range []string{"r4", "r4b", "r5", "no model"} {
		opts := versionOptions(version)
		// El nombre ignora mayúsculas, así que cada ortografía es el mismo filtro: con
		// modelo no conserva ningún code FHIR (plan 038), sin él el elemento plano es el
		// String que le da su JSON (017 D6, H3).
		wantGender := "[Integer 0]"
		if version == "no model" {
			wantGender = "[Integer 1]"
		}
		for _, name := range []string{"System.String", "System.string", "System.STRING", "System.sTrInG"} {
			if got := countOf(doc, "Patient.gender.ofType("+name+")", opts...); got != wantGender {
				t.Errorf("%s: ofType(%s) = %s, want %s: the name ignores case", version, name, got, wantGender)
			}
		}
		for _, name := range []string{"system.String", "SYSTEM.String"} {
			got := countOf(doc, "Patient.gender.ofType("+name+")", opts...)
			if version == "no model" {
				if got != "[Integer 0]" {
					t.Errorf("%s: ofType(%s) = %s, want 0: it names no System type", version, name, got)
				}
			} else if !strings.HasPrefix(got, "error:") {
				t.Errorf("%s: ofType(%s) = %s, want an error: it names no type of the model", version, name, got)
			}
		}
		// The misspelled namespace names no System type in is(), as(), the
		// `as` operator and ofType() alike: an error with a model, and with
		// none a primitive read from the resource is not matched (on main it
		// was: is() true, as() and ofType() the value).
		for _, name := range []string{"system.String", "SYSTEM.String"} {
			for _, element := range []string{"gender", "id"} {
				for _, form := range []struct{ expr, noModel string }{
					{"Patient." + element + ".is(" + name + ")", "[Boolean false]"},
					{"Patient." + element + ".as(" + name + ")", "[]"},
					{"Patient." + element + " as " + name, "[]"},
					{"Patient." + element + ".ofType(" + name + ")", "[]"},
				} {
					got := evaluateRendered(spellingDoc, form.expr, opts...)
					if version == "no model" {
						if got != form.noModel {
							t.Errorf("%s: %s = %s, want %s: it names no System type", version, form.expr, got, form.noModel)
						}
					} else if !strings.HasPrefix(got, "error:") {
						t.Errorf("%s: %s = %s, want an error: it names no type of the model", version, form.expr, got)
					}
				}
			}
		}
		// Any misspelled namespace names no System type, and the answer does
		// not depend on the value: a Quantity, a choice and a date are all
		// unmatched (on main (1 'mg').is(SYSTEM.Quantity) and the choice's
		// were true, and the no model birthDate.is(SYSTEM.Date) too).
		const obsDoc = `{"resourceType":"Observation","status":"final","code":{"text":"c"},"valueQuantity":{"value":1.5,"unit":"mg"}}`
		const birthDoc = `{"resourceType":"Patient","birthDate":"1974-12-25"}`
		for _, tt := range []struct{ doc, expr, want string }{
			{spellingDoc, "(1 'mg').is(SYSTEM.Quantity)", "[Boolean false]"},
			{obsDoc, "Observation.value.is(SYSTEM.Quantity)", "[Boolean false]"},
			{obsDoc, "Observation.value.ofType(SYSTEM.Quantity)", "[]"},
			{birthDoc, "Patient.birthDate.is(SYSTEM.Date)", "[Boolean false]"},
		} {
			got := evaluateRendered(tt.doc, tt.expr, opts...)
			if strings.Contains(tt.expr, "SYSTEM.Date") && version != "no model" {
				if !strings.HasPrefix(got, "error:") {
					t.Errorf("%s: %s = %s, want an error: the model has no Date type", version, tt.expr, got)
				}
			} else if got != tt.want {
				t.Errorf("%s: %s = %s, want %s: it names no System type", version, tt.expr, got, tt.want)
			}
		}
	}
}

// Plan 017, D6: with no model a plain element read from the resource is a FHIR
// primitive of the System type its JSON gives it, and is answered by that
// name; a choice carries its FHIR type from its key and is answered by the
// table. The two differ because only the choice tells its FHIR type
// (CONFORMANCE.md, "Without a model, a FHIR type is a guess").
func TestOfTypeSystemTypeWithNoModel(t *testing.T) {
	const doc = `{"resourceType":"Patient","birthDate":"1974-12-25","meta":{"profile":["http://example.org/p"]},` +
		`"gender":"male","active":true,"telecom":[{"rank":2}],` +
		`"extension":[{"url":"d","valueDate":"2020-02-03"},{"url":"w","valueUrl":"http://example.org/u"},{"url":"c","valueCode":"c"}]}`
	for _, tt := range []struct{ expr, want string }{
		{"Patient.birthDate.ofType(System.Date).count()", "[Integer 1]"},
		{"Patient.birthDate.ofType(System.date).count()", "[Integer 1]"},
		{"Patient.birthDate.ofType(Date).count()", "[Integer 1]"},
		{"Patient.birthDate.ofType(System.DateTime).count()", "[Integer 0]"},
		{"Patient.meta.profile.ofType(System.String).count()", "[Integer 1]"},
		{"Patient.gender.ofType(System.String).count()", "[Integer 1]"},
		{"Patient.active.ofType(System.Boolean).count()", "[Integer 1]"},
		{"Patient.telecom.rank.ofType(System.Integer).count()", "[Integer 1]"},
		// una elección es un primitivo FHIR del tipo que nombra su clave, y todo nombre
		// System lo suelta, como is(System.X) es false de él (plan 038, H3)
		{"Patient.extension.where(url='d').value.ofType(System.DateTime).count()", "[Integer 0]"},
		{"Patient.extension.where(url='d').value.ofType(System.Date).count()", "[Integer 0]"},
		{"Patient.extension.where(url='d').value.is(System.DateTime)", "[Boolean false]"},
		{"Patient.extension.where(url='d').value.ofType(date).count()", "[Integer 1]"},
		{"Patient.extension.where(url='w').value.ofType(System.String).count()", "[Integer 0]"},
		{"Patient.extension.where(url='c').value.ofType(System.String).count()", "[Integer 0]"},
		{"Patient.extension.where(url='c').value.ofType(code).count()", "[Integer 1]"},
		// la misma clave alcanzada por nombre es un elemento plano tipado por su JSON,
		// String (A3): se conserva, como is(System.String) es true de él
		{"Patient.extension.valueCode.ofType(System.String).count()", "[Integer 1]"},
		{"Patient.extension.valueCode.is(System.String)", "[Boolean true]"},
		{"Patient.extension.where(url='c').first().value.ofType(System.String).count()", "[Integer 0]"},
		{"Patient.extension.where(url='c').first().value.is(System.String)", "[Boolean false]"},
		{"Patient.extension.where(url='c').value.ofType(System.Any).count()", "[Integer 1]"},
		// descendants() alcanza una elección por su clave, como extension.valueCode: un
		// elemento plano tipado por su JSON. Los String son meta.profile, gender, las tres
		// urls, y valueUrl y valueCode (valueDate es un Date).
		{"Patient.descendants().ofType(System.String).count()", "[Integer 7]"},
		{"Patient.descendants().where($this.is(System.String)).count()", "[Integer 7]"},
		{"Patient.descendants().ofType(System.Boolean).count()", "[Integer 1]"},
	} {
		if got := evaluateRendered(doc, tt.expr); got != tt.want {
			t.Errorf("no model: %s = %s, want %s", tt.expr, got, tt.want)
		}
	}
}

// Plan 017, D5: what the table does not touch keeps its answers. is() and
// as() are not routed through it ("The primary exception is the is()
// operation, where the difference is explicit": Patient.name.given.is(System.string).not()),
// ofType by a FHIR name still requires the declared type, a System value is
// only a System type, and a Quantity is still a Quantity.
func TestOfTypeSystemTypeUnchangedAnswers(t *testing.T) {
	const doc = `{"resourceType":"Observation","status":"final","code":{"text":"c"},` +
		`"valueQuantity":{"value":1.5,"unit":"mg"},"interpretation":[{"text":"t"}],` +
		`"issued":"2020-02-03T04:05:06.007Z"}`
	const patient = `{"resourceType":"Patient","gender":"male","name":[{"given":["Ewout"]}]}`
	// A name written in the System namespace that is no System type names
	// nothing a FHIR primitive is: is() says false, and as() and ofType() are
	// empty, in every version and with no model (plan 017, D5; code review R1
	// and R2).
	const withID = `{"resourceType":"Patient","id":"p1","gender":"male"}`
	for _, version := range []string{"r4", "r4b", "r5", "no model"} {
		for _, tt := range []struct{ expr, want string }{
			{"Patient.gender.as(System.code)", "[]"},
			{"Patient.gender as System.code", "[]"},
			{"Patient.gender.is(System.code)", "[Boolean false]"},
			{"Patient.id.as(System.id)", "[]"},
			{"Patient.gender.ofType(System.code)", "[]"},
		} {
			if got := evaluateRendered(withID, tt.expr, versionOptions(version)...); got != tt.want {
				t.Errorf("%s: %s = %s, want %s", version, tt.expr, got, tt.want)
			}
		}
	}
	for _, version := range []string{"r4", "r4b", "r5"} {
		opts := versionOptions(version)
		for _, tt := range []struct{ doc, expr, want string }{
			{patient, "Patient.gender is code", "[Boolean true]"},
			{patient, "Patient.gender is string", "[Boolean true]"},
			{patient, "Patient.name.given.is(FHIR.string)", "[Boolean true]"},
			{patient, "Patient.name.given.is(System.string).not()", "[Boolean true]"},
			{patient, "Patient.name.given.getValue().is(System.string)", "[Boolean true]"},
			{patient, "Patient.gender.as(System.String).count()", "[Integer 0]"},
			{patient, "Patient.gender.as(code).count()", "[Integer 1]"},
			{patient, "Patient.gender.ofType(code).count()", "[Integer 1]"},
			{patient, "Patient.gender.ofType(FHIR.code).count()", "[Integer 1]"},
			{patient, "Patient.gender.ofType(string).count()", "[Integer 0]"},
			{patient, "Patient.gender.ofType(FHIR.string).count()", "[Integer 0]"},
			{patient, "Patient.name.given.ofType(string).count()", "[Integer 1]"},
			{patient, "Patient.gender.ofType(System.Any).count()", "[Integer 1]"},
			{patient, "'a'.ofType(System.String).count()", "[Integer 1]"},
			{patient, "'a'.ofType(String).count()", "[Integer 1]"},
			{patient, "'a'.ofType(string).count()", "[Integer 0]"},
			{patient, "1.ofType(System.Integer).count()", "[Integer 1]"},
			{patient, "1.ofType(System.Long).count()", "[Integer 0]"},
			{patient, "Patient.gender.getValue().ofType(System.String).count()", "[Integer 1]"},
			{patient, "Patient.gender.getValue().ofType(code).count()", "[Integer 0]"},
			{doc, "Observation.value.ofType(Quantity).count()", "[Integer 1]"},
			// plan 037 (FP-35): un Quantity FHIR no es un valor System.Quantity
			{doc, "Observation.value.ofType(System.Quantity).count()", "[Integer 0]"},
			{doc, "Observation.value.ofType(System.String).count()", "[Integer 0]"},
			{doc, "1 'mg'.ofType(System.Quantity).count()", "[Integer 1]"},
			{doc, "Observation.interpretation.ofType(CodeableConcept).count()", "[Integer 1]"},
		} {
			if got := evaluateRendered(tt.doc, tt.expr, opts...); got != tt.want {
				t.Errorf("%s: %s = %s, want %s", version, tt.expr, got, tt.want)
			}
		}
	}
}

// Para un primitivo FHIR singleton X, X.ofType(S) es vacío para todo tipo System
// S, antes de R5 y desde R5, y el orden de las claves del recurso no cambia nada.
// La expectativa sale de la regla (plan 038, H1), no de evaluar X.
func TestOfTypeSystemTypeKeepsTheItemOrNothing(t *testing.T) {
	for _, version := range []string{"r4", "r5"} {
		opts := versionOptions(version)
		for _, fx := range plainFixtures {
			reordered := reverseKeys(t, fx.doc)
			for _, system := range systemTypeOrder {
				expr := fx.expr + ".ofType(System." + system + ")"
				got := evaluateRendered(fx.doc, expr, opts...)
				// la regla (plan 038, H1): ningún tipo System conserva un primitivo
				// FHIR, así que la respuesta esperada es vacía y la cuenta 0
				if got != "[]" {
					t.Errorf("%s: %s = %s, want []", version, expr, got)
				}
				if count := evaluateRendered(fx.doc, expr+".count()", opts...); count != "[Integer 0]" {
					t.Errorf("%s: %s counts %s, want 0", version, expr, count)
				}
				if again := evaluateRendered(reordered, expr, opts...); again != got {
					t.Errorf("%s: %s = %s, but %s with the keys reversed", version, expr, got, again)
				}
			}
		}
	}
}

// reverseKeys rewrites a JSON document with the keys of every object in
// reverse alphabetical order.
func reverseKeys(t *testing.T, doc string) string {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}
	var write func(v any) string
	write = func(v any) string {
		switch x := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Sort(sort.Reverse(sort.StringSlice(keys)))
			parts := make([]string, len(keys))
			for i, k := range keys {
				kb, _ := json.Marshal(k)
				parts[i] = string(kb) + ":" + write(x[k])
			}
			return "{" + strings.Join(parts, ",") + "}"
		case []any:
			parts := make([]string, len(x))
			for i, e := range x {
				parts[i] = write(e)
			}
			return "[" + strings.Join(parts, ",") + "]"
		default:
			b, _ := json.Marshal(x)
			return string(b)
		}
	}
	return write(v)
}

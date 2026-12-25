package conformance

import (
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/types"
)

// Plan 038: ofType(System.X) no conserva ningún primitivo FHIR, como dice el build
// R6 de la página de FHIR (fhir-r6-build, FHIR-53948, commit f9c7a1c):
//
//	Patient.name.given.ofType(System.String) // {} ; returns the empty set, as these are not System.String values
//
// Para R4, R4B y R5 es la lectura elegida por el proyecto (CONFORMANCE.md). Cada
// valor esperado sale de ese texto y del valor System que guarda getValue() de un
// primitivo; ninguno se lee de una corrida del motor.

// getValueFixtures: un primitivo FHIR de cada tipo con valor System, y el tipo
// System de ese valor. R5 fhirpath.html 2.1.9.1.2: "all FHIR primitives have the
// operation getValue() defined". getValue() expone el valor System guardado, que
// no es el de la tabla de conversión: el valor de un date FHIR es un System.Date
// (el contrato existente `birthDate.value is System.Date`), donde la tabla manda
// date a System.DateTime (plan 038, B1, C1).
var getValueFixtures = []struct{ fhirType, doc, expr, system string }{
	{"boolean", `{"resourceType":"Patient","active":true}`, "Patient.active", "Boolean"},
	{"string", `{"resourceType":"Patient","name":[{"family":"F"}]}`, "Patient.name.family", "String"},
	{"uri", `{"resourceType":"Patient","implicitRules":"urn:r"}`, "Patient.implicitRules", "String"},
	{"code", `{"resourceType":"Patient","gender":"male"}`, "Patient.gender", "String"},
	{"markdown", `{"resourceType":"Questionnaire","status":"draft","description":"**m**"}`, "Questionnaire.description", "String"},
	{"base64Binary", `{"resourceType":"Patient","photo":[{"data":"aGVsbG8="}]}`, "Patient.photo.data", "String"},
	{"positiveInt", `{"resourceType":"Patient","telecom":[{"rank":2}]}`, "Patient.telecom.rank", "Integer"},
	{"unsignedInt", `{"resourceType":"Bundle","type":"collection","total":3}`, "Bundle.total", "Integer"},
	{"decimal", `{"resourceType":"Observation","status":"final","code":{"text":"c"},"valueQuantity":{"value":1.5}}`, "Observation.value.ofType(Quantity).value", "Decimal"},
	{"date", `{"resourceType":"Patient","birthDate":"1974-12-25"}`, "Patient.birthDate", "Date"},
	{"dateTime", `{"resourceType":"Patient","contact":[{"period":{"start":"2020-02-03T04:05:06Z"}}]}`, "Patient.contact.period.start", "DateTime"},
	{"instant", `{"resourceType":"Patient","meta":{"lastUpdated":"2020-02-03T04:05:06.007Z"}}`, "Patient.meta.lastUpdated", "DateTime"},
	{"time", `{"resourceType":"Patient","extension":[{"url":"u","valueTiming":{"repeat":{"timeOfDay":["04:05:06"]}}}]}`, "Patient.extension.value.ofType(Timing).repeat.timeOfDay", "Time"},
}

// El primitivo FHIR lo suelta todo nombre System y su getValue() es el valor
// System, que conserva el único tipo System que tiene y ningún otro (T1, con sus contrapruebas).
func TestOfTypeSystemTypeGetValueIsTheSystemValue(t *testing.T) {
	for _, version := range []string{"r4", "r4b", "r5"} {
		opts := versionOptions(version)
		for _, fx := range getValueFixtures {
			if got := evaluateRendered(fx.doc, fx.expr+".type().name", opts...); got != "[String "+fx.fhirType+"]" {
				t.Fatalf("%s: %s.type().name = %s, want the fixture's type %s", version, fx.expr, got, fx.fhirType)
			}
			value := fx.expr + ".getValue()"
			if got := evaluateRendered(fx.doc, value+".type().namespace", opts...); got != "[String System]" {
				t.Errorf("%s: %s.type().namespace = %s, want System", version, value, got)
			}
			for _, system := range systemTypeOrder {
				for _, spelling := range spellings(system) {
					wantValue := "[Integer 0]"
					if system == fx.system {
						wantValue = "[Integer 1]"
					}
					if got := countOf(fx.doc, value+".ofType("+spelling+")", opts...); got != wantValue {
						t.Errorf("%s: %s.ofType(%s) = %s, want %s", version, value, spelling, got, wantValue)
					}
					if got := countOf(fx.doc, fx.expr+".ofType("+spelling+")", opts...); got != "[Integer 0]" {
						t.Errorf("%s: %s.ofType(%s) = %s, want 0 (R6 f9c7a1c)", version, fx.expr, spelling, got)
					}
				}
			}
		}
	}
}

// integer64 de R5: su getValue() ya no es un valor FHIR; el primitivo en sí solo
// lo conserva integer64.
func TestOfTypeSystemTypeInteger64GetValue(t *testing.T) {
	const doc = `{"resourceType":"Patient","extension":[{"url":"u","valueInteger64":"9007199254740993"}]}`
	opts := versionOptions("r5")
	for _, tt := range []struct{ expr, want string }{
		{"Patient.extension.value.getValue().type().namespace", "[String System]"},
		{"Patient.extension.value.ofType(System.Long).count()", "[Integer 0]"},
		{"Patient.extension.value.ofType(integer64).count()", "[Integer 1]"},
	} {
		if got := evaluateRendered(doc, tt.expr, opts...); got != tt.want {
			t.Errorf("r5: %s = %s, want %s", tt.expr, got, tt.want)
		}
	}
}

// T4 (reemplaza el pin de 037 E7 mientras regía 017): un primitivo FHIR, un
// Quantity FHIR y un Age bajo sus nombres System responden igual a is(), is, as(),
// as y ofType(). Con modelo todos dan false / vacío; sin él un elemento plano se
// tipa por su JSON (017 D6) y es ese tipo System en toda forma, y un Quantity leído
// de la clave de una elección no es ninguno.
func TestPrimitivesAndQuantitiesUnderSystemNamesAnswerAlike(t *testing.T) {
	const patient = `{"resourceType":"Patient","gender":"male","birthDate":"1974-12-25","name":[{"family":"F"}]}`
	items := []struct {
		name, resource, expr string
		noModelKept          map[string]bool
	}{
		{"code", patient, "Patient.gender", map[string]bool{"System.String": true}},
		{"string", patient, "Patient.name.family", map[string]bool{"System.String": true}},
		{"date", patient, "Patient.birthDate", map[string]bool{"System.Date": true}},
		{"Quantity", oftypeFixtureObs, "Observation.value", nil},
		{"Age", sysFixtureCondition, "Condition.onset", nil},
		{"Duration", sysFixtureMedReq, "MedicationRequest.dispenseRequest.expectedSupplyDuration", nil},
	}
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, item := range items {
				if got := evalOrFatal(t, mode.model, item.resource, "("+item.expr+").count()"); got != "[1]" {
					t.Fatalf("%s: the control has count %s, want [1]", item.name, got)
				}
				for _, system := range []string{"System.String", "System.Date", "System.DateTime", "System.Quantity"} {
					kept := mode.model == nil && item.noModelKept[system]
					for _, form := range typeForms {
						expr := form.build(item.expr, system)
						if got, want := evalOrFatal(t, mode.model, item.resource, expr), form.want(kept); got != want {
							t.Errorf("%s: %s = %s, want %s (is, as and ofType answer alike)", item.name, expr, got, want)
						}
					}
				}
			}
			// los valores System, por contraste: los conserva su propio tipo en toda forma
			for _, c := range []struct{ expr, system string }{
				{"'a'", "System.String"}, {"5 'mg'", "System.Quantity"}, {"@2020-01-02", "System.Date"},
			} {
				for _, form := range typeForms {
					expr := form.build(c.expr, c.system)
					if got, want := evalOrFatal(t, mode.model, patient, expr), form.want(true); got != want {
						t.Errorf("%s = %s, want %s", expr, got, want)
					}
				}
			}
		})
	}
}

// El ofType del registro responde como el evaluador para primitivos FHIR leídos
// de un recurso (T1c), intercalados con valores System en una entrada, y una
// cadena con where() y select() en que cada parte aporta sus propios ítems.
func TestRegistryOfTypeKeepsNoFHIRPrimitive(t *testing.T) {
	const patient = `{"resourceType":"Patient","id":"p1","name":[{"id":"a","given":["Ana","Maria"]},{"id":"b","given":["Luz"]}],"gender":"male"}`
	for _, mode := range membershipModes() {
		if mode.model == nil {
			continue
		}
		t.Run(mode.name, func(t *testing.T) {
			ctx := registryContext(patient, mode.model)
			// primitivos FHIR del recurso con literales System entre ellos:
			// Ana, 'x', Maria, 'y', Luz
			mixed := collectItems(t, mode.model, patient,
				"name.select(iif(id = 'a', given.first(), 'x')).combine(name.given[1]).combine('y').combine(name.given[2])")
			if len(mixed) != 5 {
				t.Fatalf("the mixed input has %d items, want 5", len(mixed))
			}
			for _, tt := range []struct {
				typeName string
				want     string
			}{
				{"System.String", "[x, y]"},
				{"System.string", "[x, y]"},
				{"String", "[x, y]"},
				{"System.Integer", "[]"},
				{"string", "[Ana, Maria, Luz]"},
				{"FHIR.string", "[Ana, Maria, Luz]"},
				{"System.Any", "[Ana, x, Maria, y, Luz]"},
			} {
				out, err := callRegistry(t, ctx, "ofType", mixed, tt.typeName)
				if err != nil {
					t.Errorf("registry ofType(%s): %v", tt.typeName, err)
					continue
				}
				if got := out.String(); got != tt.want {
					t.Errorf("registry ofType(%s) of the mixed input = %s, want %s", tt.typeName, got, tt.want)
				}
				if tt.typeName == "System.String" && (out[0] != mixed[1] || out[1] != mixed[3]) {
					t.Errorf("registry ofType(System.String) did not keep the input's own items 1 and 3: %v", out)
				}
			}
			// el registro y la expresión coinciden, un primitivo del recurso por cada
			// ortografía (salvo las comprobaciones de argumento propias del registro)
			for _, name := range []string{"System.String", "System.string", "String", "System.Date"} {
				fhirItems := collectItems(t, mode.model, patient, "Patient.gender")
				out, err := callRegistry(t, ctx, "ofType", fhirItems, name)
				if err != nil {
					t.Errorf("registry ofType(%s) of gender: %v", name, err)
					continue
				}
				if len(out) != 0 {
					t.Errorf("registry ofType(%s) of a FHIR code kept %d items, want 0", name, len(out))
				}
			}
			for _, tt := range []struct{ expr, want string }{
				{"name.where(given.ofType(System.String).exists()).id", "[]"},
				{"name.where(given.ofType(string).exists()).id", "[a, b]"},
				{"name.select(given.ofType(System.String)).count()", "[0]"},
				{"name.select(given.ofType(string)).count()", "[3]"},
				// solo algunas partes aportan un valor System: cada predicado y cada
				// proyección se evalúa contra su propia parte
				{"name.where(iif(id = 'a', 'x', given.first()).ofType(System.String).exists()).id", "[a]"},
				{"name.where(iif(id = 'a', 'x', given.first()).ofType(string).exists()).id", "[b]"},
				{"name.select(iif(id = 'b', 'z', given.first()).ofType(System.String))", "[z]"},
				{"name.select(iif(id = 'b', 'z', given.first()).ofType(string))", "[Ana]"},
			} {
				if err := fhirpath.MustCompile(tt.expr).Analyze(mode.model, "Patient"); err != nil {
					t.Errorf("%s: Analyze: %v", tt.expr, err)
				}
				if got := evalOrFatal(t, mode.model, patient, tt.expr); got != tt.want {
					t.Errorf("%s = %s, want %s", tt.expr, got, tt.want)
				}
			}
		})
	}
}

// Tipado estático aguas abajo de ofType(System.String) (plan 038, A7, B3, C2).
// Analyze quita el espacio System, así que toma el valor filtrado por string de
// todos modos. Deben analizarse, con modelo: un literal System y una elección FHIR
// filtrada por un nombre System. Un String System no tiene id, así que
// 'a'.ofType(System.String).id debería rechazarse: hoy se acepta, una brecha
// conocida de Analyze anotada aquí y dejada a su propio incremento.
func TestAnalyzeAfterOfTypeSystemString(t *testing.T) {
	for _, v := range versionModels {
		for _, tt := range []struct{ root, expr string }{
			{"Observation", "Observation.value.ofType(System.String)"},
			{"Observation", "Observation.value.ofType(System.String).exists()"},
			{"Observation", "Observation.value.ofType(String).empty()"},
			{"Patient", "'a'.ofType(System.String).length()"},
			{"Patient", "Patient.gender.ofType(System.String).count()"},
		} {
			if err := fhirpath.MustCompile(tt.expr).Analyze(v.model, tt.root); err != nil {
				t.Errorf("%s: %s: Analyze: %v", v.name, tt.expr, err)
			}
		}
		// el primitivo FHIR que conserva el Patient.id de R4 (System.String) tiene
		// metadatos: su id se analiza
		if v.name == "r4" {
			if err := fhirpath.MustCompile("Patient.id.ofType(System.String).id").Analyze(v.model, "Patient"); err != nil {
				t.Errorf("r4: Patient.id.ofType(System.String).id: Analyze: %v", err)
			}
		}
		// Control: el nombre FHIR conserva el tipo aguas abajo, así que una propiedad
		// desconocida se rechaza.
		for _, expr := range []string{"Patient.gender.ofType(code).nonexistent", "Observation.value.ofType(string).nonexistent"} {
			root := strings.SplitN(expr, ".", 2)[0]
			if err := fhirpath.MustCompile(expr).Analyze(v.model, root); err == nil {
				t.Errorf("%s: %s: Analyze accepted an unknown property", v.name, expr)
			}
		}
		// Brecha conocida (C2), un fallo esperado: Analyze quita el espacio System y
		// pierde el tipo, así que acepta esto. Si uno se rechaza, la brecha se cerró:
		// volver el caso una aserción firme.
		for _, expr := range []string{
			"'a'.ofType(System.String).id",
			"'a'.ofType(System.String).nonexistent",
			"Patient.gender.ofType(System.String).nonexistent",
			"Observation.value.ofType(System.String).nonexistent",
		} {
			root := "Patient"
			if strings.HasPrefix(expr, "Observation") {
				root = "Observation"
			}
			if err := fhirpath.MustCompile(expr).Analyze(v.model, root); err != nil {
				t.Errorf("%s: %s: the known Analyze gap has closed (%v): make this a hard assertion", v.name, expr, err)
			}
		}
	}
}

// Los nombres System sin calificar que mencionan las notas de migración siguen
// funcionando como nombres System, y lo que los reemplaza conserva el valor del
// primitivo: given.select(getValue()) guarda los strings System, y los nombres FHIR
// los ítems mismos (CONFORMANCE.md, notas de migración; plan 038, B5).
func TestOfTypeSystemTypeMigrationReplacements(t *testing.T) {
	const doc = `{"resourceType":"Patient","name":[{"given":["Ana","Maria"]}],"meta":{"lastUpdated":"2020-02-03T04:05:06Z"}}`
	for _, v := range versionModels {
		for _, tt := range []struct{ expr, want string }{
			{"Patient.name.given.ofType(String)", "[]"},
			{"Patient.name.given.ofType(string)", "[Ana, Maria]"},
			{"Patient.name.given.select(getValue()).ofType(String)", "[Ana, Maria]"},
			{"Patient.name.given.select(toString()).ofType(System.String)", "[Ana, Maria]"},
			{"Patient.meta.lastUpdated.ofType(DateTime)", "[]"},
			{"Patient.meta.lastUpdated.ofType(instant).count()", "[1]"},
			{"Patient.meta.lastUpdated.getValue().ofType(System.DateTime).count()", "[1]"},
		} {
			if got := evalOrFatal(t, v.model, doc, tt.expr); got != tt.want {
				t.Errorf("%s: %s = %s, want %s", v.name, tt.expr, got, tt.want)
			}
		}
	}
}

// modesWithAndWithoutFHIRTypes: sin modelo, y el modelo de cada versión con la
// interfaz FHIRTypes y oculto tras un Model base (siete modos).
func modesWithAndWithoutFHIRTypes() []struct {
	name  string
	model fhirpath.Model
} {
	modes := make([]struct {
		name  string
		model fhirpath.Model
	}, 0, 1+2*len(versionModels))
	modes = append(modes, struct {
		name  string
		model fhirpath.Model
	}{"no model", nil})
	for _, v := range versionModels {
		modes = append(modes,
			struct {
				name  string
				model fhirpath.Model
			}{v.name, v.model},
			struct {
				name  string
				model fhirpath.Model
			}{v.name + " without FHIRTypes", baseModel{v.model}})
	}
	return modes
}

// Revisión de código del plan 038, hallazgo 1: un primitivo sin valor que quien
// llama tipó a mano con un nombre System (NewObjectValueWithType(..., "String")) no
// tiene valor que comparar, así que ofType(String) y ofType(System.String) lo
// sueltan, en todo modo, en la expresión y en el registro; System.Any lo conserva.
func TestOfTypeSystemTypeAValuelessTypedObjectIsDropped(t *testing.T) {
	valueless := types.NewObjectValueWithType([]byte(`{"id":"x"}`), "String")
	if !types.IsValueless(valueless) {
		t.Fatal("the fixture is not a valueless primitive")
	}
	for _, mode := range modesWithAndWithoutFHIRTypes() {
		opts := []fhirpath.EvalOption{fhirpath.WithVariable("v", types.Collection{valueless})}
		if mode.model != nil {
			opts = append(opts, fhirpath.WithModel(mode.model))
		}
		for _, tt := range []struct{ expr, want string }{
			{"%v.ofType(String).count()", "[0]"},
			{"%v.ofType(System.String).count()", "[0]"},
			{"%v.ofType(System.string).count()", "[0]"},
			{"%v.ofType(System.Any).count()", "[1]"},
			{"%v.ofType(Any).count()", "[1]"},
		} {
			got, err := fhirpath.MustCompile(tt.expr).EvaluateWithOptions([]byte(`{"resourceType":"Patient"}`), opts...)
			if err != nil {
				t.Errorf("%s: %s: %v", mode.name, tt.expr, err)
				continue
			}
			if got.String() != tt.want {
				t.Errorf("%s: %s = %s, want %s", mode.name, tt.expr, got.String(), tt.want)
			}
		}
		ctx := registryContext(`{"resourceType":"Patient"}`, mode.model)
		for name, want := range map[string]int{"String": 0, "System.String": 0, "System.Any": 1} {
			out, err := callRegistry(t, ctx, "ofType", types.Collection{valueless}, name)
			if err != nil || len(out) != want {
				t.Errorf("%s: registry ofType(%s) = %d items, %v, want %d", mode.name, name, len(out), err, want)
			}
		}
	}
}

// Revisión de código del plan 038, hallazgo 2: el Long sin calificar no nombra
// ningún tipo de un modelo, un error en el evaluador (A5); el registro no revisa el
// especificador y no conserva nada de un primitivo FHIR (A7). System.Long es un
// tipo System y suelta el primitivo.
func TestOfTypeSystemTypeBareLong(t *testing.T) {
	const doc = `{"resourceType":"Patient","gender":"male"}`
	for _, v := range versionModels {
		got := evaluateRendered(doc, "Patient.gender.ofType(Long).count()", fhirpath.WithModel(v.model))
		if !strings.HasPrefix(got, "error:") {
			t.Errorf("%s: ofType(Long) = %s, want an error: no such type in the model", v.name, got)
		}
		if got := evaluateRendered(doc, "Patient.gender.ofType(System.Long).count()", fhirpath.WithModel(v.model)); got != "[Integer 0]" {
			t.Errorf("%s: ofType(System.Long) = %s, want 0", v.name, got)
		}
		ctx := registryContext(doc, v.model)
		out, err := callRegistry(t, ctx, "ofType", collectItems(t, v.model, doc, "Patient.gender"), "Long")
		if err != nil || len(out) != 0 {
			t.Errorf("%s: registry ofType(Long) = %d items, %v, want none and no error", v.name, len(out), err)
		}
	}
}

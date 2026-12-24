package conformance

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/types"
)

// Plan 037 (FP-35): ofType(System.Quantity) no conserva ningún ítem FHIR. Los
// valores esperados salen del texto del build R6 (fhir-r6-build: "ofType() does
// not have such restrictions", y `ofType(System.String)` devuelve el conjunto
// vacío "as these are not System.String values"), nunca de correr este motor.
// Para R4, R4B y R5 es una lectura elegida (CONFORMANCE.md), no un dictamen.

const (
	// Observation con un Quantity en cada forma que la regla debe cubrir. Cada
	// componente lleva un id para distinguir los sobrevivientes.
	oftypeFixtureObs = `{"resourceType":"Observation","id":"o1","status":"final","code":{"text":"x"},
"valueQuantity":{"value":5.4,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"},
"extension":[{"url":"http://x/age","valueAge":{"value":40,"unit":"years","system":"http://unitsofmeasure.org","code":"a"}}],
"component":[
{"id":"ucum","code":{"text":"a"},"valueQuantity":{"value":1,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}},
{"id":"local","code":{"text":"b"},"valueQuantity":{"value":2,"unit":"tablet"}},
{"id":"other","code":{"text":"c"},"valueQuantity":{"value":3,"unit":"u","system":"http://example.org/units","code":"u"}},
{"id":"nocode","code":{"text":"d"},"valueQuantity":{"value":4,"unit":"x"}},
{"id":"money","code":{"text":"e"},"valueQuantity":{"value":9.5,"unit":"USD","system":"urn:iso:std:iso:4217","code":"USD"}}]}`
	oftypeFixturePatient = `{"resourceType":"Patient","id":"p1","name":[{"given":["Ana","Maria"]},{"given":["Luz"]}]}`
)

// oftypeFHIRItems son los ítems FHIR del T1: cada uno, un solo ítem.
var oftypeFHIRItems = []struct{ name, resource, expr string }{
	{"Quantity, UCUM", oftypeFixtureObs, "Observation.component[0].value"},
	{"Quantity, local unit", oftypeFixtureObs, "Observation.component[1].value"},
	{"Quantity, other system", oftypeFixtureObs, "Observation.component[2].value"},
	{"Quantity, no code", oftypeFixtureObs, "Observation.component[3].value"},
	{"MoneyQuantity, ISO 4217", oftypeFixtureObs, "Observation.component[4].value"},
	{"Observation.value", oftypeFixtureObs, "Observation.value"},
	{"Age by the choice key", sysFixtureCondition, "Condition.onset"},
	{"Age in an extension", oftypeFixtureObs, "Observation.extension[0].value"},
	{"Duration", sysFixtureMedReq, "MedicationRequest.dispenseRequest.expectedSupplyDuration"},
	{"Distance", sysFixtureParameters, "Parameters.parameter[0].value"},
	{"Count", sysFixtureParameters, "Parameters.parameter[1].value"},
	{"SimpleQuantity", sysFixtureObs, "Observation.referenceRange.low"},
}

// TestOfTypeSystemQuantityKeepsNoFHIRItem es el T1: cada ítem FHIR, con cada
// ortografía, en R4, R4B, R5 y sin modelo; y los Quantity del sistema, que
// ofType(System.Quantity) conserva.
func TestOfTypeSystemQuantityKeepsNoFHIRItem(t *testing.T) {
	// text: ofType(System.Quantity) vacío (E1), el resto como hasta ahora
	names := []struct {
		typeName string
		kept     bool
		label    string
	}{
		{"System.Quantity", false, "text: " + citeR6Build},
		{"System.quantity", false, "policy (E1, 017 D4d): the lowercase System spelling is the same filter"},
		{"SYSTEM.Quantity", false, "text: the namespace is spelled System; " + citeNamespace},
		{"Quantity", true, "ref: the unqualified name keeps every FHIR Quantity and its specializations"},
		{"FHIR.Quantity", true, "text: the item is a FHIR.Quantity or a specialization of it"},
		{"Any", true, "policy: every item"},
		{"System.Any", true, "policy: every item"},
	}
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, item := range oftypeFHIRItems {
				if got := evalOrFatal(t, mode.model, item.resource, "("+item.expr+").count()"); got != "[1]" {
					t.Fatalf("%s: the control has count %s, want [1]", item.name, got)
				}
				for _, n := range names {
					expr := fmt.Sprintf("(%s).ofType(%s).count()", item.expr, n.typeName)
					want := "[0]"
					if n.kept {
						want = "[1]"
					}
					if got := evalOrFatal(t, mode.model, item.resource, expr); got != want {
						t.Errorf("%s: %s = %s, want %s (%s)", item.name, expr, got, want, n.label)
					}
				}
			}

			// los Quantity del sistema, cada uno primero un solo System.Quantity
			for _, c := range append(systemQuantityControls[:len(systemQuantityControls):len(systemQuantityControls)],
				struct{ name, expr string }{"toQuantity of a FHIR Quantity", "Observation.value.toQuantity()"}) {
				for expr, want := range map[string]string{
					"(" + c.expr + ").count()":          "[1]",
					"(" + c.expr + ").type().namespace": "[System]",
				} {
					if got := evalOrFatal(t, mode.model, oftypeFixtureObs, expr); got != want {
						t.Fatalf("%s: control %s = %s, want %s", c.name, expr, got, want)
					}
				}
				for _, n := range []struct {
					typeName string
					want     string
				}{{"System.Quantity", "[1]"}, {"Quantity", "[1]"}, {"System.Any", "[1]"}, {"FHIR.Quantity", "[0]"}} {
					expr := fmt.Sprintf("(%s).ofType(%s).count()", c.expr, n.typeName)
					if got := evalOrFatal(t, mode.model, oftypeFixtureObs, expr); got != n.want {
						t.Errorf("%s: %s = %s, want %s", c.name, expr, got, n.want)
					}
				}
			}

			// mezcla en un orden que select() fija (el de las partes) y no es
			// capicúa: un Quantity FHIR, un Age, y los literales 5, 5, 7
			const mixed = `Observation.component.select(iif(id = 'ucum' or id = 'local', 5 'mg', iif(id = 'other', 7 'mg', iif(id = 'nocode', value, %resource.extension[0].value))))`
			if got := evalOrFatal(t, mode.model, oftypeFixtureObs, "("+mixed+").count()"); got != "[5]" {
				t.Fatalf("the mixed collection has count %s, want [5]", got)
			}
			if got := evalOrFatal(t, mode.model, oftypeFixtureObs, "("+mixed+").ofType(System.Quantity).select($this.toString())"); got != "[5 'mg', 5 'mg', 7 'mg']" {
				t.Errorf("mixed.ofType(System.Quantity) = %s, want the literals in order [5 'mg', 5 'mg', 7 'mg']", got)
			}
			if got := evalOrFatal(t, mode.model, oftypeFixtureObs, "("+mixed+").ofType(FHIR.Quantity).count()"); got != "[2]" {
				t.Errorf("mixed.ofType(FHIR.Quantity).count() = %s, want [2] (the FHIR Quantity and the Age)", got)
			}
		})
	}
}

// TestRegistryOfTypeKeepsNoFHIRQuantity es el T1c: la función del registro, con
// sus propias salidas esperadas, y las cadenas con where()/select() cuyos
// sobrevivientes se distinguen por id; se analizan con modelo y luego se evalúan.
func TestRegistryOfTypeKeepsNoFHIRQuantity(t *testing.T) {
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			ctx := registryContext(oftypeFixtureObs, mode.model)
			one := func(expr string) types.Collection {
				t.Helper()
				res := collectItems(t, mode.model, oftypeFixtureObs, expr)
				if len(res) != 1 {
					t.Fatalf("%s: %d items, want 1", expr, len(res))
				}
				return res
			}
			fhirQ, age, sysQ := one("Observation.value"), one("Observation.extension[0].value"), one("5 'mg'")
			for _, tt := range []struct {
				label    string
				in       types.Collection
				typeName string
				kept     bool
			}{
				{"FHIR Quantity, System.Quantity", fhirQ, "System.Quantity", false},
				{"FHIR Quantity, System.quantity", fhirQ, "System.quantity", false},
				{"Age, System.Quantity", age, "System.Quantity", false},
				{"FHIR Quantity, FHIR.Quantity", fhirQ, "FHIR.Quantity", true},
				{"FHIR Quantity, Quantity", fhirQ, "Quantity", true},
				{"Age, Quantity", age, "Quantity", true},
				{"FHIR Quantity, System.Any", fhirQ, "System.Any", true},
				{"System quantity, System.Quantity", sysQ, "System.Quantity", true},
				{"System quantity, FHIR.Quantity", sysQ, "FHIR.Quantity", false},
			} {
				out, err := callRegistry(t, ctx, "ofType", tt.in, tt.typeName)
				if err != nil {
					t.Errorf("registry ofType: %s: unexpected error %v", tt.label, err)
					continue
				}
				want := 0
				if tt.kept {
					want = 1
				}
				if len(out) != want {
					t.Errorf("registry ofType: %s: %d items, want %d", tt.label, len(out), want)
				}
			}

			// el registro con varios ítems conserva el orden de la entrada: los ítems
			// FHIR van intercalados con los literales y la secuencia esperada no es un
			// palíndromo, así que ni invertir el resultado ni cortar el prefijo de la
			// entrada pasan (code review 037, ronda 2)
			mixedIn := collectItems(t, mode.model, oftypeFixtureObs, `Observation.component.select(iif(id = 'ucum' or id = 'other', 5 'mg', iif(id = 'money', 7 'mg', value)))`)
			if len(mixedIn) != 5 {
				t.Fatalf("the mixed input has %d items, want 5", len(mixedIn))
			}
			out, err := callRegistry(t, ctx, "ofType", mixedIn, "System.Quantity")
			if err != nil {
				t.Fatalf("registry ofType of the mixed input: %v", err)
			}
			if got := out.String(); got != "[5 'mg', 5 'mg', 7 'mg']" {
				t.Errorf("registry ofType(System.Quantity) of the mixed input kept %s, want [5 'mg', 5 'mg', 7 'mg']", got)
			} else if out[0] != mixedIn[0] || out[1] != mixedIn[2] || out[2] != mixedIn[4] {
				t.Errorf("registry ofType(System.Quantity) of the mixed input kept items 0, 2 and 4 of the input out of place: %v", out)
			}

			for _, tt := range []struct{ expr, want string }{
				{"Observation.component.where(value.ofType(System.Quantity).exists()).id", "[]"},
				{"Observation.component.where(value.ofType(Quantity).exists()).id", "[ucum, local, other, nocode, money]"},
				{"Observation.component.where(value.ofType(FHIR.Quantity).exists()).id", "[ucum, local, other, nocode, money]"},
				{"Observation.component.select(value.ofType(System.Quantity)).count()", "[0]"},
				{"Observation.component.select(value.ofType(Quantity)).count()", "[5]"},
				// solo algunas partes aportan un Quantity del sistema: cada
				// predicado y cada proyección se evalúa contra su propia parte
				{"Observation.component.where(iif(id = 'ucum' or id = 'other', 5 'mg', value).ofType(System.Quantity).exists()).id", "[ucum, other]"},
				{"Observation.component.where(iif(id = 'ucum' or id = 'other', 5 'mg', value).ofType(FHIR.Quantity).exists()).id", "[local, nocode, money]"},
				{"Observation.component.select(iif(id = 'local' or id = 'money', 7 'mg', value).ofType(System.Quantity)).select($this.toString())", "[7 'mg', 7 'mg']"},
				{"Observation.component.select(iif(id = 'local' or id = 'money', 7 'mg', value).ofType(FHIR.Quantity)).select(value)", "[1, 3, 4]"},
			} {
				if mode.model != nil {
					if err := fhirpath.MustCompile(tt.expr).Analyze(mode.model, "Observation"); err != nil {
						t.Errorf("%s: Analyze: %v", tt.expr, err)
					}
				}
				if got := evalOrFatal(t, mode.model, oftypeFixtureObs, tt.expr); got != tt.want {
					t.Errorf("%s = %s, want %s", tt.expr, got, tt.want)
				}
			}
		})
	}
}

// TestOfTypeSystemQuantityLeaves017Alone es el T1d (E7): hasta que se revise el
// plan 017, ofType(System.String) conserva los primitivos FHIR (017 D1/D5) y
// ofType(System.Quantity) no conserva ningún Quantity FHIR: la inconsistencia es
// deliberada, en todos los modos.
func TestOfTypeSystemQuantityLeaves017Alone(t *testing.T) {
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, tt := range []struct{ resource, expr, want string }{
				{oftypeFixturePatient, "Patient.name.given.ofType(System.String).count()", "[3]"},
				{oftypeFixturePatient, "Patient.name.given.ofType(System.string).count()", "[3]"},
				{oftypeFixturePatient, "Patient.name.given.ofType(FHIR.string).count()", "[3]"},
				{oftypeFixturePatient, "Patient.name.given.ofType(System.Integer).count()", "[0]"},
				{oftypeFixturePatient, "Patient.name.given.ofType(System.Any).count()", "[3]"},
				{oftypeFixtureObs, "Observation.value.ofType(System.Quantity).count()", "[0]"},
				{oftypeFixtureObs, "Observation.value.ofType(Quantity).count()", "[1]"},
				// sin modelo, las pruebas por ruta: la clave de la elección y la
				// forma del JSON
				{sysFixtureCondition, "Condition.onset.ofType(System.Quantity).count()", "[0]"},
				{sysFixtureCondition, "Condition.onset.ofType(Quantity).count()", "[1]"},
				{sysFixtureMedReq, "MedicationRequest.dispenseRequest.expectedSupplyDuration.ofType(System.Quantity).count()", "[0]"},
				{sysFixtureMedReq, "MedicationRequest.dispenseRequest.expectedSupplyDuration.ofType(Quantity).count()", "[1]"},
			} {
				if got := evalOrFatal(t, mode.model, tt.resource, tt.expr); got != tt.want {
					t.Errorf("%s = %s, want %s", tt.expr, got, tt.want)
				}
			}
		})
	}
}

// TestOfTypeSystemQuantityIsMetamorphic es el T3: sobre los ítems FHIR,
// x.ofType(System.Quantity) = x.where($this.is(System.Quantity)) =
// x.as(System.Quantity); sobre los Quantity del sistema, ofType los conserva.
func TestOfTypeSystemQuantityIsMetamorphic(t *testing.T) {
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			check := func(resource, expr, name, want string) {
				t.Helper()
				ev := func(e string) string { return evalOrFatal(t, mode.model, resource, e) }
				ofType := ev(fmt.Sprintf("(%s).ofType(%s).count()", expr, name))
				where := ev(fmt.Sprintf("(%s).where($this.is(%s)).count()", expr, name))
				as := ev(fmt.Sprintf("(%s).as(%s).count()", expr, name))
				if ofType != where || ofType != as || ofType != want {
					t.Errorf("%s, %s: ofType %s, where(is) %s, as %s, want all %s", expr, name, ofType, where, as, want)
				}
			}
			for _, item := range oftypeFHIRItems {
				check(item.resource, item.expr, "System.Quantity", "[0]")
			}
			for _, c := range systemQuantityControls {
				check(oftypeFixtureObs, c.expr, "System.Quantity", "[1]")
			}
		})
	}
}

// TestOfTypeSystemQuantityBuildExcerpts: cada frase del build R6 en que se apoya
// el plan 037 está en el texto fijado (SPEC_SOURCES, fhir-r6-build), copiada del
// texto renderizado y comparada normalizada. Con SPEC_SOURCES_REQUIRED un texto
// ausente o una frase que falta falla; sin él, el texto no descargado se registra.
func TestOfTypeSystemQuantityBuildExcerpts(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "spec-cases", ".spec", "fhir-r6-build.txt"))
	if err != nil {
		if os.Getenv("SPEC_SOURCES_REQUIRED") != "" {
			t.Fatalf("SPEC_SOURCES_REQUIRED is set and %v (run scripts/spec-sources.py)", err)
		}
		t.Logf("excerpts not checked: fhir-r6-build.txt has not been downloaded (make spec-sources)")
		return
	}
	text := normalizeQuote(string(data))
	for _, excerpt := range []string{
		"FHIR-53948 : Clarification in Using FHIR Types in Expressions",
		"FHIR-53950 : Use of FHIR Quantity - clarification on units systems and internal representation",
		"Note to Balloters: Key changes made since FHIR 6.0.0-ballot5:",
		"The evaluation engine will automatically convert the value of FHIR types representing primitives to FHIRPath types when the function or operator requires a system primitive type.",
		"This implicit conversion will use the following mapping:",
		"FHIR.Quantity System.Quantity (see below)",
		"if a function or operator is defined as requiring a specific FHIRPath primitive type.",
		"ofType() does not have such restrictions - both of the following are valid:",
		"Patient.name.given.ofType(FHIR.string) // returns all the given names (as they are fhir strings)",
		"Patient.name.given.ofType(System.String) // {} ; returns the empty set, as these are not System.String values",
		"only concrete core types are allowed as an argument.",
		"The Mapping from FHIR.Quantity to FHIRPath System.Quantity can only be applied if the FHIR Quantity has a valid code present and also has either the UCUM system ( http://unitsofmeasure.org ), or the FHIRPath calendar system ( http://hl7.org/fhirpath/CodeSystem/calendar-units ).",
		"Patient.id is System.String",
	} {
		if !strings.Contains(text, normalizeQuote(excerpt)) {
			t.Errorf("fhir-r6-build does not contain %q", excerpt)
		}
	}
}

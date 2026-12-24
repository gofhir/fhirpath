package conformance

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/funcs"
	"github.com/gofhir/fhirpath/types"
)

// Plan 036 (FP-16): un Quantity de FHIR no es System.Quantity para is() y as(),
// ni un Quantity del sistema es FHIR.Quantity. Cada fila se rotula por el origen
// de su valor esperado, y ninguno sale de correr este motor:
//
//	ref    ambas referencias coinciden (batería difftest/batteries/quantity-type-operators),
//	       o fhirpath.js donde Java discrepa de su propio operador
//	text   lo decide la cita
//	policy un estado conocido que se fija a propósito (D3, D4)

const (
	citeConversion = `FHIR FHIRPath page, conversion table: "FHIR.Quantity" maps to "System.Quantity (see below)", and the conversion is explicit for is()`
	citeNamespace  = `FHIRPath 3.0.0, Models: "The system types defined within FHIRPath directly are prefixed with the namespace System"`
)

const (
	sysFixtureObs = `{"resourceType":"Observation","id":"o1","status":"final","code":{"text":"x"},
"valueQuantity":{"value":5.4,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"},
"extension":[{"url":"http://x/e","valueQuantity":{"value":3,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}}],
"contained":[{"resourceType":"Observation","id":"c1","status":"final","code":{"text":"y"},
"valueQuantity":{"id":"q1","extension":[{"url":"http://x/q","valueString":"s"}],"value":7,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}}],
"referenceRange":[{"low":{"value":1,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}}],
"component":[{"code":{"text":"a"},"valueQuantity":{"value":1,"unit":"tablet"}},
{"code":{"text":"b"},"valueQuantity":{"value":2,"system":"http://unitsofmeasure.org","code":"a"}},
{"code":{"text":"c"},"valueString":"s"}]}`
	sysFixtureRange = `{"resourceType":"Observation","id":"o2","status":"final","code":{"text":"x"},"valueRange":{"low":{"value":1},"high":{"value":2}}}`
	sysFixtureRatio = `{"resourceType":"Observation","id":"o3","status":"final","code":{"text":"x"},"valueRatio":{"numerator":{"value":1},"denominator":{"value":2}}}`
	// Distance y Count, que ningún otro recurso de los fixtures declara; el tipo
	// sin modelo sale del sufijo de la clave de la elección
	sysFixtureParameters = `{"resourceType":"Parameters","id":"p1","parameter":[{"name":"d","valueDistance":{"value":5,"unit":"km","system":"http://unitsofmeasure.org","code":"km"}},{"name":"c","valueCount":{"value":3,"system":"http://unitsofmeasure.org","code":"1"}}]}`
	// onsetAge y expectedSupplyDuration llevan el mismo JSON (A3, B1, C1)
	sysFixtureCondition = `{"resourceType":"Condition","id":"c1","subject":{"reference":"Patient/p1"},"onsetAge":{"value":40,"unit":"years","system":"http://unitsofmeasure.org","code":"a"}}`
	sysFixtureMedReq    = `{"resourceType":"MedicationRequest","id":"m1","status":"active","intent":"order","subject":{"reference":"Patient/p1"},"dispenseRequest":{"expectedSupplyDuration":{"value":40,"unit":"years","system":"http://unitsofmeasure.org","code":"a"},"quantity":{"value":2,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}}}`
)

// fhirQuantityItem es un item leído del recurso como Quantity de FHIR (o una de
// sus especializaciones). inModel dice si el tipo se infiere sin modelo: solo
// entonces se afirma is(Quantity) sin modelo.
type fhirQuantityItem struct {
	name, resource, expr string
	positivesNoModel     bool
}

func fhirQuantityItems() []fhirQuantityItem {
	return []fhirQuantityItem{
		{"Observation.value", sysFixtureObs, "Observation.value", true},
		{"referenceRange.low", sysFixtureObs, "Observation.referenceRange.low", true},
		{"component with a UCUM code", sysFixtureObs, "Observation.component[1].value", true},
		{"component in a local unit", sysFixtureObs, "Observation.component[0].value", true},
		{"Extension.valueQuantity", sysFixtureObs, "Observation.extension[0].value", true},
		{"contained value by children()", sysFixtureObs, "Observation.contained[0].children().where($this.is(Quantity))", true},
		{"contained value by descendants()", sysFixtureObs, "Observation.contained[0].descendants().where($this.is(Quantity))", true},
		{"Range bound with a value only", sysFixtureRange, "Observation.valueRange.low", false},
		{"Ratio part with a value only", sysFixtureRatio, "Observation.valueRatio.numerator", false},
		{"Age by the choice key", sysFixtureCondition, "Condition.onset", true},
		{"Duration", sysFixtureMedReq, "MedicationRequest.dispenseRequest.expectedSupplyDuration", true},
		{"Distance by the choice key", sysFixtureParameters, "Parameters.parameter[0].value", true},
		{"Count by the choice key", sysFixtureParameters, "Parameters.parameter[1].value", true},
		{"SimpleQuantity", sysFixtureMedReq, "MedicationRequest.dispenseRequest.quantity", true},
	}
}

// systemQuantityControls son los valores System; cada uno se afirma primero
// como un solo Quantity del sistema (A5).
var systemQuantityControls = []struct{ name, expr string }{
	{"literal", `5 'mg'`},
	{"calendar duration", `1 year`},
	{"computed", `(2 'mg' * 3)`},
	{"toQuantity of a string", `'5 \'mg\''.toQuantity()`},
	{"toQuantity of an integer", `42.toQuantity()`},
	{"toQuantity of the item", `Observation.value.toQuantity()`},
}

type typeForm struct {
	name   string
	build  func(x, t string) string
	isBool bool
}

// typeForms son las cinco formas; las que filtran terminan en count().
var typeForms = []typeForm{
	{"is()", func(x, t string) string { return fmt.Sprintf("(%s).is(%s)", x, t) }, true},
	{"is", func(x, t string) string { return fmt.Sprintf("(%s) is %s", x, t) }, true},
	{"as()", func(x, t string) string { return fmt.Sprintf("(%s).as(%s).count()", x, t) }, false},
	{"as", func(x, t string) string { return fmt.Sprintf("((%s) as %s).count()", x, t) }, false},
	{"ofType()", func(x, t string) string { return fmt.Sprintf("(%s).ofType(%s).count()", x, t) }, false},
}

// want es lo que se espera de un nombre de tipo: kept dice si el item queda.
func (f typeForm) want(kept bool) string {
	if f.isBool {
		return boolWant(kept)
	}
	if kept {
		return "[1]"
	}
	return "[0]"
}

// typeExpectation es qué nombres de tipo conservan el item y con qué rótulo.
type typeExpectation struct {
	typeName string
	kept     bool
	ofType   bool // si ofType() se afirma para este nombre
	label    string
}

// fhirItemExpectations: el item es un Quantity leído del recurso.
func fhirItemExpectations(positives bool) []typeExpectation {
	return []typeExpectation{
		{"System.Quantity", false, false, "ref: both references, R4 and R5, answer false / empty; " + citeConversion},
		{"SYSTEM.Quantity", false, true, "text: the namespace is spelled System; " + citeNamespace},
		{"System.quantity", false, true, "policy (D4, 017 D4d): the references raise an error, this engine answers false / empty"},
		{"FHIR.Quantity", positives, positives, "text: the item is a FHIR.Quantity or a specialization of it"},
		{"Quantity", positives, positives, "ref: all three answer true / keep for the unqualified name"},
		{"Any", true, true, "policy (D4): every item"},
		{"System.Any", true, true, "policy (D4): every item"},
	}
}

// systemItemExpectations: el item es un Quantity del sistema.
func systemItemExpectations() []typeExpectation {
	return []typeExpectation{
		{"System.Quantity", true, true, "text: a quantity literal is a System.Quantity"},
		{"FHIR.Quantity", false, true, "ref: both references, the operator false; fhirpath.js false / empty in every form (D2)"},
		{"Quantity", true, true, "ref: all three answer true / keep for the unqualified name"},
		{"System.quantity", false, true, "policy (D4, 017 D4d): the references raise an error, this engine answers false / empty"},
		{"SYSTEM.Quantity", false, true, "text: the namespace is spelled System; " + citeNamespace},
		{"Any", true, true, "policy (D4): every item"},
		{"System.Any", true, true, "policy (D4): every item"},
	}
}

func evalOrFatal(t *testing.T, model fhirpath.Model, resource, expr string) string {
	t.Helper()
	got, err := evaluateMembership(model, resource, expr)
	if err != nil {
		t.Fatalf("%s: unexpected error %v", expr, err)
	}
	return got
}

// TestFHIRQuantityIsNoSystemQuantity es el T1 del plan 036 para los items
// leídos del recurso.
func TestFHIRQuantityIsNoSystemQuantity(t *testing.T) {
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, item := range fhirQuantityItems() {
				positives := mode.model != nil || item.positivesNoModel
				// el item es un solo elemento
				if got := evalOrFatal(t, mode.model, item.resource, "("+item.expr+").count()"); got != "[1]" {
					t.Fatalf("%s: the control has count %s, want [1]", item.name, got)
				}
				for _, exp := range fhirItemExpectations(positives) {
					for _, form := range typeForms {
						if form.name == "ofType()" && !exp.ofType {
							continue
						}
						expr := form.build(item.expr, exp.typeName)
						if got, want := evalOrFatal(t, mode.model, item.resource, expr), form.want(exp.kept); got != want {
							t.Errorf("%s: %s = %s, want %s (%s)", item.name, expr, got, want, exp.label)
						}
					}
				}
			}
		})
	}
}

// TestSystemQuantityIsNoFHIRQuantity: los valores del sistema, D2.
func TestSystemQuantityIsNoFHIRQuantity(t *testing.T) {
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, c := range systemQuantityControls {
				// cada control es un Quantity del sistema (A5)
				for expr, want := range map[string]string{
					"(" + c.expr + ").count()":          "[1]",
					"(" + c.expr + ").type().namespace": "[System]",
					"(" + c.expr + ").type().name":      "[Quantity]",
				} {
					if got := evalOrFatal(t, mode.model, sysFixtureObs, expr); got != want {
						t.Fatalf("%s: control %s = %s, want %s", c.name, expr, got, want)
					}
				}
				for _, exp := range systemItemExpectations() {
					for _, form := range typeForms {
						expr := form.build(c.expr, exp.typeName)
						if got, want := evalOrFatal(t, mode.model, sysFixtureObs, expr), form.want(exp.kept); got != want {
							t.Errorf("%s: %s = %s, want %s (%s)", c.name, expr, got, want, exp.label)
						}
					}
				}
			}
		})
	}
}

// TestOfTypeSystemQuantityIsKnownState fija, como estado conocido (D3, FP-35),
// lo que ofType(System.Quantity) responde hoy: policy, no spec. Conserva un
// Quantity (UCUM o en unidad local) y suelta un Age y un Duration con modelo; sin
// modelo depende de la ruta, no del JSON (B1, C1).
func TestOfTypeSystemQuantityIsKnownState(t *testing.T) {
	tests := []struct {
		name, resource, expr string
		model, noModel       string
	}{
		{"Quantity with a UCUM code", sysFixtureObs, "Observation.value", "[1]", "[1]"},
		{"Quantity in a local unit", sysFixtureObs, "Observation.component[0].value", "[1]", "[1]"},
		{"Age from the choice key", sysFixtureCondition, "Condition.onset", "[0]", "[0]"},
		{"Duration, identical JSON", sysFixtureMedReq, "MedicationRequest.dispenseRequest.expectedSupplyDuration", "[0]", "[1]"},
	}
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, tt := range tests {
				want := tt.model
				if mode.model == nil {
					want = tt.noModel
				}
				expr := "(" + tt.expr + ").ofType(System.Quantity).count()"
				if got := evalOrFatal(t, mode.model, tt.resource, expr); got != want {
					t.Errorf("%s: %s = %s, want %s (policy, D3: today's answer, FP-35)", tt.name, expr, got, want)
				}
			}
		})
	}
}

// TestKeptQuantityKeepsItsProvenance (A7): lo que sobrevive a as() y ofType()
// es el mismo item, con su espacio de nombres, su id y su extension.
func TestKeptQuantityKeepsItsProvenance(t *testing.T) {
	const item = "Observation.contained[0].children().where($this.is(Quantity))"
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, kept := range []string{
				"(" + item + ").as(FHIR.Quantity)",
				"(" + item + ").as(Quantity)",
				"((" + item + ") as FHIR.Quantity)",
				"(" + item + ").ofType(FHIR.Quantity)",
				"(" + item + ").ofType(Quantity)",
			} {
				for suffix, want := range map[string]string{
					".id":               "[q1]",
					".extension.url":    "[http://x/q]",
					".type().namespace": "[FHIR]",
				} {
					if got := evalOrFatal(t, mode.model, sysFixtureObs, kept+suffix); got != want {
						t.Errorf("%s%s = %s, want %s (the kept item is the input item)", kept, suffix, got, want)
					}
				}
			}
			for _, kept := range []string{
				"(5 'mg').as(System.Quantity)",
				"((5 'mg') as System.Quantity)",
				"(5 'mg').ofType(System.Quantity)",
				"(5 'mg').ofType(Quantity)",
			} {
				if got := evalOrFatal(t, mode.model, sysFixtureObs, kept+".type().namespace"); got != "[System]" {
					t.Errorf("%s.type().namespace = %s, want [System]", kept, got)
				}
			}
		})
	}
}

// registryContext es el contexto con que se llama al registro directamente.
func registryContext(resource string, model fhirpath.Model) *eval.Context {
	ctx := eval.NewContext([]byte(resource))
	if model != nil {
		ctx.SetModel(model)
	}
	return ctx
}

// collectItems evalúa expr por la API pública y devuelve sus items.
func collectItems(t *testing.T, model fhirpath.Model, resource, expr string) types.Collection {
	t.Helper()
	c := fhirpath.MustCompile(expr)
	var (
		res types.Collection
		err error
	)
	if model == nil {
		res, err = c.Evaluate([]byte(resource))
	} else {
		res, err = c.EvaluateWithOptions([]byte(resource), fhirpath.WithModel(model))
	}
	if err != nil {
		t.Fatalf("%s: %v", expr, err)
	}
	return res
}

// callRegistry llama a la función del registro con un nombre de tipo.
func callRegistry(t *testing.T, ctx *eval.Context, name string, in types.Collection, typeName string) (types.Collection, error) {
	t.Helper()
	def, ok := funcs.Get(name)
	if !ok {
		t.Fatalf("no function %s", name)
	}
	return def.Fn(ctx, in, []interface{}{typeName})
}

// TestQuantityTypeCardinality es el T1b: la entrada vacía y la mezcla de
// espacios de nombres bajo as(), que desde R5 exige un solo item.
func TestQuantityTypeCardinality(t *testing.T) {
	const mixed = "Observation.value.combine(5 'mg')"
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			for _, expr := range []string{
				"{}.is(System.Quantity)", "{}.as(System.Quantity)", "{}.as(FHIR.Quantity)",
				"{}.ofType(FHIR.Quantity)", "({}) as System.Quantity", "({}) is FHIR.Quantity",
			} {
				if got := evalOrFatal(t, mode.model, sysFixtureObs, expr); got != "[]" {
					t.Errorf("%s = %s, want [] (an empty input answers empty)", expr, got)
				}
			}
			if got := evalOrFatal(t, mode.model, sysFixtureObs, "("+mixed+").count()"); got != "[2]" {
				t.Fatalf("the mixed collection has count %s, want [2]", got)
			}
			r5 := mode.name == "r5"
			for _, tt := range []struct{ expr, namespace string }{
				{"(" + mixed + ").as(System.Quantity)", "System"},
				{"(" + mixed + ").as(FHIR.Quantity)", "FHIR"},
				{"((" + mixed + ") as System.Quantity)", "System"},
				{"((" + mixed + ") as FHIR.Quantity)", "FHIR"},
			} {
				// text: desde R5 as() exige un singleton, y antes filtra
				_, err := evaluateMembership(mode.model, sysFixtureObs, tt.expr+".count()")
				if r5 {
					if err == nil {
						t.Errorf("%s: no error, want one from R5 on (as() of two items)", tt.expr)
					}
					continue
				}
				if err != nil {
					t.Errorf("%s: unexpected error %v", tt.expr, err)
					continue
				}
				if got := evalOrFatal(t, mode.model, sysFixtureObs, tt.expr+".count()"); got != "[1]" {
					t.Errorf("%s.count() = %s, want [1] (the item of the requested namespace)", tt.expr, got)
				}
				if got := evalOrFatal(t, mode.model, sysFixtureObs, tt.expr+".type().namespace"); got != "["+tt.namespace+"]" {
					t.Errorf("%s.type().namespace = %s, want [%s]", tt.expr, got, tt.namespace)
				}
			}

			// el registro, con la misma entrada mezclada: el error de R5 es el
			// mismo, y antes de filtrar
			ctx := registryContext(sysFixtureObs, mode.model)
			in := collectItems(t, mode.model, sysFixtureObs, mixed)
			if len(in) != 2 {
				t.Fatalf("the mixed input holds %d items, want 2", len(in))
			}
			for _, tt := range []struct {
				typeName string
				fhir     bool
			}{{"System.Quantity", false}, {"FHIR.Quantity", true}} {
				out, err := callRegistry(t, ctx, "as", in, tt.typeName)
				if r5 {
					var evalErr *eval.EvalError
					if !errors.As(err, &evalErr) || evalErr.Type != eval.ErrSingletonExpected {
						t.Errorf("registry as(%s) of two items: error %v, want the singleton error from R5 on", tt.typeName, err)
					}
					continue
				}
				if err != nil || len(out) != 1 {
					t.Errorf("registry as(%s) of two items: %d items, error %v, want one item", tt.typeName, len(out), err)
					continue
				}
				_, isObject := out[0].(*types.ObjectValue)
				if isObject != tt.fhir {
					t.Errorf("registry as(%s) kept an item of the wrong namespace: %T", tt.typeName, out[0])
				}
			}
		})
	}
}

// TestRegistryAnswersAsTheEvaluator es el T1c: quienes llaman a las funciones
// del registro directamente responden como el evaluador, con pruebas de control
// positivos en ambos espacios de nombres.
func TestRegistryAnswersAsTheEvaluator(t *testing.T) {
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			ctx := registryContext(sysFixtureObs, mode.model)
			one := func(expr string) types.Collection {
				t.Helper()
				res := collectItems(t, mode.model, sysFixtureObs, expr)
				if len(res) != 1 {
					t.Fatalf("%s: %d items, want 1", expr, len(res))
				}
				return res
			}
			fhirQ, sysQ := one("Observation.value"), one("5 'mg'")
			cases := []struct {
				fn, label string
				in        types.Collection
				typeName  string
				kept      bool
			}{
				{"as", "FHIR item, System.Quantity (ref)", fhirQ, "System.Quantity", false},
				{"as", "FHIR item, FHIR.Quantity (positive control)", fhirQ, "FHIR.Quantity", true},
				{"as", "System item, FHIR.Quantity (D2)", sysQ, "FHIR.Quantity", false},
				{"as", "System item, System.Quantity (positive control)", sysQ, "System.Quantity", true},
				{"is", "FHIR item, System.Quantity (ref)", fhirQ, "System.Quantity", false},
				{"is", "FHIR item, FHIR.Quantity (positive control)", fhirQ, "FHIR.Quantity", true},
				{"is", "System item, FHIR.Quantity (D2)", sysQ, "FHIR.Quantity", false},
				{"is", "System item, System.Quantity (positive control)", sysQ, "System.Quantity", true},
				{"ofType", "System item, FHIR.Quantity (D2)", sysQ, "FHIR.Quantity", false},
				{"ofType", "System item, System.Quantity (positive control)", sysQ, "System.Quantity", true},
				{"ofType", "FHIR item, FHIR.Quantity (positive control)", fhirQ, "FHIR.Quantity", true},
			}
			for _, tt := range cases {
				out, err := callRegistry(t, ctx, tt.fn, tt.in, tt.typeName)
				if err != nil {
					t.Errorf("registry %s: %s: unexpected error %v", tt.fn, tt.label, err)
					continue
				}
				if tt.fn == "is" {
					// is() responde siempre un solo Boolean
					if len(out) != 1 {
						t.Errorf("registry is: %s: %d items, want one Boolean", tt.label, len(out))
						continue
					}
					b, ok := out[0].(types.Boolean)
					if !ok || b.Bool() != tt.kept {
						t.Errorf("registry is: %s = %v, want Boolean %v", tt.label, out[0], tt.kept)
					}
					continue
				}
				want := 0
				if tt.kept {
					want = 1
				}
				if len(out) != want {
					t.Errorf("registry %s: %s: %d items, want %d", tt.fn, tt.label, len(out), want)
					continue
				}
				// lo que se conserva es el mismo item, en su espacio de nombres
				if want == 1 && (!reflect.DeepEqual(out[0], tt.in[0]) || reflect.TypeOf(out[0]) != reflect.TypeOf(tt.in[0]) || out[0].Type() != tt.in[0].Type()) {
					t.Errorf("registry %s: %s kept %v (%T), want the input item %v (%T)", tt.fn, tt.label, out[0], out[0], tt.in[0], tt.in[0])
				}
			}
			// la entrada vacía no falla
			for _, fn := range []string{"as", "is", "ofType"} {
				if out, err := callRegistry(t, ctx, fn, types.Collection{}, "System.Quantity"); err != nil || len(out) != 0 {
					t.Errorf("registry %s of nothing: %v, %v, want empty", fn, out, err)
				}
			}

			// las cadenas se analizan sin error y luego se evalúan
			for _, tt := range []struct{ expr, want string }{
				{"Observation.component.where(value is System.Quantity).count()", "[0]"},
				{"Observation.component.where(value is FHIR.Quantity).count()", "[2]"},
				{"Observation.component.select(value.as(FHIR.Quantity)).count()", "[2]"},
				{"Observation.component.select(value.as(System.Quantity)).count()", "[0]"},
				{"Observation.component.select((5 'mg').as(FHIR.Quantity)).count()", "[0]"},
				{"Observation.component.select((5 'mg').as(System.Quantity)).count()", "[3]"},
			} {
				if mode.model != nil {
					if err := fhirpath.MustCompile(tt.expr).Analyze(mode.model, "Observation"); err != nil {
						t.Errorf("%s: Analyze: %v", tt.expr, err)
					}
				}
				if got := evalOrFatal(t, mode.model, sysFixtureObs, tt.expr); got != tt.want {
					t.Errorf("%s = %s, want %s", tt.expr, got, tt.want)
				}
			}
		})
	}
}

// TestQuantityTypeOperatorsAreMetamorphic es el T3: sobre los singletons del
// T1, x is T = x.is(T), x as T = x.as(T), x.as(T).exists() = x.is(T) y lo que
// as() conserva lo conserva ofType().
func TestQuantityTypeOperatorsAreMetamorphic(t *testing.T) {
	names := []string{"System.Quantity", "FHIR.Quantity", "Quantity", "Any", "System.Any", "System.quantity", "SYSTEM.Quantity"}
	for _, mode := range membershipModes() {
		t.Run(mode.name, func(t *testing.T) {
			type singleton struct{ resource, expr string }
			xs := make([]singleton, 0, len(fhirQuantityItems())+len(systemQuantityControls))
			for _, it := range fhirQuantityItems() {
				xs = append(xs, singleton{it.resource, it.expr})
			}
			for _, c := range systemQuantityControls {
				xs = append(xs, singleton{sysFixtureObs, c.expr})
			}
			for _, x := range xs {
				for _, name := range names {
					ev := func(expr string) string { return evalOrFatal(t, mode.model, x.resource, expr) }
					isFn, isOp := ev(fmt.Sprintf("(%s).is(%s)", x.expr, name)), ev(fmt.Sprintf("(%s) is %s", x.expr, name))
					asFn, asOp := ev(fmt.Sprintf("(%s).as(%s).count()", x.expr, name)), ev(fmt.Sprintf("((%s) as %s).count()", x.expr, name))
					exists := ev(fmt.Sprintf("(%s).as(%s).exists()", x.expr, name))
					ofType := ev(fmt.Sprintf("(%s).ofType(%s).count()", x.expr, name))
					if isFn != isOp {
						t.Errorf("%s, %s: is() %s, is %s", x.expr, name, isFn, isOp)
					}
					if asFn != asOp {
						t.Errorf("%s, %s: as() %s, as %s", x.expr, name, asFn, asOp)
					}
					if exists != isFn {
						t.Errorf("%s, %s: as().exists() %s, is() %s", x.expr, name, exists, isFn)
					}
					// ofType admite lo que as() conserva (⊇); ofType(System.Quantity)
					// sobre un Quantity de FHIR es el estado D3
					if asFn == "[1]" && ofType != "[1]" {
						t.Errorf("%s, %s: as() keeps the item, ofType() answers %s", x.expr, name, ofType)
					}
				}
			}
		})
	}
	// la guarda: el conjunto no puede quedar vacío
	if !strings.Contains(fmt.Sprint(systemQuantityControls), "toQuantity") {
		t.Fatal("the controls lost the toQuantity rows")
	}
}

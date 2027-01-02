package conformance

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/types"
	"github.com/gofhir/models/r4/v2"
	"github.com/gofhir/models/r4b/v2"
	"github.com/gofhir/models/r5/v2"
)

const memberOfVS = "memberOf('http://example.org/ValueSet/v')"

// object es el mapa que recibe un TerminologyService o un Subsumer.
type object = map[string]interface{}

// recordingService guarda lo que se le pregunta: todo es miembro y nada subsume.
type recordingService struct {
	members  []interface{}
	urls     []string
	subsumed [][2]interface{}
}

func (r *recordingService) MemberOf(_ context.Context, code interface{}, url string) (bool, error) {
	r.members = append(r.members, code)
	r.urls = append(r.urls, url)
	return true, nil
}

func (r *recordingService) Subsumes(_ context.Context, source, given interface{}) (bool, error) {
	r.subsumed = append(r.subsumed, [2]interface{}{source, given})
	return false, nil
}

var inputModels = map[string]eval.Model{
	"r4": r4.FHIRPathModel(), "r4b": r4b.FHIRPathModel(), "r5": r5.FHIRPathModel(), "none": nil,
}

func evaluateWithService(doc, expr string, model eval.Model, service eval.TerminologyService,
	variables map[string]types.Collection,
) (string, error) {
	ctx := eval.NewContext([]byte(doc))
	if model != nil {
		ctx.SetModel(model)
	}
	if service != nil {
		ctx.SetTerminologyService(service)
	}
	for name, value := range variables {
		ctx.SetVariable(name, value)
	}
	result, err := fhirpath.MustCompile(expr).EvaluateWithContext(ctx)
	if err != nil {
		return "", err
	}
	return result.String(), nil
}

// askedAs comprueba la respuesta, el número de llamadas y el mapa exacto; want
// nil es que no se pregunta y la respuesta es vacía.
func askedAs(t *testing.T, config, doc, expr string, want object, variables map[string]types.Collection) {
	t.Helper()
	service := &recordingService{}
	got, err := evaluateWithService(doc, expr, inputModels[config], service, variables)
	if err != nil {
		t.Errorf("%s: %s: %v", config, expr, err)
		return
	}
	answer, calls := "[]", []interface{}(nil)
	if want != nil {
		answer, calls = "[true]", []interface{}{want}
	}
	if got != answer || !reflect.DeepEqual(service.members, calls) {
		t.Errorf("%s: %s = %s, asked %#v; want %s, asked %#v", config, expr, got, service.members, answer, calls)
	}
}

func obs(rest string) string { return `{"resourceType":"Observation",` + rest + `}` }

// La página FHIRPath de FHIR da a memberOf() una respuesta para un código, un
// concepto y una cadena; el tipo de la entrada, que dice el modelo, es lo que
// el servicio necesita para aplicar cada regla (#294).
func TestMemberOfTellsTheServiceWhatTheInputIs(t *testing.T) {
	all := []string{"r4", "r4b", "r5"}
	later := []string{"r4b", "r5"}
	ext := `{"extension":[{"url":"u","valueString":"x"}]}`
	codings := []map[string]interface{}{{"system": "s", "code": "2020"}, {"code": "T10"}}

	for _, tt := range []struct {
		name, doc, expr string
		versions        []string
		model, bare     object // nil: the service is not asked
	}{
		{"code", obs(`"status":"final"`), "Observation.status", all,
			object{"type": "code", "code": "final"}, object{"code": "final"}},
		{"uri", obs(`"implicitRules":"http://e/r"`), "Observation.implicitRules", all,
			object{"type": "uri", "code": "http://e/r"}, object{"code": "http://e/r"}},
		{"literal", obs(`"status":"final"`), "'abc'", all,
			object{"type": "String", "code": "abc"}, object{"code": "abc"}},
		{"string", obs(`"valueString":"abc"`), "Observation.value", all,
			object{"type": "string", "code": "abc"}, object{"code": "abc"}},
		{"markdown", obs(`"note":[{"text":"md"}]`), "Observation.note.text", all,
			object{"type": "markdown", "code": "md"}, object{"code": "md"}},
		{"canonical", obs(`"meta":{"profile":["http://e/p"]}`), "Observation.meta.profile", all,
			object{"type": "canonical", "code": "http://e/p"}, object{"code": "http://e/p"}},
		{"base64Binary", `{"resourceType":"Binary","data":"YWJj"}`, "Binary.data", all,
			object{"type": "base64Binary", "code": "YWJj"}, object{"code": "YWJj"}},
		{"Coding with a code alone", obs(`"meta":{"tag":[{"code":"x"}]}`), "Observation.meta.tag", all,
			object{"type": "Coding", "code": "x"}, object{"code": "x"}},
		{"Coding with a code like a date", obs(`"meta":{"tag":[{"system":"s","code":"2020"}]}`), "Observation.meta.tag", all,
			object{"type": "Coding", "system": "s", "code": "2020"}, object{"system": "s", "code": "2020"}},
		{"CodeableConcept", obs(`"code":{"coding":[{"system":"s","code":"2020"},{"code":"T10"}],"text":"2020"}`), "Observation.code", all,
			object{"type": "CodeableConcept", "coding": codings, "text": "2020"},
			object{"coding": codings, "text": "2020"}},
		{"CodeableConcept with text alone", obs(`"code":{"text":"t"}`), "Observation.code", all,
			object{"type": "CodeableConcept", "text": "t"}, object{"text": "t"}},
		{"Coding with only an extension", obs(`"meta":{"tag":[` + ext + `]}`), "Observation.meta.tag", all,
			object{"type": "Coding"}, nil},
		{"CodeableConcept with only an extension", obs(`"code":` + ext), "Observation.code", all,
			object{"type": "CodeableConcept"}, nil},
		{"Identifier", obs(`"identifier":[{"system":"s","value":"1"}]`), "Observation.identifier", all,
			nil, object{"system": "s"}},
		{"Quantity", obs(`"valueQuantity":{"value":1,"system":"s","code":"mg"}`), "Observation.value", all,
			nil, object{"system": "s", "code": "mg"}},
		{"Quantity with no value", obs(`"valueQuantity":{"system":"s","code":"mg"}`), "Observation.value", all,
			nil, object{"system": "s", "code": "mg"}},
		{"Reference with a display", obs(`"subject":{"display":"d"}`), "Observation.subject", all,
			nil, object{"display": "d"}},
		{"Reference", obs(`"subject":{"reference":"Patient/1"}`), "Observation.subject", all, nil, nil},
		{"component", obs(`"component":[{"code":{"text":"t"},"valueBoolean":true}]`), "Observation.component", all, nil, nil},
		{"boolean", obs(`"valueBoolean":true`), "Observation.value", all, nil, nil},
		{"resource", obs(`"code":{"text":"t"}`), "Observation", all, nil, nil},
		{"code with only an extension", obs(`"_status":` + ext), "Observation.status", all, nil, nil},
		{"CodeableReference",
			`{"resourceType":"Ingredient","substance":{"code":{"concept":{"text":"t"}}}}`,
			"Ingredient.substance.code", later, nil, nil},
		{"CodeableReference.concept",
			`{"resourceType":"Ingredient","substance":{"code":{"concept":{"text":"t"}}}}`,
			"Ingredient.substance.code.concept", later,
			object{"type": "CodeableConcept", "text": "t"}, object{"text": "t"}},
		{"exs-1",
			`{"resourceType":"ExampleScenario","instance":[{"structureType":{"system":"s","code":"c"}}]}`,
			"ExampleScenario.instance.structureType", []string{"r5"},
			object{"type": "Coding", "system": "s", "code": "c"}, object{"system": "s", "code": "c"}},
		{"opd-3", `{"resourceType":"OperationDefinition","parameter":[{"type":"Patient"}]}`,
			"OperationDefinition.parameter.type", all,
			object{"type": "code", "code": "Patient"}, object{"code": "Patient"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expr := tt.expr + "." + memberOfVS
			for _, version := range tt.versions {
				askedAs(t, version, tt.doc, expr, tt.model, nil)
			}
			askedAs(t, "none", tt.doc, expr, tt.bare, nil)
		})
	}
}

// El mismo JSON se pregunta según lo que el modelo declare; sin modelo, el
// tipo que ponga quien llama no decide ni viaja.
func TestMemberOfOfOneJSONByWhatDeclaresIt(t *testing.T) {
	const value = `{"system":"s","code":"c"}`
	coding := object{"type": "Coding", "system": "s", "code": "c"}
	plain := object{"system": "s", "code": "c"}
	for _, version := range []string{"r4", "r4b", "r5"} {
		askedAs(t, version, obs(`"meta":{"tag":[`+value+`]}`), "Observation.meta.tag."+memberOfVS, coding, nil)
		askedAs(t, version, obs(`"valueQuantity":`+value), "Observation.value."+memberOfVS, nil, nil)
		// una ruta que el modelo no conoce: el tipo se deduce de los campos
		askedAs(t, version, obs(`"unknown":`+value), "Observation.unknown."+memberOfVS, coding, nil)
	}
	for _, typeName := range []string{"Coding", "Quantity"} {
		variables := map[string]types.Collection{
			"v": {types.NewObjectValueWithType([]byte(value), typeName)},
		}
		askedAs(t, "none", obs(`"status":"final"`), "%v."+memberOfVS, plain, variables)
	}
}

// system, code, version y display de un Coding y el text de un concepto son
// cadenas de FHIR, parezcan lo que parezcan.
func TestMemberOfReadsTextThatLooksLikeADate(t *testing.T) {
	type fixture struct {
		doc, expr, typ string
		want           object
	}
	fixtures := make([]fixture, 0, 32)
	for _, date := range []string{"2020", "2020-01", "2020-01-31", "2020-01-31T10:00:00Z"} {
		for _, field := range []string{"system", "code", "version", "display"} {
			fixtures = append(fixtures, fixture{
				obs(fmt.Sprintf(`"meta":{"tag":[{%q:%q}]}`, field, date)), "Observation.meta.tag", "Coding",
				object{field: date},
			})
		}
		fixtures = append(fixtures, fixture{
			obs(fmt.Sprintf(`"code":{"text":%q}`, date)), "Observation.code", "CodeableConcept",
			object{"text": date},
		})
		for _, field := range []string{"system", "code", "version"} {
			fixtures = append(fixtures, fixture{
				obs(fmt.Sprintf(`"code":{"coding":[{"code":"a"},{%q:%q}]}`, field, date)),
				"Observation.code", "CodeableConcept",
				object{"coding": []map[string]interface{}{{"code": "a"}, {field: date}}},
			})
		}
	}
	for _, f := range fixtures {
		for config, model := range inputModels {
			want := object{}
			for k, v := range f.want {
				want[k] = v
			}
			if model != nil {
				want["type"] = f.typ
			}
			askedAs(t, config, f.doc, f.expr+"."+memberOfVS, want, nil)
		}
	}
}

// R4: "for Coding values, equivalence is defined based on the code and system
// elements only"; las dos son cadenas, parezcan lo que parezcan.
func TestSubsumptionReadsTextThatLooksLikeADate(t *testing.T) {
	coding := func(system, code string) object { return object{"system": system, "code": code} }
	for _, tt := range []struct {
		name         string
		left, right  object
		isEquivalent bool
	}{
		{"equal codes", coding("s", "2020"), coding("s", "2020"), true},
		{"equal systems", coding("2020", "a"), coding("2020", "a"), true},
		{"unequal codes", coding("s", "2020"), coding("s", "2021"), false},
		{"unequal systems", coding("2020", "a"), coding("2021", "a"), false},
	} {
		doc := obs(fmt.Sprintf(`"meta":{"tag":[{"system":%q,"code":%q},{"system":%q,"code":%q}]}`,
			tt.left["system"], tt.left["code"], tt.right["system"], tt.right["code"]))
		for config, model := range inputModels {
			left, right := coding(tt.left["system"].(string), tt.left["code"].(string)),
				coding(tt.right["system"].(string), tt.right["code"].(string))
			if model != nil {
				left["type"], right["type"] = "Coding", "Coding"
			}
			for _, call := range []struct {
				expr          string
				source, given object
			}{
				{"Observation.meta.tag[0].subsumes(Observation.meta.tag[1])", left, right},
				{"Observation.meta.tag[1].subsumes(Observation.meta.tag[0])", right, left},
				{"Observation.meta.tag[0].subsumedBy(Observation.meta.tag[1])", right, left},
				{"Observation.meta.tag[1].subsumedBy(Observation.meta.tag[0])", left, right},
			} {
				service := &recordingService{}
				got, err := evaluateWithService(doc, call.expr, model, service, nil)
				want, calls := "[true]", [][2]interface{}(nil)
				if !tt.isEquivalent {
					want, calls = "[false]", [][2]interface{}{{call.source, call.given}}
				}
				if err != nil || got != want || !reflect.DeepEqual(service.subsumed, calls) {
					t.Errorf("%s: %s: %s = %s, %v, asked %#v; want %s, asked %#v",
						tt.name, config, call.expr, got, err, service.subsumed, want, calls)
				}
			}
		}
	}
}

func TestCheckModifiersReadsAURLThatLooksLikeADate(t *testing.T) {
	doc := `{"resourceType":"Patient","modifierExtension":[{"url":"2020","valueBoolean":true}]}`
	for config, model := range inputModels {
		if _, err := evaluateWithService(doc, "Patient.checkModifiers('2020')", model, nil, nil); err != nil {
			t.Errorf("%s: checkModifiers('2020'): %v", config, err)
		}
		if _, err := evaluateWithService(doc, "Patient.checkModifiers('2021')", model, nil, nil); err == nil {
			t.Errorf("%s: checkModifiers('2021'): no error, want one", config)
		}
	}
}

// derivingModel declara Meta.tag y Observation.code de tipos propios, derivados
// de Coding y CodeableConcept.
type derivingModel struct{ eval.Model }

var derivedTypes = map[string]string{"LocalCoding": "Coding", "LocalConcept": "CodeableConcept"}

func (m derivingModel) TypeOf(path string) string {
	switch path {
	case "Meta.tag":
		return "LocalCoding"
	case "Observation.code":
		return "LocalConcept"
	}
	return m.Model.TypeOf(path)
}

func (m derivingModel) IsSubtype(child, parent string) bool {
	if base, ok := derivedTypes[child]; ok {
		return parent == child || m.Model.IsSubtype(base, parent)
	}
	return m.Model.IsSubtype(child, parent)
}

func (m derivingModel) ParentType(typeName string) string {
	if base, ok := derivedTypes[typeName]; ok {
		return base
	}
	return m.Model.ParentType(typeName)
}

func TestMemberOfAsksAboutATypeDerivedFromCodingOrCodeableConcept(t *testing.T) {
	model := derivingModel{r5.FHIRPathModel()}
	doc := obs(`"meta":{"tag":[{"code":"2020"}]},"code":{"text":"t"}`)
	for expr, want := range map[string]object{
		"Observation.meta.tag": {"type": "LocalCoding", "code": "2020"},
		"Observation.code":     {"type": "LocalConcept", "text": "t"},
	} {
		service := &recordingService{}
		got, err := evaluateWithService(doc, expr+"."+memberOfVS, model, service, nil)
		if err != nil || got != "[true]" || !reflect.DeepEqual(service.members, []interface{}{want}) {
			t.Errorf("%s = %s, %v, asked %#v; want [true], asked %#v", expr, got, err, service.members, want)
		}
	}
}

// Un tipo derivado de Coding o de CodeableConcept es un "Coding-valued element".
func TestSubsumptionTakesTypesDerivedFromCodingAndCodeableConcept(t *testing.T) {
	model := derivingModel{r5.FHIRPathModel()}
	doc := obs(`"meta":{"tag":[{"system":"s","code":"a"},{"system":"s","code":"b"}]},"code":{"coding":[{"system":"s","code":"a"}]}`)
	for expr, want := range map[string]string{
		"Observation.meta.tag[0].subsumes(Observation.meta.tag[0])":   "[true]",
		"Observation.meta.tag[0].subsumedBy(Observation.code)":        "[true]",
		"Observation.code.subsumes(Observation.meta.tag[0])":          "[true]",
		"Observation.meta.tag[0].subsumes(Observation.meta.tag[1])":   "[false]",
		"Observation.meta.tag[0].subsumedBy(Observation.meta.tag[1])": "[false]",
	} {
		service := &recordingService{}
		got, err := evaluateWithService(doc, expr, model, service, nil)
		var asked [][2]interface{}
		if want == "[false]" {
			a, b := object{"type": "LocalCoding", "system": "s", "code": "a"}, object{"type": "LocalCoding", "system": "s", "code": "b"}
			asked = [][2]interface{}{{a, b}}
			if strings.Contains(expr, "subsumedBy") {
				asked = [][2]interface{}{{b, a}}
			}
		}
		if err != nil || got != want || !reflect.DeepEqual(service.subsumed, asked) {
			t.Errorf("%s = %s, %v, asked %#v; want %s, asked %#v", expr, got, err, service.subsumed, want, asked)
		}
	}
}

// codingFirstModel deriva todo de Coding, también un CodeableConcept.
type codingFirstModel struct{ eval.Model }

func (m codingFirstModel) IsSubtype(child, parent string) bool {
	return parent == "Coding" || m.Model.IsSubtype(child, parent)
}

func TestSubsumptionReadsAConceptAsOneWhateverTheModelDerivesItFrom(t *testing.T) {
	doc := obs(`"code":{"coding":[{"system":"s","code":"a"}]},"method":{"coding":[{"system":"s","code":"a"}],"text":"t"}`)
	service := &recordingService{}
	got, err := evaluateWithService(doc, "Observation.code.subsumes(Observation.method)", codingFirstModel{r5.FHIRPathModel()}, service, nil)
	if err != nil || got != "[true]" || len(service.subsumed) != 0 {
		t.Errorf("got %s, %v, asked %#v; want [true] and no question", got, err, service.subsumed)
	}
}

// Un code que no es una cadena no da un código: el JSON dice otra cosa.
func TestMemberOfOfACodeThatIsANumber(t *testing.T) {
	doc := obs(`"meta":{"tag":[{"code":123}]}`)
	askedAs(t, "r5", doc, "Observation.meta.tag."+memberOfVS, object{"type": "Coding"}, nil)
	askedAs(t, "none", doc, "Observation.meta.tag."+memberOfVS, nil, nil)
}

// Sin modelo, el sufijo de value[x] dice que es un Coding, pero uno sin ningún
// dato no da nada que preguntar: ni se pregunta ni se responde.
func TestSubsumptionOfACodingWithNothingToAskAbout(t *testing.T) {
	doc := `{"resourceType":"Parameters","parameter":[{"name":"p","valueCoding":{"id":"x"}},` +
		`{"name":"q","valueCoding":{"code":"c"}}]}`
	for _, expr := range []string{
		"parameter[0].value.subsumes(parameter[0].value)", "parameter[0].value.subsumedBy(parameter[0].value)",
		"parameter[0].value.subsumes(parameter[1].value)", "parameter[1].value.subsumes(parameter[0].value)",
	} {
		service := &recordingService{}
		got, err := evaluateWithService(doc, expr, nil, service, nil)
		if err != nil || got != "[]" || len(service.subsumed) != 0 {
			t.Errorf("%s = %s, %v, asked %#v; want [] and no question", expr, got, err, service.subsumed)
		}
	}
}

// Un sustituto suelto se lee como lo lee encoding/json, U+FFFD, también en los
// campos que recibe el servicio.
func TestMemberOfKeepsACodeWithALoneSurrogate(t *testing.T) {
	askedAs(t, "r5", obs(`"meta":{"tag":[{"system":"s","code":"\uD800"}]}`), "Observation.meta.tag."+memberOfVS,
		object{"type": "Coding", "system": "s", "code": "\uFFFD"}, nil)
}

// erringService contesta con un error a todo.
type erringService struct{}

func (erringService) MemberOf(context.Context, interface{}, string) (bool, error) {
	return true, errors.New("cannot tell")
}

func TestMemberOfOfACodingStaysUnknownWhereItWas(t *testing.T) {
	doc := obs(`"meta":{"tag":[{"code":"a"},{"code":"b"}]}`)
	for config, model := range inputModels {
		for _, tt := range []struct {
			expr    string
			service eval.TerminologyService
		}{
			{"Observation.meta.tag[0]." + memberOfVS, erringService{}},
			{"Observation.meta.tag[0]." + memberOfVS, nil},
			{"Observation.meta.tag." + memberOfVS, &recordingService{}},
		} {
			got, err := evaluateWithService(doc, tt.expr, model, tt.service, nil)
			if err != nil || got != "[]" {
				t.Errorf("%s: %s with %T = %s, %v; want []", config, tt.expr, tt.service, got, err)
			}
		}
		for _, expr := range []string{"Observation.meta.tag.", "Observation.meta.tag[2]."} {
			service := &recordingService{}
			got, err := evaluateWithService(doc, expr+memberOfVS, model, service, nil)
			if err != nil || got != "[]" || len(service.members) != 0 {
				t.Errorf("%s: %s%s = %s, %v, asked %#v; want [] and no question", config, expr, memberOfVS, got, err, service.members)
			}
		}
		for _, url := range []string{"not a uri", "http://e/%zz", "http://e/v?x=%zz", "http://e/v#%zz", "urn:example:%zz", "http://e/%zz|1", "http://[::1/v|1"} {
			service := &recordingService{}
			got, err := evaluateWithService(doc, "Observation.meta.tag[0].memberOf('"+url+"')", model, service, nil)
			if len(service.members) != 0 {
				t.Errorf("%s: %q, which is no URI, was asked about: %#v", config, url, service.members)
			}
			// R5 lo hace vacío; antes, un error. Sin modelo rige R4
			if config == "r5" {
				if err != nil || got != "[]" {
					t.Errorf("%s: %q, which is no URI = %s, %v; want []", config, url, got, err)
				}
			} else if err == nil {
				t.Errorf("%s: %q, which is no URI = %s, want an error", config, url, got)
			}
		}
		// La versión que sigue a | no es de la URI, y el servicio la recibe
		for _, url := range []string{
			"http://e/v?x=%20y|1", "https://example.org:8443|1", "http://e/v?x=y|100%", "urn:example:%20a", "ValueSet/123",
		} {
			service := &recordingService{}
			got, err := evaluateWithService(doc, "Observation.meta.tag[0].memberOf('"+url+"')", model, service, nil)
			if err != nil || got != "[true]" || !reflect.DeepEqual(service.urls, []string{url}) {
				t.Errorf("%s: %q = %s, %v, asked about %q; want [true], and the same text", config, url, got, err, service.urls)
			}
		}
	}
}

// printingService lee cada clave del mapa, como lo haría un servicio real.
type printingService struct{}

func (printingService) MemberOf(_ context.Context, code interface{}, _ string) (bool, error) {
	input, ok := code.(map[string]interface{})
	if !ok {
		return false, errors.New("not a code")
	}
	// "type" falta cuando el contexto no tiene modelo
	if typeName, ok := input["type"].(string); ok {
		fmt.Println("type:", typeName)
	}
	for _, key := range []string{"system", "code", "version", "display", "text"} {
		if value, ok := input[key].(string); ok {
			fmt.Println(key+":", value)
		}
	}
	codings, _ := input["coding"].([]map[string]interface{})
	for _, coding := range codings {
		system, _ := coding["system"].(string)
		value, _ := coding["code"].(string)
		version, _ := coding["version"].(string)
		fmt.Printf("coding: system=%q code=%q version=%q\n", system, value, version)
	}
	return true, nil
}

func Example_memberOfInput() {
	observation := []byte(`{"resourceType":"Observation",` +
		`"code":{"coding":[{"system":"s","code":"2020"},{"code":"T10"}],"text":"2020"}}`)
	ctx := eval.NewContext(observation)
	ctx.SetModel(r5.FHIRPathModel())
	ctx.SetTerminologyService(printingService{})
	result, err := fhirpath.MustCompile("Observation.code.memberOf('http://example.org/ValueSet/v')").
		EvaluateWithContext(ctx)
	fmt.Println(result, err)
	// Output:
	// type: CodeableConcept
	// text: 2020
	// coding: system="s" code="2020" version=""
	// coding: system="" code="T10" version=""
	// [true] <nil>
}

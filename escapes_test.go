package fhirpath_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/funcs"
	"github.com/gofhir/fhirpath/types"
)

// "FHIRPath escape sequences for strings also work for delimited identifiers"
// (Identifiers). The expected values are those of the String section.
var identifierEscapes = []struct{ written, name string }{
	{`a\'b`, "a'b"},
	{`a\"b`, `a"b`},
	{"a\\`b", "a`b"},
	{`a\rb`, "a\rb"},
	{`a\nb`, "a\nb"},
	{`a\tb`, "a\tb"},
	{`a\fb`, "a\fb"},
	{`a\\b`, `a\b`},
	{`a\\nb`, `a\nb`},
	{`\u0061bc`, "abc"},
	{`a\u0060b`, "a`b"},
	{`a\u002eb`, "a.b"},
	{`a.b`, "a.b"},
	{`a\uD83D\uDD25b`, "a🔥b"},
	// "If a \ is used at the beginning of a non-escape sequence, it will be
	// ignored"
	{`a\pb`, "apb"},
	{`a\3b`, "a3b"},
	{`a\u005`, "au005"},
}

func TestEscapesInDelimitedMembersFunctionsAndVariables(t *testing.T) {
	for _, tc := range identifierEscapes {
		resource, err := json.Marshal(map[string]any{"resourceType": "Basic", tc.name: "found"})
		if err != nil {
			t.Fatal(err)
		}
		member := fhirpath.MustCompile("`" + tc.written + "`")
		got, err := member.Evaluate(resource)
		if err != nil || len(got) != 1 || got[0].String() != "found" {
			t.Errorf("member `%s`: got %v, %v", tc.written, got, err)
		}

		calls := fhirpath.MustCompile("`" + tc.written + "`()").Calls()
		if len(calls) != 1 || calls[0].Name != tc.name {
			t.Errorf("function `%s`(): got %v, want %q", tc.written, calls, tc.name)
		}

		variable := fhirpath.MustCompile("%`" + tc.written + "`.probe()")
		if got := variable.Calls()[0].Receivers; !slices.Equal(got, []string{tc.name}) {
			t.Errorf("receivers of %%`%s`: got %q, want %q", tc.written, got, tc.name)
		}
		ctx := eval.NewContext([]byte(`{}`))
		ctx.SetVariable(tc.name, types.Collection{types.NewString("found")})
		got, err = fhirpath.MustCompile("%`" + tc.written + "`").EvaluateWithContext(ctx)
		if err != nil || len(got) != 1 || got[0].String() != "found" {
			t.Errorf("variable %%`%s`: got %v, %v", tc.written, got, err)
		}
	}
}

// The same expression evaluates and names the same function, and variable
// names are decoded before %ext- and %vs- are looked up.
func TestEscapesDecodedBeforeLookup(t *testing.T) {
	for _, tc := range []struct{ expr, want string }{
		{"{}.`\\u0065mpty`()", "true"},
		{"%`ext\\u002dfoo`", "http://hl7.org/fhir/StructureDefinition/foo"},
		{"%`vs\\u002dfoo`", "http://hl7.org/fhir/ValueSet/foo"},
		// El visitor, que evalúa lo que no está compilado
		{"-1.`\\u0061bs`()", "-1"},
		{"%`vs\\u002dfoo` is System.`\\u0053tring`", "true"},
	} {
		got, err := fhirpath.Evaluate([]byte(`{}`), tc.expr)
		if err != nil || len(got) != 1 || got[0].String() != tc.want {
			t.Errorf("%s: got %v, %v; want %s", tc.expr, got, err, tc.want)
		}
	}
}

func TestEscapesInTypeSpecifiers(t *testing.T) {
	for _, expr := range []string{
		"1 is `\\u0049nteger`",
		"1 is System.`\\u0049nteger`",
		"1 is `\\u0053ystem`.Integer",
		"1 is `\\Integer`",
		"(1 as `\\u0049nteger`) = 1",
		"1.is(System.`\\u0049nteger`)",
		"1.as(`\\u0049nteger`) = 1",
		"1.ofType(`\\u0053ystem`.`\\u0049nteger`) = 1",
		"(1 is `Integer\\\\`).not()",
	} {
		got, err := fhirpath.Evaluate([]byte(`{}`), expr)
		if err != nil || len(got) != 1 || got[0].String() != "true" {
			t.Errorf("%s: got %v, %v", expr, got, err)
		}
	}
}

// A custom function with TypeArgs receives the name its text stands for.
func TestEscapesInACustomTypeArgument(t *testing.T) {
	funcs.Register(eval.FuncDef{
		Name:     "testEscapedTypeArg",
		MinArgs:  1,
		MaxArgs:  1,
		TypeArgs: []int{0},
		Fn: func(_ *eval.Context, _ types.Collection, args []interface{}) (types.Collection, error) {
			return args[0].(types.Collection), nil
		},
	})
	got, err := fhirpath.Evaluate([]byte(`{}`), "testEscapedTypeArg(FHIR.`\\u004fbservation`)")
	if err != nil || len(got) != 1 || got[0].String() != "FHIR.Observation" {
		t.Errorf("got %v, %v; want FHIR.Observation", got, err)
	}
}

// The text gives a lone surrogate no meaning. It reads as U+FFFD, as
// encoding/json reads it, in an identifier and in a string alike.
func TestLoneSurrogateInIdentifierReadsAsInAString(t *testing.T) {
	const want = "a\uFFFDb"
	got, err := fhirpath.Evaluate([]byte(`{}`), `'a\uD83Db'`)
	if err != nil || len(got) != 1 || got[0].String() != want {
		t.Errorf("string: got %v, %v; want %q", got, err, want)
	}
	calls := fhirpath.MustCompile("`a\\uD83Db`()").Calls()
	if len(calls) != 1 || calls[0].Name != want {
		t.Errorf("identifier: got %q, want %q", calls, want)
	}
}

func TestAnalyzeDecodesDelimitedIdentifiers(t *testing.T) {
	model := analysisModel{}
	for _, expr := range []string{
		"`\\u006eame`.given",
		"Patient.`\\u006eame`.`\\u0067iven`",
		"name.`\\u0077here`(use = 'official').family",
		"(name as `\\u0048umanName`).given",
		"name.ofType(`\\u0048umanName`).given",
	} {
		if err := fhirpath.MustCompile(expr).Analyze(model, "Patient"); err != nil {
			t.Errorf("%s: %v", expr, err)
		}
	}
	// Lo que se prueba mal con el nombre escrito se prueba mal con el escapado
	for _, expr := range []string{
		"name.`\\u0067iven1`",
		"(name as `\\u0048umanName`).given1",
		"name.ofType(`\\u0048umanName`).given1",
		"name.children().`\\u0066irst`()",
		"name.`\\u0063hildren`().first()",
		"name.`\\u0063hildren`()[0]",
	} {
		if err := fhirpath.MustCompile(expr).Analyze(model, "Patient"); err == nil {
			t.Errorf("%s: no fault", expr)
		}
	}
}

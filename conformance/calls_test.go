package conformance

import (
	"encoding/xml"
	"os"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/funcs"
	"github.com/gofhir/fhirpath/parser/grammar"
)

// lookedUp anota cada función que la evaluación busca.
type lookedUp map[string]bool

func (l lookedUp) Get(name string) (eval.FuncDef, bool) {
	l[name] = true
	return funcs.GetRegistry().Get(name)
}

// Every function evaluation looks up, over the official suites and the spec
// cases, is among the ones Calls lists.
func TestCallsListEveryFunctionEvaluationLooksUp(t *testing.T) {
	all := corpora()
	for _, area := range specAreas(t) {
		all = append(all, specCorpora(area)...)
	}

	expressions, looked := 0, 0
	for _, c := range all {
		data, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		var suite suiteFileXML
		if err := xml.Unmarshal(data, &suite); err != nil {
			t.Fatal(err)
		}
		inputs := newInputLoader(t, c.inputDir, c.readXML)
		// Una sola variante basta: la última es la que lleva modelo
		model := c.variants[len(c.variants)-1].model

		for _, group := range suite.Groups {
			if group.FHIR != "" && group.FHIR != c.fhir {
				continue
			}
			for _, tc := range group.Tests {
				source := strings.TrimSpace(tc.Expression.Text)
				expr, err := fhirpath.Compile(source)
				if err != nil {
					continue
				}
				resource, ok := inputs.load(tc.InputFile)
				if !ok {
					continue
				}
				expressions++

				listed := map[string]bool{}
				for _, call := range expr.Calls() {
					listed[call.Name] = true
				}

				ctx := eval.NewContext(resource)
				ctx.SetModel(model)
				ctx.SetLimit("maxCollectionSize", 10000)
				parser := grammar.NewfhirpathParser(antlr.NewCommonTokenStream(
					grammar.NewfhirpathLexer(antlr.NewInputStream(source)), antlr.TokenDefaultChannel))
				seen := lookedUp{}
				// Muchos casos esperan un error; lo buscado hasta ahí vale igual
				_, _ = eval.NewEvaluator(ctx, seen).EvaluateNode(eval.Compile(parser.EntireExpression()))

				for name := range seen {
					looked++
					if !listed[name] {
						t.Errorf("%s: %s was looked up and is not listed", source, name)
					}
				}
			}
		}
	}
	if looked == 0 {
		t.Fatal("no function looked up")
	}
	t.Logf("%d expressions, %d lookups", expressions, looked)
}

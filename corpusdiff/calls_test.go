package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/funcs"
	"github.com/gofhir/fhirpath/parser/grammar"
)

type lookedUp map[string]bool

func (l lookedUp) Get(name string) (eval.FuncDef, bool) {
	l[name] = true
	return funcs.GetRegistry().Get(name)
}

// Every function evaluation looks up in a constraint of the R4, R4B and R5
// core packages is among the ones Calls lists. Fetched and skipped as
// TestCoreConstraintsAnalyze.
func TestCallsListEveryFunctionOfCoreConstraints(t *testing.T) {
	cache := filepath.Join("..", "build", "corpusdiff", "cache")
	for name, version := range versions {
		t.Run(name, func(t *testing.T) {
			dir, err := fetch(cache, version.core)
			files, err := filepath.Glob(filepath.Join(fetchedOrSkip(t, dir, err), "StructureDefinition-*.json"))
			if err != nil {
				t.Fatal(err)
			}
			// La misma expresión se repite en miles de elementos
			done := map[string]bool{}
			looked := 0
			for _, file := range files {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				var sd structureDefinition
				if json.Unmarshal(data, &sd) != nil {
					continue
				}
				for _, element := range sd.Snapshot.Element {
					for _, c := range element.Constraint {
						if c.Expression == "" || done[c.Expression] {
							continue
						}
						done[c.Expression] = true
						expr, err := fhirpath.Compile(c.Expression)
						if err != nil {
							continue
						}
						listed := map[string]bool{}
						for _, call := range expr.Calls() {
							listed[call.Name] = true
						}
						parser := grammar.NewfhirpathParser(antlr.NewCommonTokenStream(
							grammar.NewfhirpathLexer(antlr.NewInputStream(c.Expression)), antlr.TokenDefaultChannel))
						seen := lookedUp{}
						ctx := eval.NewContext([]byte(`{"resourceType":"` + sd.Type + `"}`))
						_, _ = eval.NewEvaluator(ctx, seen).EvaluateNode(eval.Compile(parser.EntireExpression()))
						for function := range seen {
							looked++
							if !listed[function] {
								t.Errorf("%s: %s was looked up and is not listed", c.Expression, function)
							}
						}
					}
				}
			}
			if looked == 0 {
				t.Fatal("no function looked up")
			}
			t.Logf("%d expressions, %d lookups", len(done), looked)
		})
	}
}

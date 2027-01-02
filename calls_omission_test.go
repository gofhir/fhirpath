package fhirpath

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/funcs"
	"github.com/gofhir/fhirpath/types"
)

// probeRegistry responde el registro global y cualquier probeN, que anota la
// entrada que recibe y la devuelve.
type probeRegistry struct{ seen map[string][]types.Collection }

func (r probeRegistry) Get(name string) (eval.FuncDef, bool) {
	if !strings.HasPrefix(name, "probe") {
		return funcs.GetRegistry().Get(name)
	}
	return eval.FuncDef{Name: name, Fn: func(_ *eval.Context, input types.Collection, _ []interface{}) (types.Collection, error) {
		r.seen[name] = append(r.seen[name], slices.Clone(input))
		return input, nil
	}}, true
}

type callGenerator struct {
	rng    *rand.Rand
	probes int
	names  []string // las funciones del registro que reciben alguno
}

func (g *callGenerator) pick(options ...string) string { return options[g.rng.IntN(len(options))] }

func (g *callGenerator) expr(depth int) string {
	if depth <= 0 {
		return g.pick("%a", "%b", "%c", "%a", "%b", "%c", "%a", "%b", "%c", "%x", "%y", "$this", "$total", "1", "{}", "'s'", "true", "name")
	}
	switch g.rng.IntN(8) {
	case 0:
		return g.probe(g.expr(depth - 1))
	case 1:
		return "(" + g.expr(depth-1) + " | " + g.expr(depth-1) + ")"
	case 2:
		return g.expr(0)
	case 3:
		name := g.pick("'x'", "'y'", "('x')", "'x'")
		return g.expr(depth-1) + ".defineVariable(" + name + ", " + g.expr(depth-1) + ").select(" + g.expr(depth-1) + ")"
	case 4:
		return g.call(g.pick("where", "select", "repeat", "repeatAll", "aggregate", "sort",
			"iif", "exists", "all", "trace", "coalesce", "combine", "union"), depth)
	default:
		return g.call(g.names[g.rng.IntN(len(g.names))], depth)
	}
}

func (g *callGenerator) probe(input string) string {
	g.probes++
	return fmt.Sprintf("%s.probe%d()", input, g.probes)
}

func (g *callGenerator) call(name string, depth int) string {
	def, _ := funcs.GetRegistry().Get(name)
	limit := def.MaxArgs
	if limit < 0 {
		limit = 3
	}
	count := def.MinArgs + g.rng.IntN(limit-def.MinArgs+1)
	if count == 0 && limit > 0 {
		count = 1
	}
	args := make([]string, count)
	for i := range args {
		if slices.Contains(def.TypeArgs, i) {
			args[i] = "String"
			continue
		}
		args[i] = g.expr(depth - 1)
		if g.rng.IntN(2) == 0 {
			args[i] = g.probe(args[i])
		}
	}
	switch {
	case name == "iif" && count > 0:
		args[0] = g.pick("true", "false", "$this.exists()")
	case name == "trace" && count > 0:
		args[0] = "'t'"
	case name == "defineVariable" && count > 0:
		args[0] = g.pick("'x'", "'y'")
	}
	left := ""
	if g.rng.IntN(4) > 0 {
		left = g.expr(depth-1) + "."
	}
	return left + name + "(" + strings.Join(args, ", ") + ")"
}

// None omitted: every variable holds a value of its own, and the one a probe
// is given a value of is among the receivers of that call.
func TestCallsOmitNoReceiver(t *testing.T) {
	g := &callGenerator{rng: rand.New(rand.NewPCG(320, 52))}
	for _, name := range funcs.GetRegistry().List() {
		if def, _ := funcs.GetRegistry().Get(name); def.MaxArgs != 0 {
			g.names = append(g.names, name)
		}
	}
	slices.Sort(g.names) // el orden del registro varía de una corrida a otra

	sources := make([]string, 0, 3*len(g.names)+600)
	// Cada función, envolviendo un probe y con un probe detrás
	for _, name := range g.names {
		for range 3 {
			sources = append(sources, g.probe("("+g.call(name, 2)+")"))
		}
	}
	for range 600 {
		sources = append(sources, g.probe("("+g.expr(4)+")"))
	}

	checked := 0
	for _, source := range sources {
		e, err := Compile(source)
		if err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		receivers := map[string][]string{}
		for _, c := range e.Calls() {
			receivers[c.Name] = c.Receivers
		}

		ctx := eval.NewContext([]byte(`{"resourceType":"Patient","name":[{"given":["g"]}]}`))
		for _, name := range []string{"a", "b", "c"} {
			ctx.SetVariable(name, types.Collection{types.NewString("value-of-" + name)})
		}
		// repeatAll sobre lo que ya tiene no termina sin un límite
		ctx.SetLimit("maxCollectionSize", 20)
		registry := probeRegistry{seen: map[string][]types.Collection{}}
		// Un error de evaluación es esperable; lo visto hasta ahí vale igual
		_, _ = eval.NewEvaluator(ctx, registry).EvaluateNode(e.node)

		for probe, inputs := range registry.seen {
			for _, input := range inputs {
				for _, item := range input {
					variable, ok := strings.CutPrefix(item.String(), "value-of-")
					if !ok {
						continue
					}
					checked++
					if !slices.Contains(receivers[probe], variable) {
						t.Fatalf("%s: %s was given %%%s, receivers %v", source, probe, variable, receivers[probe])
					}
				}
			}
		}
	}
	// Sin esto la prueba podría pasar sin haber mirado nada
	if checked < 500 {
		t.Fatalf("only %d values checked over %d expressions", checked, len(sources))
	}
	t.Logf("%d values checked over %d expressions", checked, len(sources))
}

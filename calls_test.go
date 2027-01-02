package fhirpath_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/gofhir/fhirpath"
)

// written escribe las llamadas como "name[receiver receiver] name[]".
func written(calls []fhirpath.Call) string {
	out := make([]string, len(calls))
	for i, c := range calls {
		out[i] = c.Name + "[" + strings.Join(c.Receivers, " ") + "]"
	}
	return strings.Join(out, " ")
}

func checkCalls(t *testing.T, cases []struct{ expr, want string }) {
	t.Helper()
	for _, tc := range cases {
		expr, err := fhirpath.Compile(tc.expr)
		if err != nil {
			t.Errorf("%s: %v", tc.expr, err)
			continue
		}
		if got := written(expr.Calls()); got != tc.want {
			t.Errorf("%s\n   got: %s\n  want: %s", tc.expr, got, tc.want)
		}
	}
}

// The acceptance table of #320.
func TestCallsAcceptance(t *testing.T) {
	checkCalls(t, []struct{ expr, want string }{
		{"`\\u0072esolve`()", "resolve[]"},
		{"`resolve`()", "resolve[]"},
		// By the issue's own definition iif and resolve are on a too
		{"%a.select(iif(true, $this.resolve(), 1))", "select[a] iif[a] resolve[a]"},
		{"%server.read('Patient','1')", "read[server]"},
		{"%'server'.read('Patient','1')", "read[server]"},
		{"%`'server'`.read('Patient','1')", "read['server']"},
		{"%server.select(read('Patient','1'))", "select[server] read[server]"},
		{"%server.at('u').read('Patient','1')", "at[server] read[server]"},
		{"%factory.code('x')", "code[factory]"},
		{"(%factory).create(Patient)", "create[factory]"},
		{"'resolve()'", ""},
		{"%a = 'x.resolve()' // resolve()", ""},
		{"resolve", ""},
		{"%a.slice", ""},
	})
}

func TestCallsReceivers(t *testing.T) {
	checkCalls(t, []struct{ expr, want string }{
		// Nada escrito, nada de donde venir: en la raíz el scope no viene de ninguna
		{"probe()", "probe[]"},
		{"$this.probe()", "probe[]"},
		{"$total.probe()", "probe[]"},
		{"name.probe()", "probe[]"},
		{"$index.probe()", "probe[]"},
		{"(1 + 2).probe()", "probe[]"},

		// La entrada es de lo que viene el lado izquierdo, también en sus paréntesis
		{"%a.probe()", "probe[a]"},
		{"%a.b.c.probe()", "probe[a]"},
		{"(%a | %b).probe()", "probe[a b]"},
		{"(%b | %a).probe()", "probe[b a]"},
		{"(%a + %b).probe()", "probe[a b]"},
		{"(-%a).probe()", "probe[a]"},
		{"(%a as Integer).probe()", "probe[a]"},
		{"%a[%i].probe()", "probe[a i]"},
		{"{}.combine(%a).probe()", "combine[] probe[a]"},
		{"%a.exists(%b).probe()", "exists[a] probe[a b]"},
		{"%a.where(%flag).read()", "where[a] read[a flag]"},
		{"iif(%flag, %a, %b).probe()", "iif[] probe[flag a b]"},
		{"Patient.where(%server.x()).read()", "where[] x[server] read[server]"},

		// El scope de un argumento es la entrada y el scope de la llamada
		{"%a.where(probe())", "where[a] probe[a]"},
		{"%a.where(name.probe())", "where[a] probe[a]"},
		{"%a.select(%b.where(probe()))", "select[a] where[b] probe[a b]"},
		{"%a.select(1.probe())", "select[a] probe[]"},
		{"%a.select({}.combine($this).probe())", "select[a] combine[] probe[a]"},
		{"%a.select(%b.combine($this.first()))", "select[a] combine[b] first[a b]"},
		{"%b.select(%a.where(name)).probe()", "select[b] where[a] probe[b a]"},
		{"%a.select(%b.sort(combine($this.probe()).count()))",
			"select[a] sort[b] combine[a b] probe[a b] count[a b]"},
		{"(1 | 2).sort(($this != 1 or defineVariable('x', %b).exists()).toInteger()).select(%x.probe())",
			"sort[] defineVariable[] exists[b] toInteger[b] select[b] probe[b x]"},

		// repeat, repeatAll y aggregate se alimentan de lo que devuelven
		{"%a.repeat(iif(probe(), %b, {}))", "repeat[a] iif[a b] probe[a b]"},
		{"%a.repeatAll($this.probe() | %b)", "repeatAll[a] probe[a b]"},
		{"%a.aggregate($total.probe(), %seed)", "aggregate[a] probe[a seed]"},
		{"aggregate($total.probe(), %seed)", "aggregate[] probe[seed]"},
		{"1.aggregate({}.aggregate($total, $total.probe()), %seed)",
			"aggregate[] aggregate[] probe[seed]"},

		// $total es del scope, también tras un punto
		{"%a.where($total.probe())", "where[a] probe[a]"},
		{"%a.where({}.$total.probe())", "where[a] probe[a]"},

		// Las ramas que una evaluación salta se listan
		{"false and %a.probe()", "probe[a]"},
		{"iif(false, %a.probe(), 1)", "iif[] probe[a]"},
		{"%a.where(false).select(%b.probe())", "where[a] select[a] probe[b]"},

		// Funciones desconocidas, nombres repetidos y orden de posición
		{"%a.nope().probe()", "nope[a] probe[a]"},
		{"nope(%a).probe()", "nope[] probe[a]"},
		{"(%a | %a).union(%a).probe()", "union[a] probe[a]"},
		{"(%`a` | %'a').probe()", "probe[a]"},
		{"%a.f(g()).h(i())", "f[a] g[a] h[a] i[a]"},
	})
}

func TestCallsDefineVariable(t *testing.T) {
	checkCalls(t, []struct{ expr, want string }{
		{"defineVariable('x', %b).select(%x.probe())", "defineVariable[] select[b] probe[b x]"},
		{"%a.defineVariable('x').select(%x.probe())", "defineVariable[a] select[a] probe[a x]"},
		{"%a.defineVariable('x', %b) | %x.probe()", "defineVariable[a] probe[a b x]"},
		{"%a.combine(defineVariable('x', %b) = %x.probe())", "combine[a] defineVariable[a] probe[a b x]"},
		{"%a.combine(defineVariable('x', %b), %x.probe())", "combine[a] defineVariable[a] probe[a b x]"},
		{"%a.defineVariable('x', %b).probe()", "defineVariable[a] probe[a b]"},
		{"%a.select(defineVariable('x', name)) | %x.probe()", "select[a] defineVariable[a] probe[a x]"},
		// Una definición que ningún scope alcanza cuenta igual
		{"%x.probe() | %b.defineVariable('x')", "probe[x b] defineVariable[b]"},
		// Un nombre que no es literal vale por todas
		{"defineVariable('x' + 'y', %b).select(%z.probe())", "defineVariable[] select[b] probe[b z]"},
		{"defineVariable(name, %x) | defineVariable('x', %a) | %z.probe()",
			"defineVariable[] defineVariable[] probe[x a z]"},
		{"defineVariable('x', %a) | defineVariable(name, %b) | %x.probe()",
			"defineVariable[] defineVariable[] probe[a b x]"},
		{"defineVariable('x', name) | defineVariable(name, %b) | %x.probe()",
			"defineVariable[] defineVariable[] probe[b x]"},
		// Definiciones que se remiten unas a otras
		{"defineVariable('x', %a).defineVariable('y', %x).select(%y.probe())",
			"defineVariable[] defineVariable[a] select[a x] probe[a x y]"},
		{"%y.probe() | defineVariable('y', %x) | defineVariable('x', %a)",
			"probe[y x a] defineVariable[] defineVariable[]"},
		{"%x.probe() | defineVariable('x', %y) | defineVariable('y', %z) | defineVariable('z', %a)",
			"probe[x y z a] defineVariable[] defineVariable[] defineVariable[]"},
		{"defineVariable('x', %y) | defineVariable('y', %x) | %x.probe()",
			"defineVariable[] defineVariable[] probe[y x]"},
	})
}

// More than one machine word of variables keeps their order.
func TestCallsManyVariables(t *testing.T) {
	const n = 130
	source, want := make([]string, 0, n), make([]string, 0, n)
	for i := range n {
		source = append(source, fmt.Sprintf("%%v%d", i))
		want = append(want, fmt.Sprintf("v%d", i))
	}
	calls := fhirpath.MustCompile("(" + strings.Join(source, " | ") + ").probe()").Calls()
	if got := written(calls); got != "probe["+strings.Join(want, " ")+"]" {
		t.Errorf("got %s", got)
	}
}

// Calls and evaluation share a compiled expression; -race is what judges.
func TestCallsConcurrentWithEvaluation(t *testing.T) {
	expr := fhirpath.MustCompile("defineVariable('x', name).where(%x.exists()).select(`given`.first())")
	want := written(expr.Calls())
	resource := []byte(`{"resourceType":"Patient","name":[{"given":["a","b"]}]}`)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				if got := written(expr.Calls()); got != want {
					t.Errorf("got %s", got)
				}
				if _, err := expr.Evaluate(resource); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
}

func ExampleExpression_Calls() {
	expr := fhirpath.MustCompile("%server.select(read('Patient', '1')) | resolve()")
	for _, call := range expr.Calls() {
		fmt.Println(call.Name, call.Receivers)
	}
	// Output:
	// select [server]
	// read [server]
	// resolve []
}

// El costo en los dos casos en que una implementación descuidada sería
// cuadrática: anidamiento profundo y una unión larga, con y sin variables.
func BenchmarkCalls(b *testing.B) {
	nested := func(n int, open, core string) string {
		return strings.Repeat(open, n) + core + strings.Repeat(")", n)
	}
	union := func(n int, item string) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = fmt.Sprintf(item, i)
		}
		return strings.Join(parts, " | ")
	}
	chain := "%v0.probe()"
	for i := range 200 {
		chain += fmt.Sprintf(" | defineVariable('v%d', %%v%d)", i, i+1)
	}
	for _, bc := range []struct{ name, expr string }{
		{"nested100", nested(100, "%a.where(", "true")},
		{"nestedRepeat100", nested(100, "%a.repeat(", "%b")},
		{"union1000", union(1000, "name%d.first()")},
		{"unionVariables1000", union(1000, "%%v%d.first()")},
		{"definitions200", chain},
	} {
		expr := fhirpath.MustCompile(bc.expr)
		b.Run(bc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				expr.Calls()
			}
		})
	}
}

// Sin llamadas no hay nada que seguir, y un conjunto de definiciones se guarda
// solo para la variable que alguien define: mil variables distintas no asignan
// un conjunto más cada una que mil veces la misma.
func TestCallsKeepsNoSetForAVariableNobodyDefines(t *testing.T) {
	const n = 1000
	allocs := func(name func(i int) string, last string) float64 {
		var b strings.Builder
		for i := range n {
			b.WriteString(name(i) + " | ")
		}
		expr := fhirpath.MustCompile(b.String() + last)
		return testing.AllocsPerRun(5, func() { expr.Calls() })
	}
	distinct := func(i int) string { return fmt.Sprintf("%%v%04d", i) }
	same := func(int) string { return "%v0000" }
	if one, many := allocs(same, "probe()"), allocs(distinct, "probe()"); many-one > n/2 {
		t.Errorf("%d variables allocate %v times and one allocates %v", n, many, one)
	}
	if without, with := allocs(distinct, "1"), allocs(distinct, "probe()"); with-without < n {
		t.Errorf("without a call it allocates %v times and with one %v: it was walked", without, with)
	}
}

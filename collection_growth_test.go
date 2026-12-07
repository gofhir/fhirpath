package fhirpath_test

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/types"
)

// Plan 030 (docs/plans/030-collection-size-limit.md), §5: una colección más
// larga que max(limit, piso) es un error, donde el piso son los nodos de la
// entrada (los bytes para split() y toChars()). Los valores esperados salen de
// esa regla y de los conteos escritos a mano en cada caso, no de correr el
// código.

// growthNodes cuenta, con encoding/json y no con el escaneo del motor, los
// valores JSON que no son arreglos (objetos, elementos de arreglo, valores de
// campo, null incluido), la raíz incluida y el valor de resourceType también,
// porque la navegación lo entrega (plan 030, §5 punto 1 y §10).
func growthNodes(t *testing.T, doc string) int {
	t.Helper()
	var v interface{}
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatalf("%s: %v", doc, err)
	}
	var count func(v interface{}) int
	count = func(v interface{}) int {
		switch x := v.(type) {
		case map[string]interface{}:
			n := 1
			for _, c := range x {
				n += count(c)
			}
			return n
		case []interface{}:
			n := 0
			for _, c := range x {
				n += count(c)
			}
			return n
		}
		return 1
	}
	return count(v)
}

// Los documentos de los casos. Cada piso (nodos) está contado a mano y
// verificado contra growthNodes en TestGrowthFloorsAreWhatThePlanCounts.
const (
	// raíz 1 + resourceType 1 + 3 elementos = 5
	docB = `{"resourceType":"Basic","a":[1,2,3]}`
	// raíz 1 + resourceType 1 + a, b, c, d, e = 7
	docC = `{"resourceType":"Basic","a":{"b":{"c":{"d":{"e":1}}}}}`
	// raíz 1 + rt 1 + x(3) + a(2) = 7
	docF = `{"resourceType":"Basic","x":[1,2,3],"a":[1,2]}`
	// raíz 1 + rt 1 + x(3) + a(3) = 8
	docH = `{"resourceType":"Basic","x":[1,2,3],"a":[1,2,3]}`
	// raíz 1 + rt 1 + x(2) + a(4) = 8
	docJ = `{"resourceType":"Basic","x":[1,2],"a":[1,2,3,4]}`
	// raíz 1 + rt 1 + x(3) + a(4) = 9
	docL = `{"resourceType":"Basic","x":[1,2,3],"a":[1,2,3,4]}`
	// raíz 1 + rt 1 + x(3) + a(3) + b(5) = 13
	docK = `{"resourceType":"Basic","x":[1,2,3],"a":[1,2,3],"b":[1,2,3,4,5]}`
	// raíz 1 + rt 1 + x(3) + a(4) + b(5) = 14
	docN = `{"resourceType":"Basic","x":[1,2,3],"a":[1,2,3,4],"b":[1,2,3,4,5]}`
	// Un Basic sin nada: raíz 1 + rt 1 = 2 nodos, 24 bytes
	docEmpty = `{"resourceType":"Basic"}`
	// raíz 1 + rt 1 + id = 3 nodos
	docID = `{"resourceType":"Basic","id":"abcdefghij"}`
	// raíz 1 + rt 1 + a..f = 8
	docDeep = `{"resourceType":"Basic","a":{"b":{"c":{"d":{"e":{"f":1}}}}}}`
	// Observation con tres elementos component, el de probe030/limit.txt:
	// raíz 1 + rt 1 + status 1 + code 2 + 3 component de 3 nodos = 14
	docObs = `{"resourceType":"Observation","status":"final","code":{"text":"c"},` +
		`"component":[{"code":{"text":"a"}},{"code":{"text":"b"}},{"code":{"text":"c"}}]}`
)

func TestGrowthFloorsAreWhatThePlanCounts(t *testing.T) {
	for doc, want := range map[string]int{
		docB: 5, docC: 7, docF: 7, docH: 8, docJ: 8, docL: 9, docK: 13, docN: 14,
		docEmpty: 2, docID: 3, docDeep: 8, docObs: 14,
	} {
		if got := growthNodes(t, doc); got != want {
			t.Errorf("%s: nodes = %d, want %d", doc, got, want)
		}
	}
	if len(docEmpty) != 24 {
		t.Errorf("docEmpty is %d bytes, the cases below assume 24", len(docEmpty))
	}
}

type growthCase struct {
	name  string
	doc   string
	expr  string
	limit int
	vars  map[string]string // variables puestos con WithVariable (SetVariable)
	want  int               // elementos esperados si no hay error
	fails bool              // se espera el error de tamaño
}

func runGrowthCase(t *testing.T, tc growthCase) {
	t.Helper()
	opts := make([]fhirpath.EvalOption, 0, 1+len(tc.vars))
	opts = append(opts, fhirpath.WithMaxCollectionSize(tc.limit))
	for name, doc := range tc.vars {
		col, err := types.JSONToCollection([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		opts = append(opts, fhirpath.WithVariable(name, col))
	}
	got, err := fhirpath.MustCompile(tc.expr).EvaluateWithOptions([]byte(tc.doc), opts...)
	if tc.fails {
		if err == nil {
			t.Fatalf("%s at limit %d: %d items, want the collection size error", tc.expr, tc.limit, len(got))
		}
		if !strings.Contains(err.Error(), "collection size") || !strings.Contains(err.Error(), "exceeds maximum allowed") {
			t.Fatalf("%s: error %q is not the collection size error", tc.expr, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("%s at limit %d: %v", tc.expr, tc.limit, err)
	}
	if len(got) != tc.want {
		t.Fatalf("%s at limit %d: %d items, want %d", tc.expr, tc.limit, len(got), tc.want)
	}
}

func TestGrowthSites(t *testing.T) {
	cases := []growthCase{
		// combine(): piso 5 (docB); a tiene 3
		{name: "combine below the floor answers", doc: docB, expr: "a.combine(a.first())", limit: 2, want: 4},
		{name: "combine at the floor answers", doc: docB, expr: "a.combine(a.take(2))", limit: 2, want: 5},
		{name: "combine one past the floor errors", doc: docB, expr: "a.combine(a)", limit: 2, fails: true},
		{name: "combine limit above the floor: 6 answers", doc: docB, expr: "a.combine(a)", limit: 6, want: 6},
		{name: "combine limit above the floor: 5 is one short", doc: docB, expr: "a.combine(a)", limit: 5, fails: true},
		{name: "combine limit 0 never errors", doc: docB, expr: "a.combine(a)", limit: 0, want: 6},
		{name: "combine negative limit never errors", doc: docB, expr: "a.combine(a)", limit: -1, want: 6},

		// descendants(): docC tiene piso 7; descendants() da 5, dos veces da 10
		{name: "descendants below the floor answers above the limit", doc: docC, expr: "descendants()", limit: 2, want: 5},
		{name: "descendants twice passes the floor", doc: docC, expr: "descendants().descendants()", limit: 2, fails: true},
		{name: "descendants twice, limit equal to the count answers", doc: docC, expr: "descendants().descendants()", limit: 10, want: 10},
		{name: "descendants twice, limit one short errors", doc: docC, expr: "descendants().descendants()", limit: 9, fails: true},
		{name: "descendants twice, limit 0 never errors", doc: docC, expr: "descendants().descendants()", limit: 0, want: 10},

		// children(): docH piso 8, la raíz tiene 6 hijos; tres copias de la raíz dan 18
		{name: "children below the floor answers", doc: docH, expr: "children()", limit: 2, want: 6},
		{name: "children of copies passes the floor", doc: docH, expr: "x.select(%resource).children()", limit: 3, fails: true},
		{name: "children of copies, limit equal to the count answers", doc: docH, expr: "x.select(%resource).children()", limit: 18, want: 18},
		{name: "children of copies, limit one short errors", doc: docH, expr: "x.select(%resource).children()", limit: 17, fails: true},
		{name: "children of copies, limit 0 never errors", doc: docH, expr: "x.select(%resource).children()", limit: 0, want: 18},

		// navegación: select(%resource) repite la raíz y el paso siguiente multiplica
		{name: "navigation above the limit, below the floor answers", doc: docB, expr: "a", limit: 2, want: 3},
		{name: "navigation below the floor answers", doc: docF, expr: "x.select(%resource).a", limit: 3, want: 6},
		{name: "navigation exactly at the floor answers", doc: docJ, expr: "x.select(%resource).a", limit: 2, want: 8},
		{name: "navigation one past the floor errors", doc: docH, expr: "x.select(%resource).a", limit: 3, fails: true},
		{name: "navigation squared errors", doc: docH, expr: "x.select(%resource).a", limit: 3, fails: true},
		{name: "navigation squared, limit equal to the count answers", doc: docH, expr: "x.select(%resource).a", limit: 9, want: 9},
		{name: "navigation squared, limit one short errors", doc: docH, expr: "x.select(%resource).a", limit: 8, fails: true},
		{name: "navigation squared, limit 0 never errors", doc: docH, expr: "x.select(%resource).a", limit: 0, want: 9},

		// split() y toChars(): el piso son los bytes (24 en docEmpty)
		{name: "toChars of the id answers above the limit", doc: docID, expr: "id.toChars()", limit: 2, want: 10},
		{name: "toChars at the byte floor answers", doc: docEmpty, expr: "'" + strings.Repeat("a", 24) + "'.toChars()", limit: 2, want: 24},
		{name: "toChars one past the byte floor errors", doc: docEmpty, expr: "'" + strings.Repeat("a", 25) + "'.toChars()", limit: 2, fails: true},
		{name: "toChars counts characters, not bytes", doc: docEmpty, expr: "'" + strings.Repeat("é", 24) + "'.toChars()", limit: 2, want: 24},
		{name: "toChars of 25 characters errors", doc: docEmpty, expr: "'" + strings.Repeat("é", 25) + "'.toChars()", limit: 2, fails: true},
		{name: "toChars limit 0 never errors", doc: docEmpty, expr: "'" + strings.Repeat("a", 50) + "'.toChars()", limit: 0, want: 50},
		{name: "split at the byte floor answers", doc: docEmpty, expr: "'" + strings.Repeat("a,", 23) + "a'.split(',')", limit: 2, want: 24},
		{name: "split one past the byte floor errors", doc: docEmpty, expr: "'" + strings.Repeat("a,", 24) + "a'.split(',')", limit: 2, fails: true},
		{name: "split with the empty separator at the floor answers", doc: docEmpty, expr: "'" + strings.Repeat("é", 24) + "'.split('')", limit: 2, want: 24},
		{name: "split with the empty separator one past errors", doc: docEmpty, expr: "'" + strings.Repeat("é", 25) + "'.split('')", limit: 2, fails: true},
		{name: "split limit 0 never errors", doc: docEmpty, expr: "'" + strings.Repeat("a,", 49) + "a'.split(',')", limit: 0, want: 50},

		// combine() con la salida de toChars(): el piso de bytes (plan 030, R2-2 y R3-1)
		{name: "toChars then combine answers", doc: docID, expr: "id.toChars().combine('x')", limit: 2, want: 11},
		{name: "toChars then combine, both operands non-empty, past the bytes errors", doc: docEmpty,
			expr: "'" + strings.Repeat("a", 24) + "'.toChars().combine('x')", limit: 2, fails: true},

		// | y union() no se revisan: deduplican
		{name: "pipe of two large navigations answers", doc: docB, expr: "a.combine(a.first()) | a.combine(a.first())", limit: 2, want: 3},
		{name: "pipe above the limit answers", doc: docB, expr: "a | a", limit: 2, want: 3},
		{name: "union above the limit answers", doc: docB, expr: "a.union(a)", limit: 2, want: 3},

		// crecimiento con defineVariable: no suma al piso
		{name: "doubling through defineVariable errors at the first step past the floor", doc: docB,
			expr:  "defineVariable('x', a.first()).defineVariable('y', %x.combine(%x)).defineVariable('z', %y.combine(%y)).defineVariable('w', %z.combine(%z)).select(%w.count())",
			limit: 2, fails: true},
		{name: "doubling through defineVariable answers up to the floor", doc: docB,
			expr:  "defineVariable('x', a.first()).defineVariable('y', %x.combine(%x)).defineVariable('z', %y.combine(%y)).select(%z.count())",
			limit: 2, want: 1},
		{name: "defineVariable does not raise the floor", doc: docB,
			expr: "defineVariable('x', a).defineVariable('y', %x.combine(%x)).select(%y.count())", limit: 2, fails: true},

		// el piso viene de %resource puesto con SetVariable (plan 030, R2-1)
		{name: "floor from a variable answers", doc: docEmpty, vars: map[string]string{"r": docF},
			expr: "%r.x.select(%r).a", limit: 3, want: 6},
		{name: "floor from a variable, count past it errors", doc: docEmpty, vars: map[string]string{"r": docL},
			expr: "%r.x.select(%r).a", limit: 3, fails: true},
		{name: "floor from %resource set as a variable answers", doc: docEmpty, vars: map[string]string{"resource": docF},
			expr: "%resource.x.select(%resource).a", limit: 3, want: 6},
		{name: "floor from %rootResource set as a variable answers", doc: docEmpty, vars: map[string]string{"rootResource": docF},
			expr: "%rootResource.x.select(%rootResource).a", limit: 3, want: 6},
		{name: "floor from the root answers", doc: docF, expr: "x.select(%resource).a", limit: 3, want: 6},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { runGrowthCase(t, tc) })
	}
}

// Una cadena de descendants() de 1 a 4 veces: falla exactamente cuando la
// cuenta de algún paso pasa max(limit, nodos). Las cuentas salen de correr
// cada prefijo sin límite, y el piso de growthNodes.
func TestChainedDescendantsErrAtTheFloor(t *testing.T) {
	floor := growthNodes(t, docDeep)
	expr := "descendants()"
	largest := 0 // la mayor cuenta de los pasos hasta éste
	for step := 1; step <= 4; step++ {
		free, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(docDeep), fhirpath.WithMaxCollectionSize(0))
		if err != nil {
			t.Fatal(err)
		}
		largest = max(largest, len(free))
		for _, limit := range []int{2, 10, len(free), len(free) - 1} {
			want := largest > max(limit, floor)
			_, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(docDeep), fhirpath.WithMaxCollectionSize(limit))
			if (err != nil) != want {
				t.Errorf("%s (%d items) at limit %d, floor %d: error = %v, want error %v", expr, len(free), limit, floor, err, want)
			}
		}
		expr += ".descendants()"
	}
}

// Un Bundle de n entradas: select(%resource).entry da n al cuadrado, contra
// 4n+2 nodos (raíz, su resourceType, y por entrada: entry, resource,
// resourceType e id).
func bundleOf(n int) string {
	var b strings.Builder
	b.WriteString(`{"resourceType":"Bundle","entry":[`)
	for i := range n {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"resource":{"resourceType":"Basic","id":"i%d"}}`, i)
	}
	b.WriteString("]}")
	return b.String()
}

func TestSquaredNavigationOverABundleErrs(t *testing.T) {
	const n = 50
	doc := bundleOf(n)
	if got, want := growthNodes(t, doc), 4*n+2; got != want {
		t.Fatalf("bundle nodes = %d, want %d", got, want)
	}
	// select() checks its own output (n items), so the limit is n; the step
	// after it yields n*n = 2500 against 202 nodes.
	runGrowthCase(t, growthCase{doc: doc, expr: "entry.select(%resource).entry", limit: n, fails: true})
	runGrowthCase(t, growthCase{doc: doc, expr: "entry.select(%resource).entry", limit: n * n, want: n * n})
	runGrowthCase(t, growthCase{doc: doc, expr: "entry.select(%resource).entry", limit: 0, want: n * n})
	// n entries is below the floor
	runGrowthCase(t, growthCase{doc: doc, expr: "entry", limit: 2, want: n})
}

// La navegación revisa antes de construir: el error llega sin haber reservado
// lo que n al cuadrado ocupa (plan 030, Mutations: "check after building").
func TestSquaredNavigationErrsBeforeBuilding(t *testing.T) {
	const n = 1000
	doc, err := fhirpath.NewDocument([]byte(bundleOf(n)))
	if err != nil {
		t.Fatal(err)
	}
	expr := fhirpath.MustCompile("entry.select(%resource).entry")
	run := func() error {
		_, evalErr := doc.EvaluateWithOptions(expr, fhirpath.WithMaxCollectionSize(n))
		return evalErr
	}
	if run() == nil { // calienta lo que el documento guarda
		t.Fatal("expected the collection size error")
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err = run()
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("expected the collection size error")
	}
	// Construir n*n elementos (un Value son 16 bytes) ocupa más de 16 MB; el
	// techo es la cuarta parte.
	ceiling := uint64(n) * uint64(n) * 16 / 4
	if got := after.TotalAlloc - before.TotalAlloc; got > ceiling {
		t.Errorf("the evaluation allocated %d bytes before erring, ceiling %d", got, ceiling)
	}
}

// Nada de lo que los cinco filtros revisan hoy cambia: filas de
// probe030/limit.txt, límite 2, tres component. El piso (13) no los relaja.
func TestFunctionsThatCheckTodayKeepThePlainLimit(t *testing.T) {
	rows := []struct {
		expr  string
		want  int
		fails bool
	}{
		{expr: "Observation.component", want: 3},
		{expr: "Observation.component.code", want: 3},
		{expr: "Observation.component[0]", want: 1},
		{expr: "Observation.component.first()", want: 1},
		{expr: "Observation.component.count()", want: 1},
		{expr: "Observation.component.exists()", want: 1},
		{expr: "Observation.component.where(true)", fails: true},
		{expr: "Observation.component.select(code)", fails: true},
		{expr: "Observation.component.all(true)", want: 1},
		{expr: "Observation.component.exists(true)", want: 1},
		{expr: "Observation.children()", want: 5},
		{expr: "Observation.descendants()", want: 12},
		{expr: "Observation.repeat(component)", fails: true},
		{expr: "Observation.component.repeatAll(code)", fails: true},
		{expr: "1 | 2 | 3", want: 3},
		{expr: "(1|2).combine(3|4)", want: 4},
		{expr: "(1|2).union(3|4)", want: 4},
		{expr: "'a,b,c'.split(',')", want: 3},
		{expr: "'abc'.toChars()", want: 3},
		{expr: "Observation.component.code.text.distinct()", want: 3},
		{expr: "Observation.component.ofType(BackboneElement)", want: 0},
		{expr: "Observation.component.tail()", want: 2},
		{expr: "Observation.component.code.text.sort()", want: 3},
		{expr: "Observation.component.code.text.join(',')", want: 1},
		{expr: "Observation.component.trace('x')", want: 3},
		{expr: "Observation.component.aggregate($total.combine($this), {})", fails: true},
	}
	for _, row := range rows {
		t.Run(row.expr, func(t *testing.T) {
			runGrowthCase(t, growthCase{doc: docObs, expr: row.expr, limit: 2, want: row.want, fails: row.fails})
		})
	}
}

// El piso se calcula una vez por evaluación: un SetVariable entre dos
// evaluaciones sobre el mismo contexto se ve (plan 030, Mutations: "cache kept
// across evaluations").
func TestTheFloorIsNotKeptAcrossEvaluations(t *testing.T) {
	read := func(doc string) types.Collection {
		col, err := types.JSONToCollection([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		return col
	}
	expr := fhirpath.MustCompile("%r.x.select(%r).a")

	ctx := eval.NewContext([]byte(docEmpty))
	ctx.SetLimit("maxCollectionSize", 3)

	// docL: 12 items against 2 + 9: error, and the floor 11 is worked out
	ctx.SetVariable("r", read(docL))
	if _, err := expr.EvaluateWithContext(ctx); err == nil {
		t.Fatal("docL: expected the collection size error")
	}
	// docN: 12 items against 2 + 14: answers, so the floor 11 was not kept
	ctx.SetVariable("r", read(docN))
	got, err := expr.EvaluateWithContext(ctx)
	if err != nil {
		t.Fatalf("docN after docL: %v", err)
	}
	if len(got) != 12 {
		t.Fatalf("docN: %d items, want 12", len(got))
	}
	// and back to the smaller one
	ctx.SetVariable("r", read(docL))
	if _, err := expr.EvaluateWithContext(ctx); err == nil {
		t.Fatal("docL again: expected the collection size error")
	}
}

// Un Document produce un contexto por evaluación y su raíz viene de
// NewContextForRoot: el piso sale de esa raíz.
func TestTheFloorComesFromARootGivenToNewContextForRoot(t *testing.T) {
	root, err := types.JSONToCollection([]byte(docF))
	if err != nil {
		t.Fatal(err)
	}
	ctx := eval.NewContextForRoot(root)
	ctx.SetLimit("maxCollectionSize", 3)
	got, err := fhirpath.MustCompile("x.select(%resource).a").EvaluateWithContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 6 {
		t.Fatalf("%d items, want 6", len(got))
	}

	root, err = types.JSONToCollection([]byte(docH))
	if err != nil {
		t.Fatal(err)
	}
	ctx = eval.NewContextForRoot(root)
	ctx.SetLimit("maxCollectionSize", 3)
	if _, err := fhirpath.MustCompile("x.select(%resource).a").EvaluateWithContext(ctx); err == nil {
		t.Fatal("expected the collection size error")
	}
}

// Evaluate no pone límite: sin un límite no hay nada que revisar.
func TestEvaluateSetsNoLimit(t *testing.T) {
	got, err := fhirpath.Evaluate([]byte(docH), "x.select(%resource).a")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 9 {
		t.Fatalf("%d items, want 9", len(got))
	}
}

// Una raíz compartida (types.JSONToCollection, que solo se lee) la evalúan varias
// goroutines, cada una con su contexto, y el conteo del piso es seguro bajo
// -race. Un Document no se reparte entre goroutines.
func TestSeveralGoroutinesEvaluateGrowthOnOneSharedRoot(t *testing.T) {
	const n = 60
	root, err := types.JSONToCollection([]byte(bundleOf(n)))
	if err != nil {
		t.Fatal(err)
	}
	expr := fhirpath.MustCompile("entry.select(%resource).entry")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				ctx := eval.NewContextForRoot(root)
				ctx.SetLimit("maxCollectionSize", n)
				if _, err := expr.EvaluateWithContext(ctx); err == nil {
					t.Error("expected the collection size error")
					return
				}
			}
		}()
	}
	wg.Wait()
}

// extension(url) navega por sus extension y getExtensionValue(url) por ellas:
// el crecimiento por repetición se revisa en la navegación de extension. Hoja
// {"resourceType":"Basic","extension":[{"url":"u","valueString":"a"},
// {"url":"u","valueString":"b"}]}: raíz 1 + resourceType 1 + 2 extension de
// (objeto 1 + url 1 + valueString 1) = 8 nodos. Con k copias de la raíz,
// extension('u') da 2k: 8 con cuatro copias (el piso), 10 con cinco.
const docExt = `{"resourceType":"Basic","extension":[{"url":"u","valueString":"a"},{"url":"u","valueString":"b"}]}`

func TestExtensionGrowthIsChecked(t *testing.T) {
	if got := growthNodes(t, docExt); got != 8 {
		t.Fatalf("docExt has %d nodes, want 8", got)
	}
	four := "Basic.combine(Basic).combine(Basic).combine(Basic)"
	five := four + ".combine(Basic)"
	runGrowthCase(t, growthCase{doc: docExt, expr: four + ".extension('u')", limit: 2, want: 8})
	runGrowthCase(t, growthCase{doc: docExt, expr: five + ".extension('u')", limit: 2, fails: true})
	runGrowthCase(t, growthCase{doc: docExt, expr: five + ".extension('u')", limit: 0, want: 10})
	runGrowthCase(t, growthCase{doc: docExt, expr: four + ".getExtensionValue('u')", limit: 2, want: 8})
	runGrowthCase(t, growthCase{doc: docExt, expr: five + ".getExtensionValue('u')", limit: 2, fails: true})
	runGrowthCase(t, growthCase{doc: docExt, expr: five + ".hasExtension('u')", limit: 2, fails: true})

	// Un value[x] escrito como arreglo da un elemento por cada uno. Raíz 1 +
	// resourceType 1 + extension 1 + url 1 + 8 elementos = 12 nodos; doce
	// copias dan 12 extension items (no pasa) y 12*8 = 96 valores (pasa).
	const docArr = `{"resourceType":"Patient","extension":[{"url":"u","valueString":["a","b","c","d","e","f","g","h"]}]}`
	if got := growthNodes(t, docArr); got != 12 {
		t.Fatalf("docArr has %d nodes, want 12", got)
	}
	twelve := "Patient" + strings.Repeat(".combine(Patient)", 11)
	runGrowthCase(t, growthCase{doc: docArr, expr: twelve + ".extension('u')", limit: 2, want: 12})
	runGrowthCase(t, growthCase{doc: docArr, expr: twelve + ".extension('u').value", limit: 2, fails: true})
	runGrowthCase(t, growthCase{doc: docArr, expr: twelve + ".getExtensionValue('u')", limit: 2, fails: true})
	runGrowthCase(t, growthCase{doc: docArr, expr: twelve + ".getExtensionValue('u')", limit: 96, want: 96})
}

// .value da un valor de System además del elemento: un caso conocido en que
// la cuenta pasa los nodos sin repetir ningún nodo (plan 030 §10). Cuatro given
// son 4 elementos de la entrada, y name.given.value 4 valores más: 8 contra
// raíz 1 + resourceType 1 + name 1 + 4 given = 7 nodos.
func TestKnownErrorSystemValuesBesideTheirElements(t *testing.T) {
	const doc = `{"resourceType":"Patient","name":[{"given":["a","b","c","d"]}]}`
	if got := growthNodes(t, doc); got != 7 {
		t.Fatalf("nodes = %d, want 7", got)
	}
	runGrowthCase(t, growthCase{doc: doc, expr: "name.given.combine(name.given)", limit: 2, want: 8, fails: true})
	runGrowthCase(t, growthCase{doc: doc, expr: "name.given.combine(name.given.value)", limit: 2, fails: true})
	runGrowthCase(t, growthCase{doc: doc, expr: "name.given.combine(name.given.value)", limit: 8, want: 8})
	// con tres, 6 contra 6 nodos: responde
	runGrowthCase(t, growthCase{doc: `{"resourceType":"Patient","name":[{"given":["a","b","c"]}]}`,
		expr: "name.given.combine(name.given.value)", limit: 2, want: 6})
}

// descendants() y combine() revisan antes de construir: con el error ya dado,
// no se reservó lo que construir todo habría ocupado (plan 030, Mutations:
// "check after building"). Cada Value son 16 bytes.
func TestDescendantsAndCombineErrBeforeBuilding(t *testing.T) {
	measure := func(doc, text string, limit int) (uint64, error) {
		expr := fhirpath.MustCompile(text)
		root, err := fhirpath.NewDocument([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		run := func() error {
			_, evalErr := root.EvaluateWithOptions(expr, fhirpath.WithMaxCollectionSize(limit))
			return evalErr
		}
		_ = run() // calienta lo que el documento guarda
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		err = run()
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc, err
	}
	ints := func(n int) string {
		var b strings.Builder
		b.WriteString("[")
		for i := range n {
			if i > 0 {
				b.WriteString(",")
			}
			fmt.Fprint(&b, i)
		}
		return b.String() + "]"
	}

	// n copias de la raíz, cada una con 2n descendientes: n*2n = 2e6 elementos
	// (32 MB) contra unos 2n+2 nodos. Con el piso inside the walk, un par de
	// copias bastan para el error.
	const n = 1000
	doc := `{"resourceType":"Basic","x":` + ints(n) + `,"a":` + ints(n) + `}`
	got, err := measure(doc, "x.select(%resource).descendants()", n)
	if err == nil {
		t.Fatal("descendants(): expected the collection size error")
	}
	if ceiling := uint64(n) * uint64(2*n) * 16 / 4; got > ceiling {
		t.Errorf("descendants() allocated %d bytes before erring, ceiling %d", got, ceiling)
	}

	// x.combine(x): 2*m elementos contra m+2 nodos. El techo es lo que cuestan
	// los dos operandos (se mide x solo, que los construye) más una cuarta parte
	// del resultado que construir daría.
	const m = 100000
	big := `{"resourceType":"Basic","x":` + ints(m) + `}`
	operand, err := measure(big, "x", 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err = measure(big, "x.combine(x)", 2)
	if err == nil {
		t.Fatal("combine(): expected the collection size error")
	}
	if ceiling := 2*operand + uint64(2*m)*16/4; got > ceiling {
		t.Errorf("combine() allocated %d bytes before erring, ceiling %d (an operand is %d)", got, ceiling, operand)
	}
}

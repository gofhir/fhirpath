package fhirpath

import (
	"errors"
	"fmt"
	"html"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/funcs"
	"github.com/gofhir/fhirpath/parser/grammar"
	"github.com/gofhir/fhirpath/types"
)

const (
	nestingError = "expression nests more than 256 levels deep"
	depthError   = "expression is more than 10000 levels deep"
)

// nest escribe open n veces, luego inner y luego closing n veces.
func nest(open, inner, closing string, n int) string {
	return strings.Repeat(open, n) + inner + strings.Repeat(closing, n)
}

// limitsModel es lo justo de Patient para analizar, y cuenta lo que se le
// pregunta. choice es el único elemento de elección que tiene Patient.
type limitsModel struct {
	choice  string
	typeOf  map[string]int
	choices map[string]int
}

func newLimitsModel() *limitsModel {
	return &limitsModel{typeOf: map[string]int{}, choices: map[string]int{}}
}

func (m *limitsModel) TypeOf(path string) string {
	m.typeOf[path]++
	switch path {
	case "Patient.id", "HumanName.id", "HumanName.given", "HumanName.family":
		return "string"
	case "Patient.active":
		return "boolean"
	case "Patient.name":
		return "HumanName"
	}
	return ""
}

func (m *limitsModel) ChoiceTypes(path string) []string {
	m.choices[path]++
	if m.choice != "" && path == "Patient."+m.choice {
		return []string{"Quantity"}
	}
	return nil
}

func (*limitsModel) ReferenceTargets(string) []string    { return nil }
func (*limitsModel) ParentType(string) string            { return "" }
func (*limitsModel) IsSubtype(child, parent string) bool { return child == parent }
func (*limitsModel) ResolvePath(path string) string      { return path }
func (*limitsModel) IsResource(name string) bool         { return name == "Patient" }

// checkValue compila y evalúa una expresión y compara lo que da.
func checkValue(t *testing.T, name, expr, resource, want string) {
	t.Helper()
	compiled, err := Compile(expr)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	result, err := compiled.Evaluate([]byte(resource))
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	if got := result.String(); got != want {
		t.Errorf("%s = %s, want %s", name, got, want)
	}
}

// checkError compila una expresión que debe fallar con un error que empiece
// por want.
func checkError(t *testing.T, name, expr, want string) {
	t.Helper()
	_, err := Compile(expr)
	if err == nil {
		t.Errorf("%s compiled, want %q", name, want)
		return
	}
	if !strings.HasPrefix(err.Error(), want) {
		t.Errorf("%s: %.200s, want %q", name, err, want)
	}
}

func TestNestingAtAndPastTheLimit(t *testing.T) {
	signs := func(n int) string { return strings.Repeat("-", n) + "1" }
	// 101 signos son una racha de 100, que acompaña a los paréntesis que siguen
	mixed := func(brackets int) string {
		return strings.Repeat("-", 101) + nest("(", "1", ")", brackets)
	}
	for _, tt := range []struct {
		name, last, past, want string
	}{
		{"parentheses", nest("(", "1", ")", 256), nest("(", "1", ")", 257), "[1]"},
		{"indexers", nest("0[", "0", "]", 256), nest("0[", "0", "]", 257), "[0]"},
		{"calls", nest("iif(true, ", "1", ")", 256), nest("iif(true, ", "1", ")", 257), "[1]"},
		// n signos son una racha de n-1, y un número impar de ellos niega
		{"signs", signs(257), signs(258), "[-1]"},
		{"signs and parentheses", mixed(156), mixed(157), "[-1]"},
		// 85 veces tres niveles, y uno o dos alrededor
		{"every bracket", "(" + nest("iif(true, (0[", "0", "]))", 85) + ")",
			"((" + nest("iif(true, (0[", "0", "]))", 85) + "))", "[0]"},
	} {
		checkValue(t, tt.name, tt.last, `{}`, tt.want)
		checkError(t, tt.name+" past the limit", tt.past, nestingError)
	}

	for _, tt := range []struct{ name, last, past string }{
		{"open parentheses", strings.Repeat("(", 256), strings.Repeat("(", 257)},
		{"open indexers", strings.Repeat("a[", 256), strings.Repeat("a[", 257)},
		{"open calls", strings.Repeat("iif(", 256), strings.Repeat("iif(", 257)},
		{"signs of nothing", strings.Repeat("-", 257), strings.Repeat("-", 258)},
		// la gramática no anida { en ninguna parte
		{"braces", strings.Repeat("{", 256), strings.Repeat("{", 257)},
	} {
		checkError(t, tt.name, tt.last, "parser errors: ")
		checkError(t, tt.name+" past the limit", tt.past, nestingError)
	}
}

func TestNestingCount(t *testing.T) {
	for _, tt := range []struct {
		expr string
		want int
	}{
		{"1", 0},
		{"1--2", 1},
		{"a.in-1", 0},
		{"a in -1", 0},
		{"1 - (-2)", 1},
		{"- - 1", 1},
		{"- /* - */ - // -\n - 1", 2},
		{"iif(1--2 = 3, (1))", 2},
		{"-(1+-2)+3", 2},
		{"'(((' & '--'", 0},
		{"1 /* ((( */ // (((", 0},
		{"`(((`.`--`", 0},
		{"(1) | (2) | (3)", 1},
		{")(", 1},
		// una racha acompaña a lo que se abre después, hasta que cierra su nivel
		{"--1 + ((1))", 3},
		{"(--1) + ((1))", 2},
		{"--(((1)))", 4},
		// lo que cierra devuelve la racha que llevaba
		{"--(1) + (1) + (1)", 2},
		// un token largo termina la racha, como uno corto
		{"1 - 10 - 10 - 1", 0},
		{"-(-(1))", 2},
		// y una coma la termina
		{"f(--1, ((1)))", 3},
		{"f(--1, 1)", 2},
	} {
		stream := antlr.NewCommonTokenStream(grammar.NewfhirpathLexer(antlr.NewInputStream(tt.expr)), antlr.TokenDefaultChannel)
		stream.Fill()
		if got := nesting(stream.GetAllTokens()); got != tt.want {
			t.Errorf("nesting of %q = %d, want %d", tt.expr, got, tt.want)
		}
	}
}

// El camino más largo del árbol de una cadena de k eslabones es la raíz, los k
// nodos de los eslabones y los del primer operando hasta su token: en 1+1+…,
// el término, el literal, el número y el token, k+5 nodos. 0[0]… y
// true.$this.$this… también son k+5, y a.a…, con su identificador, k+6.
var chains = []struct {
	name, first, link string
	links             int // los de un árbol de exactamente 10000 nodos
}{
	{"additions", "1", "+1", 9995},
	{"unions", "1", "|1", 9995},
	{"indexers", "0", "[0]", 9995},
	{"this", "true", ".$this", 9995},
	{"path", "a", ".a", 9994},
}

func TestDepthAtAndPastTheLimit(t *testing.T) {
	values := map[string]string{
		"additions": "[9996]", "unions": "[1]", "indexers": "[0]",
		"this": "[true]", "path": "[]",
	}
	for _, c := range chains {
		checkValue(t, c.name, c.first+strings.Repeat(c.link, c.links), `{}`, values[c.name])

		compiled, err := Compile(c.first + strings.Repeat(c.link, c.links))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		err = compiled.Analyze(newLimitsModel(), "Patient")
		var fault *AnalysisError
		switch {
		case c.name == "path":
			// el modelo describe Patient, que no tiene un elemento a
			if !errors.As(err, &fault) || fault.Reason != "Patient has no element a" {
				t.Errorf("%s: analysis %.200v", c.name, err)
			}
		case err != nil:
			t.Errorf("%s: analysis %.200v", c.name, err)
		}

		checkError(t, c.name+" past the limit", c.first+strings.Repeat(c.link, c.links+1), depthError)
	}
}

// inSmallStack corre el test en un proceso propio, con la pila limitada a
// 32 MB. Dice si este es ese proceso.
func inSmallStack(t *testing.T) bool {
	t.Helper()
	const variable = "FHIRPATH_SMALL_STACK"
	if os.Getenv(variable) == t.Name() {
		debug.SetMaxStack(32 << 20)
		return true
	}
	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1")
	command.Env = append(os.Environ(), variable+"="+t.Name())
	if output, err := command.CombinedOutput(); err != nil {
		t.Errorf("%v\n%.2000s", err, output)
	}
	return false
}

func TestVeryLongChainsInASmallStack(t *testing.T) {
	if !inSmallStack(t) {
		return
	}
	for _, c := range chains {
		checkError(t, c.name, c.first+strings.Repeat(c.link, 100000), depthError)
	}
}

func TestParsingStopsAtTheFirstSyntaxError(t *testing.T) {
	if !inSmallStack(t) {
		return
	}
	_, err := Compile(strings.Repeat("1 + ( ] ", 20000))
	if err == nil || !strings.HasPrefix(err.Error(), "parser errors: [line 1:6 ") {
		t.Fatalf("got %.200v, want the error at the first ]", err)
	}
	if n := strings.Count(err.Error(), "line "); n != 1 {
		t.Errorf("%d errors, want the first alone", n)
	}
}

// charsRead cuenta lo que se lee de un texto.
type charsRead struct {
	*antlr.InputStream
	read int
}

func (c *charsRead) Consume() {
	c.read++
	c.InputStream.Consume()
}

func TestACommentThatIsNotClosed(t *testing.T) {
	for expr, want := range map[string]string{
		"/*":              "lexer errors: [line 1:0 comment is not closed]",
		"1 /* 2 /* 3":     "lexer errors: [line 1:2 comment is not closed]",
		"1 /* */ + /* */": "parser errors: ",
		"1 +\n /* (((":    "lexer errors: [line 2:1 comment is not closed]",
		"1 / * 2":         "parser errors: ",
		"1 /*/ 2":         "lexer errors: [line 1:2 comment is not closed]",
	} {
		checkError(t, expr, expr, want)
	}
	checkValue(t, "closed comments", "1 /* /* */ + /***/ 4 / 2 // /*", `{}`, "[3]")
	checkValue(t, "a comment in a string", "'/* ' & '/*'", `{}`, "[/* /*]")

	input := &charsRead{InputStream: antlr.NewInputStream(strings.Repeat("/* ", 1000))}
	lexer := grammar.NewfhirpathLexer(input)
	lexer.RemoveErrorListeners()
	stream := antlr.NewCommonTokenStream(&closedComments{lexer, &errorListener{}}, antlr.TokenDefaultChannel)
	stream.Fill()
	if limit := 2 * input.Size(); input.read > limit {
		t.Errorf("read %d characters of %d, want at most %d", input.read, input.Size(), limit)
	}
}

// cost es lo que asigna f con sus cachés ya cargadas: la menor de tres
// medidas, porque el contador es de todo el proceso.
func cost(f func()) (bytes, count uint64) {
	f()
	bytes, count = math.MaxUint64, math.MaxUint64
	for range 3 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		f()
		runtime.ReadMemStats(&after)
		bytes = min(bytes, after.TotalAlloc-before.TotalAlloc)
		count = min(count, after.Mallocs-before.Mallocs)
	}
	return bytes, count
}

// checkGrowth exige que una fase asigne, al doble de tamaño, a lo más el triple.
func checkGrowth(t *testing.T, name string, small, large int, phase func(n int) func()) {
	t.Helper()
	smallBytes, smallCount := cost(phase(small))
	largeBytes, largeCount := cost(phase(large))
	// Holgura para lo que el runtime asigna por su cuenta entre las lecturas:
	// una fase puede no asignar nada
	if largeBytes > 3*smallBytes+4096 || largeCount > 3*smallCount+32 {
		t.Fatalf("%s: %d bytes in %d allocations at %d, %d in %d at %d",
			name, smallBytes, smallCount, small, largeBytes, largeCount, large)
	}
}

func mustParse(t *testing.T, expr string) *grammar.EntireExpressionContext {
	t.Helper()
	tree, err := parse(expr, antlr.PredictionModeSLL)
	if err != nil {
		t.Fatalf("%.100s: %v", expr, err)
	}
	return tree
}

// phases mide por separado el análisis sintáctico, Compile y Analyze.
func phases(t *testing.T, name string, small, large int, shape func(n int) string) {
	t.Helper()
	checkGrowth(t, name+", parsing", small, large, func(n int) func() {
		expr := shape(n)
		return func() { mustParse(t, expr) }
	})
	checkGrowth(t, name+", compiling", small, large, func(n int) func() {
		tree := mustParse(t, shape(n))
		return func() { eval.Compile(tree) }
	})
	checkGrowth(t, name+", analyzing", small, large, func(n int) func() {
		expr := MustCompile(shape(n))
		model := newLimitsModel()
		return func() { _ = expr.Analyze(model, "Patient") }
	})
}

func TestNestedCostGrowsWithTheText(t *testing.T) {
	shapes := []struct {
		name  string
		shape func(n int) string
	}{
		{"sort", func(n int) string { return nest("$this.sort(", "1", ")", n) }},
		{"where", func(n int) string { return nest("$this.where(", "true", ")", n) }},
		{"iif", func(n int) string { return nest("iif(", "1", ")", n) }},
		{"iif criteria", func(n int) string { return nest("iif(", "true", ", true, false)", n) }},
		{"signs", func(n int) string { return strings.Repeat("-", n) + "1" }},
		{"additions", func(n int) string { return "1" + strings.Repeat("+1", n) }},
	}
	for _, s := range shapes {
		phases(t, s.name, 10, 20, s.shape)
		phases(t, s.name, 100, 200, s.shape)
	}

	for _, open := range []string{"(", "iif(", "a["} {
		for _, n := range []int{10, 100} {
			checkGrowth(t, "unclosed "+open, n, 2*n, func(n int) func() {
				expr := strings.Repeat(open, n)
				return func() { _, _ = Compile(expr) }
			})
		}
	}
}

// echoTypeName es una función que recibe un tipo; al registrarse aquí solo se
// conoce cuando corre una expresión que la llama.
const echoTypeName = "limitsEchoTypeName"

func registerEchoTypeName(name string) {
	funcs.Register(eval.FuncDef{
		Name: name, MinArgs: 1, MaxArgs: 1, TypeArgs: []int{0},
		Fn: func(_ *eval.Context, _ types.Collection, args []interface{}) (types.Collection, error) {
			return args[0].(types.Collection), nil
		},
	})
}

func TestLongTypeNameCostGrowsWithIt(t *testing.T) {
	name := func(n int) string { return "a" + strings.Repeat(".a", n-1) }
	for _, operator := range []string{"is", "as"} {
		phases(t, operator, 5000, 10000, func(n int) string { return "1 " + operator + " " + name(n) })
	}
	// Un argumento es un árbol tan profundo como largo: 10000 nombres pasan el
	// límite de profundidad
	phases(t, "ofType", 4500, 9000, func(n int) string { return "$this.ofType(" + name(n) + ")" })

	registerEchoTypeName(echoTypeName)
	checkGrowth(t, "a registered function's type, evaluating", 4500, 9000, func(n int) func() {
		expr := MustCompile(echoTypeName + "(" + name(n) + ")")
		return func() {
			if _, err := expr.Evaluate([]byte(`{}`)); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// El texto de un argumento se lee solo en las funciones que reciben un tipo.
func TestNoTypeNameReadForOtherFunctions(t *testing.T) {
	const length = 100000
	tree := mustParse(t, nest("f(", "'"+strings.Repeat("s", length)+"'", ")", 100))
	bytes, _ := cost(func() { eval.Compile(tree) })
	if bytes > 10*length {
		t.Errorf("compiling allocated %d bytes for a string of %d", bytes, length)
	}

	checkValue(t, "is reads it", "1 is System.Integer", `{}`, "[true]")
	checkValue(t, "as reads it", "1 as System.Integer", `{}`, "[1]")
}

func TestAnalyzeAsksOncePerCriterion(t *testing.T) {
	model := newLimitsModel()
	expr := MustCompile(nest("iif(", "active", ", true, false)", 10))
	if err := expr.Analyze(model, "Patient"); err != nil {
		t.Fatal(err)
	}
	if got := model.typeOf["Patient.active"]; got != 1 {
		t.Errorf("Patient.active asked %d times, want 1", got)
	}
}

func TestAnalyzeLooksForAChoiceElementInTheStartOfAName(t *testing.T) {
	// Una pregunta por mayúscula en los primeros 256 bytes y una más por el
	// nombre entero como elemento
	model := newLimitsModel()
	expr := MustCompile("a" + strings.Repeat("B", 100000))
	if err := expr.Analyze(model, "Patient"); err == nil {
		t.Error("want the missing element")
	}
	asked := 0
	for _, n := range model.choices {
		asked += n
	}
	if asked != 256+1 {
		t.Errorf("%d questions about choice elements, want 257", asked)
	}

	// 𝐚 ocupa cuatro bytes: 64 son 256, y 65 se pasan
	for _, tt := range []struct {
		letter string
		length int
		found  bool
	}{
		{"x", 63, true}, {"x", 64, true}, {"x", 65, true},
		{"𝐚", 63, true}, {"𝐚", 64, true}, {"𝐚", 65, false},
	} {
		model := newLimitsModel()
		model.choice = strings.Repeat(tt.letter, tt.length)
		err := MustCompile("`"+model.choice+"Quantity`").Analyze(model, "Patient")
		want := "Patient has no element " + model.choice + "Quantity"
		if tt.found {
			want = fmt.Sprintf("Patient.%sQuantity names a choice element by its type suffix; write %s.ofType(...) instead",
				model.choice, model.choice)
		}
		var fault *AnalysisError
		if !errors.As(err, &fault) || fault.Reason != want {
			t.Errorf("%d times %s: %v, want %q", tt.length, tt.letter, err, want)
		}
	}
}

// Sin identificadores delimitados, el nombre es el texto.
func TestQualifiedNameIsWhatGetTextGives(t *testing.T) {
	files, err := filepath.Glob("conformance/testdata/*/*.xml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files: %v", err)
	}
	var check func(expr string, tree antlr.Tree)
	check = func(expr string, tree antlr.Tree) {
		want := tree.(antlr.ParseTree).GetText()
		if got := eval.QualifiedName(tree); got != want && !strings.Contains(want, "`") {
			t.Errorf("%q: %q, want %q", expr, got, want)
		}
		for _, child := range tree.GetChildren() {
			check(expr, child)
		}
	}
	count := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range expressionElement.FindAllSubmatch(data, -1) {
			expr := html.UnescapeString(string(m[1]))
			if tree, err := parse(expr, antlr.PredictionModeLL); err == nil {
				check(expr, tree)
				count++
			}
		}
	}
	if count < 3000 {
		t.Errorf("read %d expressions, want the suites' and spec cases' several thousand", count)
	}
}

// lateNames da un nombre nuevo a cada corrida: el registro es global.
var lateNames atomic.Int64

func TestTypeNamesStayAsWritten(t *testing.T) {
	const patient = `{"resourceType": "Patient"}`
	checkValue(t, "ofType", "ofType(FHIR.Patient).resourceType", patient, "[Patient]")

	// Se registra después de compilar: que su argumento es un tipo se sabe
	// solo cuando corre
	name := fmt.Sprintf("limitsLateTypeName%d", lateNames.Add(1))
	expr := MustCompile(name + "(FHIR.`Patient`)")
	if _, err := expr.Evaluate([]byte(patient)); err == nil {
		t.Fatalf("%s is registered already", name)
	}
	registerEchoTypeName(name)
	result, err := expr.Evaluate([]byte(patient))
	if err != nil {
		t.Fatal(err)
	}
	if got := result.String(); got != "[FHIR.Patient]" {
		t.Errorf("got %s, want [FHIR.Patient]", got)
	}
}

func TestSortDirectionAndNesting(t *testing.T) {
	const patient = `{"resourceType": "Patient", "name": [
		{"family": "B", "given": ["x"]},
		{"family": "A", "given": ["a"]},
		{"family": "A", "given": ["b"]}]}`
	checkValue(t, "ascending then descending", "name.sort(family, -given).given", patient, "[b, a, x]")
	checkValue(t, "descending then ascending", "name.sort(-family, given).given", patient, "[x, a, b]")
	checkValue(t, "nested", "(3 | 1 | 2).sort($this.sort($this))", patient, "[1, 2, 3]")
	checkValue(t, "nested descending", "(3 | 1 | 2).sort(-$this.sort(-$this))", patient, "[3, 2, 1]")
}

func TestAnalyzeIifCriterion(t *testing.T) {
	for _, tt := range []struct{ expr, reason string }{
		{"iif(nope, 1, 2)", "Patient has no element nope"},
		{"iif(1 | 2, 1, 2)", "the criterion of iif() must be a Boolean, and a union of 2 values is not a singleton"},
		{"iif('s', 1, 2)", `the criterion of iif() must be a Boolean, and "'s'" is a String`},
		{"name.iif(given.exists(), nope)", "HumanName has no element nope"},
		{"iif(name.given.exists(), active, nope)", "Patient has no element nope"},
		{"iif(name.exists(), name.given) | nope", "Patient has no element nope"},
	} {
		err := MustCompile(tt.expr).Analyze(newLimitsModel(), "Patient")
		var fault *AnalysisError
		if !errors.As(err, &fault) || fault.Reason != tt.reason {
			t.Errorf("%s: %v, want %q", tt.expr, err, tt.reason)
		}
	}
}

func TestLimitsAtEveryEntryPoint(t *testing.T) {
	for _, tt := range []struct{ expr, want string }{
		{nest("(", "1", ")", 257), nestingError},
		{"1" + strings.Repeat("+1", 9996), depthError},
	} {
		checkError(t, "Compile", tt.expr, tt.want)
		func() {
			defer func() {
				if err, ok := recover().(error); !ok || err.Error() != tt.want {
					t.Errorf("MustCompile panicked with %v, want %q", err, tt.want)
				}
			}()
			MustCompile(tt.expr)
		}()
		if _, err := Evaluate([]byte(`{}`), tt.expr); err == nil || err.Error() != tt.want {
			t.Errorf("Evaluate: %v, want %q", err, tt.want)
		}
		if _, err := EvaluateCached([]byte(`{}`), tt.expr); err == nil || err.Error() != tt.want {
			t.Errorf("EvaluateCached: %v, want %q", err, tt.want)
		}
		cache := NewExpressionCache(10)
		if _, err := cache.Get(tt.expr); err == nil || cache.Size() != 0 {
			t.Errorf("the cache answered %v and holds %d", err, cache.Size())
		}
	}

	// Los errores del lexer van antes que el del límite
	checkError(t, "a lexer error", strings.Repeat("(", 300)+"#", "lexer errors: ")
}

func FuzzNestingAndDepth(f *testing.F) {
	for _, n := range []int{3, 300} {
		for _, seed := range []string{
			nest("$this.sort(", "1", ")", n),
			nest("iif(", "1", ")", n),
			nest("iif(", "true", ", true, false)", n),
			nest("(", "1", ")", n),
			strings.Repeat("(", n),
			strings.Repeat("iif(", n),
			strings.Repeat("a[", n),
			strings.Repeat("-", n) + "1",
			"1" + strings.Repeat("+1", n),
			strings.Repeat("1 + ( ] ", n),
			strings.Repeat("/* ", n),
			"1 is a" + strings.Repeat(".a", n),
			"a" + strings.Repeat("B", n),
		} {
			f.Add(seed)
		}
	}
	f.Fuzz(func(t *testing.T, expr string) {
		defer debug.SetMaxStack(debug.SetMaxStack(32 << 20))
		compiled, err := Compile(expr)
		if err != nil {
			return
		}
		_, _ = compiled.Evaluate([]byte(`{}`))
		_ = compiled.Analyze(newLimitsModel(), "Patient")
	})
}

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/types"
)

// Plan 030 (docs/plans/030-collection-size-limit.md), criterio de salida: el
// límite de colecciones, en su valor por defecto, no cambia ninguna respuesta
// sobre los recursos oficiales de más de 10.000 nodos (los únicos que pueden
// llegar al piso).
//
// Cada recurso se camina como lo hace go-validator: cada elemento es la raíz
// de sus invariantes (las del StructureDefinition del recurso, y ele-1 en todo
// elemento), con %resource y %rootResource como variables; los recursos
// anidados (entradas de un Bundle, contained) se evalúan por su cuenta, con
// %resource ellos mismos y %rootResource el recurso que los contiene. Se usa el
// modelo de la versión y el límite por defecto (10.000).
//
// Se salta con -short. Variables de entorno:
//
//	FHIRPATH_GROWTH_OUT=archivo   escribe lo que respondió cada evaluación
//	FHIRPATH_GROWTH_BASE=archivo  compara contra lo que escribió otra revisión
//	FHIRPATH_GROWTH_FILES=regexp  limita los recursos a los que coinciden
//	FHIRPATH_GROWTH_VERSIONS=r4,r5  limita a esas de FHIR
//
// Para compararlo con main: make corpus-growth (scripts/corpus-growth.sh), que
// corre este mismo archivo en un worktree de BASE y lee esta revisión contra él.
//
// El test solo usa lo que main ya tiene, de modo que corre igual en las dos.

const (
	growthMinNodes   = 10000
	growthDefault    = 10000
	growthMinBytes   = growthMinNodes * 2 // cada nodo ocupa al menos dos bytes
	growthEle1       = "hasValue() or (children().count() > id.count())"
	growthEle1Key    = "ele-1"
	growthSizeErrMsg = "exceeds maximum allowed"
)

type growthConstraint struct{ key, expr string }

// growthSnapshot es lo que el recorrido necesita del snapshot de un recurso.
type growthSnapshot struct {
	constraints map[string][]growthConstraint // por ruta sin [x]
	kids        map[string]map[string]bool    // ruta -> nombres de sus hijos
	choice      map[string]bool               // rutas de elementos de elección
	ref         map[string]string             // ruta -> ruta a la que remite contentReference
}

func loadGrowthSnapshots(t *testing.T, coreDir string) map[string]*growthSnapshot {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(coreDir, "StructureDefinition-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	snaps := map[string]*growthSnapshot{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var sd struct {
			Kind       string `json:"kind"`
			Type       string `json:"type"`
			Derivation string `json:"derivation"`
			Snapshot   struct {
				Element []struct {
					Path             string `json:"path"`
					ContentReference string `json:"contentReference"`
					Type             []struct {
						Code string `json:"code"`
					} `json:"type"`
					Constraint []struct {
						Key        string `json:"key"`
						Expression string `json:"expression"`
					} `json:"constraint"`
				} `json:"element"`
			} `json:"snapshot"`
		}
		if json.Unmarshal(data, &sd) != nil || sd.Kind != "resource" || sd.Derivation != "specialization" {
			continue
		}
		snap := &growthSnapshot{
			constraints: map[string][]growthConstraint{},
			kids:        map[string]map[string]bool{},
			choice:      map[string]bool{},
			ref:         map[string]string{},
		}
		for _, e := range sd.Snapshot.Element {
			path := strings.TrimSuffix(e.Path, "[x]")
			if strings.HasSuffix(e.Path, "[x]") {
				snap.choice[path] = true
			}
			if e.ContentReference != "" {
				snap.ref[path] = strings.TrimPrefix(e.ContentReference, "#")
			}
			if i := strings.LastIndex(path, "."); i > 0 {
				if snap.kids[path[:i]] == nil {
					snap.kids[path[:i]] = map[string]bool{}
				}
				snap.kids[path[:i]][path[i+1:]] = true
			}
			for _, c := range e.Constraint {
				if c.Expression != "" && c.Key != growthEle1Key {
					snap.constraints[path] = append(snap.constraints[path], growthConstraint{c.Key, c.Expression})
				}
			}
		}
		snaps[sd.Type] = snap
	}
	return snaps
}

// growthNodeCount cuenta los valores JSON que no son arreglos, la raíz
// incluida y resourceType excluido: los nodos del plan 030.
func growthNodeCount(v any) int {
	switch x := v.(type) {
	case map[string]any:
		n := 1
		for k, c := range x {
			if k != "resourceType" {
				n += growthNodeCount(c)
			}
		}
		return n
	case []any:
		n := 0
		for _, c := range x {
			n += growthNodeCount(c)
		}
		return n
	}
	return 1
}

// largeResources lista, ordenados, los archivos de las carpetas con más de
// growthMinNodes nodos.
func largeResources(t *testing.T, dirs ...string) []string {
	t.Helper()
	var found []string
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			info, err := os.Stat(file)
			if err != nil || info.Size() < growthMinBytes {
				continue
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var v map[string]any
			if json.Unmarshal(data, &v) != nil || v["resourceType"] == nil {
				continue
			}
			if growthNodeCount(v) > growthMinNodes {
				found = append(found, file)
			}
		}
	}
	sort.Strings(found)
	return found
}

type growthEnv struct {
	resource, root types.Collection // %resource y %rootResource
}

type growthRun struct {
	t        *testing.T
	model    fhirpath.Model
	snaps    map[string]*growthSnapshot
	compiled map[string]*fhirpath.Expression
	file     string
	out      *bufio.Writer
	base     *bufio.Scanner

	resources, elements, evaluations, baseDifferences int
	sizeErrors                                        []string // errores de tamaño, sus evaluaciones y lo que daría sin límite
}

func (r *growthRun) compile(text string) *fhirpath.Expression {
	expr, seen := r.compiled[text]
	if !seen {
		var err error
		if expr, err = fhirpath.Compile(text); err != nil {
			expr = nil
		}
		r.compiled[text] = expr
	}
	return expr
}

// typeOf es el tipo que el modelo da a una ruta, como go-validator: un recurso
// o un tipo por su nombre, un elemento por su ruta.
func (r *growthRun) typeOf(defPath string) string {
	if defPath == "" {
		return ""
	}
	if t := r.model.TypeOf(defPath); t != "" {
		return t
	}
	if registry, ok := r.model.(fhirpath.TypeRegistry); ok && registry.HasType(defPath) {
		return defPath
	}
	return ""
}

// resource camina un recurso, que es el del archivo o uno anidado en el que
// contiene.
func (r *growthRun) resource(raw json.RawMessage, pointer string, container types.Collection) {
	var head struct {
		ResourceType string `json:"resourceType"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return
	}
	col, err := types.JSONToCollection(raw)
	if err != nil {
		return
	}
	env := growthEnv{resource: col, root: col}
	if container != nil {
		env.root = container
	}
	r.resources++
	r.element(raw, head.ResourceType, head.ResourceType, pointer, env, true)
}

// element evalúa lo que se aplica a un elemento y camina sus hijos. defPath es
// la ruta con la que se tipa (la de la instancia en una elección) y defKey la
// del snapshot del recurso, "" dentro de un tipo de dato.
func (r *growthRun) element(raw json.RawMessage, defPath, defKey, pointer string, env growthEnv, isRoot bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return
	}
	switch trimmed[0] {
	case '[':
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return
		}
		for i, item := range items {
			r.element(item, defPath, defKey, fmt.Sprintf("%s/%d", pointer, i), env, false)
		}
		return
	case '{':
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil {
			return
		}
		if _, nested := fields["resourceType"]; nested && !isRoot {
			r.resource(raw, pointer, env.resource)
			return
		}
		r.evaluate(raw, defPath, defKey, pointer, env)
		keys := make([]string, 0, len(fields))
		for k := range fields {
			if k != "resourceType" {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			childPath, childKey := r.child(defPath, defKey, k)
			r.element(fields[k], childPath, childKey, pointer+"/"+k, env, false)
		}
	default:
		r.evaluate(raw, defPath, defKey, pointer, env)
	}
}

// child resuelve la ruta de un campo: la de la instancia (valueQuantity) y la
// del snapshot (Observation.value), o la del tipo de dato.
func (r *growthRun) child(defPath, defKey, name string) (path, key string) {
	element := strings.TrimPrefix(name, "_")
	if snap := r.snaps[strings.SplitN(defKey, ".", 2)[0]]; snap != nil && defKey != "" {
		kids := snap.kids[defKey]
		base := ""
		switch {
		case kids[element]:
			base = element
		default:
			for i := 1; i < len(element); i++ {
				if element[i] >= 'A' && element[i] <= 'Z' && kids[element[:i]] && snap.choice[defKey+"."+element[:i]] {
					base = element[:i]
					break
				}
			}
		}
		if base != "" {
			key = defKey + "." + base
			path = defKey + "." + element
			if target, ok := snap.ref[key]; ok {
				key, path = target, target
			}
			return path, key
		}
	}
	// Dentro de un tipo de dato: la ruta del tipo
	if t := r.typeOf(defPath); t != "" {
		if p := t + "." + element; r.typeOf(p) != "" {
			return p, ""
		}
	}
	return "", ""
}

// evaluate evalúa en un elemento sus invariantes, como lo hace un validador.
func (r *growthRun) evaluate(raw json.RawMessage, defPath, defKey, pointer string, env growthEnv) {
	r.elements++
	constraints := []growthConstraint{{growthEle1Key, growthEle1}}
	if defKey != "" {
		if snap := r.snaps[strings.SplitN(defKey, ".", 2)[0]]; snap != nil {
			constraints = append(constraints, snap.constraints[defKey]...)
		}
	}
	focus, err := types.JSONToCollectionWithType(raw, r.typeOf(defPath))
	if err != nil {
		return
	}
	for _, c := range constraints {
		r.one(focus, defPath, pointer, c, env)
	}
}

func (r *growthRun) one(focus types.Collection, defPath, pointer string, c growthConstraint, env growthEnv) {
	line := "compile-error"
	expr := r.compile(c.expr)
	if expr != nil {
		run := func(limit int) (fhirpath.Collection, error) {
			ctx := eval.NewContextForRoot(focus)
			ctx.SetModel(r.model)
			if defPath != "" {
				ctx.SetPath(defPath)
			}
			ctx.SetLimit("maxDepth", 100)
			ctx.SetLimit("maxCollectionSize", limit)
			ctx.SetVariable("resource", env.resource)
			ctx.SetVariable("rootResource", env.root)
			return expr.EvaluateWithContext(ctx)
		}
		started := time.Now()
		got, err := run(growthDefault)
		line = answer(got, err)
		if took := time.Since(started); took > time.Second {
			r.t.Logf("%s %s %s took %s", filepath.Base(r.file), pointer, c.key, took.Round(time.Millisecond))
		}
		if err != nil && strings.Contains(err.Error(), growthSizeErrMsg) {
			free, freeErr := run(0)
			r.sizeErrors = append(r.sizeErrors, fmt.Sprintf("%s %s %s: %v; without a limit %s",
				filepath.Base(r.file), pointer, c.key, err, answerSummary(free, freeErr)))
		}
	}
	r.evaluations++
	r.record(filepath.Base(r.file) + "\t" + pointer + "\t" + c.key + "\t" + hashOf(line))
}

func answerSummary(result fhirpath.Collection, err error) string {
	if err != nil {
		return "error " + err.Error()
	}
	return fmt.Sprintf("%d items", len(result))
}

func hashOf(s string) string {
	h := fnv.New64a()
	_, _ = io.WriteString(h, s)
	return fmt.Sprintf("%016x", h.Sum64())
}

// record escribe lo respondido y, si hay una revisión con la que comparar, lo
// lee de ella en el mismo orden.
func (r *growthRun) record(line string) {
	if r.out != nil {
		if _, err := r.out.WriteString(line + "\n"); err != nil {
			r.t.Fatal(err)
		}
	}
	if r.base != nil {
		if !r.base.Scan() {
			r.baseDifferences++
			if r.baseDifferences <= 20 {
				r.t.Errorf("the base has no line for %s", line)
			}
			return
		}
		if want := r.base.Text(); want != line {
			r.baseDifferences++
			if r.baseDifferences <= 20 {
				r.t.Errorf("answers differ from the base:\n  now  %s\n  base %s", line, want)
			}
		}
	}
}

func TestTheCollectionLimitChangesNoAnswerOverTheLargeOfficialResources(t *testing.T) {
	if testing.Short() {
		t.Skip("walks the official resources with more than 10,000 nodes; run without -short")
	}
	cache := filepath.Join("..", "build", "corpusdiff", "cache")

	var filter *regexp.Regexp
	if text := os.Getenv("FHIRPATH_GROWTH_FILES"); text != "" {
		filter = regexp.MustCompile(text)
	}
	only := map[string]bool{}
	for _, v := range strings.Split(os.Getenv("FHIRPATH_GROWTH_VERSIONS"), ",") {
		if v != "" {
			only[v] = true
		}
	}

	var out *bufio.Writer
	if path := os.Getenv("FHIRPATH_GROWTH_OUT"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		out = bufio.NewWriter(f)
		defer func() {
			if err := out.Flush(); err != nil {
				t.Error(err)
			}
			if err := f.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	var base *bufio.Scanner
	if path := os.Getenv("FHIRPATH_GROWTH_BASE"); path != "" {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		base = bufio.NewScanner(f)
		base.Buffer(make([]byte, 0, 1<<20), 1<<20)
	}

	names := make([]string, 0, len(versions))
	for name := range versions {
		if len(only) == 0 || only[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	var total growthRun
	for _, name := range names {
		version := versions[name]
		coreDir, err := fetch(cache, version.core)
		coreDir = fetchedOrSkip(t, coreDir, err)
		examplesDir, err := fetch(cache, version.examples)
		examplesDir = fetchedOrSkip(t, examplesDir, err)

		started := time.Now()
		files := largeResources(t, examplesDir, coreDir)
		t.Logf("%s: %d resources with more than %d nodes, found in %s", name, len(files), growthMinNodes, time.Since(started).Round(time.Millisecond))

		run := &growthRun{
			t: t, model: version.model(), snaps: loadGrowthSnapshots(t, coreDir),
			compiled: map[string]*fhirpath.Expression{}, out: out, base: base,
		}
		started = time.Now()
		for _, file := range files {
			if filter != nil && !filter.MatchString(filepath.Base(file)) {
				continue
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			run.file = file
			before, fileStarted := run.evaluations, time.Now()
			run.resource(data, "", nil)
			t.Logf("%s: %s, %d bytes, %d evaluations in %s", name, filepath.Base(file), len(data),
				run.evaluations-before, time.Since(fileStarted).Round(time.Millisecond))
		}
		t.Logf("%s: %d resources, %d elements, %d evaluations in %s; %d answers from the size limit",
			name, run.resources, run.elements, run.evaluations, time.Since(started).Round(time.Millisecond), len(run.sizeErrors))
		for _, line := range run.sizeErrors {
			t.Logf("%s: size limit: %s", name, line)
		}
		total.baseDifferences += run.baseDifferences
		total.evaluations += run.evaluations
	}

	if total.evaluations == 0 {
		t.Fatal("nothing was evaluated")
	}
	if base != nil {
		if base.Scan() {
			t.Errorf("the base has more lines than this run: %s", base.Text())
		}
		if total.baseDifferences > 0 {
			t.Errorf("%d answers differ from the base", total.baseDifferences)
		}
	}
}

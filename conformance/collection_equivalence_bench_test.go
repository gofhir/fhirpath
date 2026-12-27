package conformance

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/models/r4/v2"
)

// Plan 045 (T5): el costo de `~` entre colecciones de 2, 100 y 10.000 ítems, en
// los tres caminos: la colección navegada (equivalentIn), el hijo que se repite
// sin modelo y con él. Usa solo la API pública, así que corre igual en main.

// pairingShape escribe los dos arreglos de n ítems.
type pairingShape struct {
	name        string
	left, right func(n int) []string
	want        bool // la respuesta de `~`, hallada a mano
}

func pairingItems(n int, f func(i int) string) []string {
	items := make([]string, n)
	for i := range items {
		items[i] = f(i)
	}
	return items
}

func pairingText(i int) string { return fmt.Sprintf(`"s%06d"`, i) }

func pairingOrdered(n int) []string  { return pairingItems(n, pairingText) }
func pairingRepeated(n int) []string { return pairingItems(n, func(int) string { return `"a"` }) }

var pairingShapes = []pairingShape{
	{"same", pairingOrdered, pairingOrdered, true},
	{"reversed", pairingOrdered, func(n int) []string {
		return pairingItems(n, func(i int) string { return pairingText(n - 1 - i) })
	}, true},
	{"nopairing", pairingOrdered, func(n int) []string {
		items := pairingOrdered(n)
		items[n-1] = `"other"`
		return items
	}, false},
	{"repeated", pairingRepeated, pairingRepeated, true},
	{"repeatednopairing", pairingRepeated, func(n int) []string {
		items := pairingRepeated(n)
		items[n-1] = `"b"`
		return items
	}, false},
	// Cada bloque de dos, con k >= 1: [k, k.4] contra [k.41, (k-1).6]. k
	// equivale a k.41 y a (k-1).6 (0 lugares: k); k.4 solo a k.41 (1 lugar:
	// k.4, y (k-1).6 no es k.4). Ninguno equivale a uno de otro bloque, y
	// ninguno está escrito como otro, así que k toma k.41 primero y k.4
	// necesita un camino en los tres sitios
	{"paths", func(n int) []string {
		return pairingItems(n, func(i int) string {
			k := i/2 + 1
			return []string{fmt.Sprintf("%d", k), fmt.Sprintf("%d.4", k)}[i%2]
		})
	}, func(n int) []string {
		return pairingItems(n, func(i int) string {
			k := i/2 + 1
			return []string{fmt.Sprintf("%d.41", k), fmt.Sprintf("%d.6", k-1)}[i%2]
		})
	}, true},
}

// pairingSites son los tres caminos.
var pairingSites = []struct {
	name, expr string
	model      fhirpath.Model
}{
	{"collection", "Observation.referenceRange[0].low.v ~ Observation.referenceRange[1].low.v", nil},
	{"nested", "Observation.referenceRange[0].low ~ Observation.referenceRange[1].low", nil},
	{"typed", "Observation.referenceRange[0].low ~ Observation.referenceRange[1].low", r4.FHIRPathModel()},
}

// pairingResource escribe los dos arreglos de una forma.
func pairingResource(shape pairingShape, n int) []byte {
	return []byte(`{"resourceType":"Observation","referenceRange":[{"low":{"v":[` +
		strings.Join(shape.left(n), ",") + `]}},{"low":{"v":[` + strings.Join(shape.right(n), ",") + `]}}]}`)
}

// En main, que empareja sin reconsiderar, "paths" responde false (y esta
// comprobación lo detiene): la comparación de §5 del plan 045 se corrió con una
// copia de este archivo en main sin la llamada a checkPairingShape del
// benchmark, que por eso mide ahí una respuesta temprana y distinta.
//
// checkPairingShape exige los n ítems de cada lado y la respuesta esperada:
// un número que no es JSON se perdería y la medición no mediría nada.
func checkPairingShape(tb testing.TB, shape pairingShape, n int, resource []byte, expr string, model fhirpath.Model) {
	tb.Helper()
	if !json.Valid(resource) {
		tb.Fatalf("%s, %d: invalid JSON", shape.name, n)
	}
	for _, check := range []struct{ expr, want string }{
		{"Observation.referenceRange[0].low.v.count()", fmt.Sprintf("[%d]", n)},
		{"Observation.referenceRange[1].low.v.count()", fmt.Sprintf("[%d]", n)},
		{expr, boolWant(shape.want)},
	} {
		got, err := evaluateEquivalence(fhirpath.MustCompile(check.expr), resource, model)
		if err != nil || got.String() != check.want {
			tb.Fatalf("%s, %d: %s = %v (%v), want %s", shape.name, n, check.expr, got, err, check.want)
		}
	}
}

// TestCollectionEquivalenceBenchmarkShapes comprueba las formas que mide el
// benchmark, en los tamaños chicos.
func TestCollectionEquivalenceBenchmarkShapes(t *testing.T) {
	for _, n := range []int{2, 100} {
		for _, shape := range pairingShapes {
			resource := pairingResource(shape, n)
			for _, site := range pairingSites {
				checkPairingShape(t, shape, n, resource, site.expr, site.model)
			}
		}
	}
}

// BenchmarkCollectionEquivalence evalúa `~` sobre los dos arreglos. Los casos
// 10000/paths comparan 50 millones de pares de decimales: de 16 a 41 s y de 9 a
// 24 GB asignados por iteración; se dejan fuera con -bench cuando no se miden.
func BenchmarkCollectionEquivalence(b *testing.B) {
	for _, n := range []int{2, 100, 10_000} {
		for _, shape := range pairingShapes {
			resource := pairingResource(shape, n)
			for _, site := range pairingSites {
				b.Run(fmt.Sprintf("%d/%s/%s", n, shape.name, site.name), func(b *testing.B) {
					expr := fhirpath.MustCompile(site.expr)
					checkPairingShape(b, shape, n, resource, site.expr, site.model)
					b.ReportAllocs()
					for b.Loop() {
						if _, err := evaluateEquivalence(expr, resource, site.model); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		}
	}
}

// cpTelecoms es un Patient con dos entradas de contact de n teléfonos: los mismos, en el
// segundo al revés y en mayúsculas, así que ninguno está escrito igual y el
// emparejamiento compara n(n+1)/2 pares.
func cpTelecoms(n int) string {
	first := repeatJoin(n, false, func(i int) string { return fmt.Sprintf(`{"system":"phone","value":"ab%03d"}`, i) })
	second := repeatJoin(n, true, func(i int) string { return fmt.Sprintf(`{"system":"phone","value":"AB%03d"}`, i) })
	return `{"resourceType":"Patient","contact":[{"telecom":[` + first + `]},{"telecom":[` + second + `]}]}`
}

// BenchmarkCollectionEquivalenceOfContacts evalúa dos entradas de contact de cien
// teléfonos, escritos distinto y al revés (ver cpTelecoms).
func BenchmarkCollectionEquivalenceOfContacts(b *testing.B) {
	expr := fhirpath.MustCompile("Patient.contact[0] ~ Patient.contact[1]")
	resource := []byte(cpTelecoms(100))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := evaluateEquivalence(expr, resource, r4.FHIRPathModel()); err != nil {
			b.Fatal(err)
		}
	}
}

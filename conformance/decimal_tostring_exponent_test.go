package conformance

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/types"
)

// Plan 039 (FP-14): toString() de un decimal escrito con exponente. Un recurso
// puede escribir un decimal así (la regex de FHIR admite [eE][+-]?[0-9]+) y el
// motor lo conserva con su texto, pero toString() da la forma String de ambos
// textos de FHIRPath, que no lleva exponente:
//   - 2.0.0, toString(): "|*Decimal* |`(\\+\|-)?\d+(.\d+)?`"
//   - 3.0.0, toString(): "|**Decimal** |`(-)?#0.0#`| `3.14.toString()` returns `3.14`"
//
// Los valores esperados salen de los dígitos escritos y del exponente, a mano,
// nunca de una corrida del motor: el decimal se escribe plano con los lugares
// que su valor lleva (la coma se corre tanto como dice el exponente y los ceros
// finales de la mantisa se conservan, como los de un Quantity).

// expDoc pone un decimal donde un recurso lo guarda, en un extension.
func expDoc(value string) string {
	return fmt.Sprintf(`{"resourceType":"Patient","extension":[{"url":"http://example.org/d","valueDecimal":%s}]}`, value)
}

// zeros escribe n ceros.
func zeros(n int) string { return strings.Repeat("0", n) }

// exponentRows son decimales dentro del rango del motor escritos con exponente
// y su forma String. Cada fila cita lo que comprueba en el comentario de la
// tabla: la forma plana de 2.0.0/3.0.0 con los lugares del valor.
var exponentRows = []struct{ written, plain string }{
	{"1.5e2", "150"},                       // 1.5 × 10² = 150
	{"1.50e1", "15.0"},                     // 150 × 10⁻² × 10 = 15.0
	{"1E-17", "0." + zeros(16) + "1"},      // 17 lugares
	{"0e-3", "0.000"},                      // cero con tres lugares
	{"150.0e-1", "15.00"},                  // 1500 × 10⁻¹ × 10⁻¹
	{"-1.5e2", "-150"},                     // el signo se conserva
	{"1.5E+2", "150"},                      // E mayúscula y + explícito
	{"15e-1", "1.5"},                       // un lugar
	{"1.0e0", "1.0"},                       // e0 no cambia nada
	{"0e0", "0"},                           // cero sin lugares
	{"1.5e20", "15" + zeros(19)},           // 15 y 19 ceros
	{"2.5e-20", "0." + zeros(19) + "25"},   // 21 lugares
	{"-1.0e-1", "-0.10"},                   // 10 × 10⁻² con signo
	{"1.0E-2", "0.010"},                    // 10 × 10⁻³
	{"1e-08", "0." + zeros(7) + "1"},       // exponente con cero a la izquierda
	{"1.5e+02", "150"},                     // + y cero a la izquierda
	{"2.50E-007", "0." + zeros(6) + "250"}, // 250 × 10⁻⁹
	{"-0e-3", "0.000"},                     // cero negativo: el Quantity escribe 0.000 (FP-11)
	{"-0.0e5", "0"},                        // cero con exponente positivo
	{"0e-1001", "0." + zeros(1000)},        // cero tomado al borde del rango al leerse
	{"10e-1001", "0." + zeros(999) + "1"},  // 10 × 10⁻¹⁰⁰¹ = 10⁻¹⁰⁰⁰, ceros sobrantes fuera
	{"1e999", "1" + zeros(999)},            // 1000 dígitos: dentro
	{"1e-1000", "0." + zeros(999) + "1"},   // 1000 lugares: dentro
	{"123456789012345678901234567890e-30", "0.123456789012345678901234567890"},
}

// exponentTexts son los de la tabla que se leen sin exponente: se conservan.
var noExponentRows = []struct{ written, plain string }{
	{"150", "150"}, {"1.0", "1.0"}, {"-0.0", "-0.0"}, {"15.50", "15.50"}, {"-1.5", "-1.5"},
}

func evalExp(t *testing.T, version string, model fhirpath.Model, doc, expr string) string {
	t.Helper()
	result, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(doc), fhirpath.WithModel(model))
	if err != nil {
		t.Fatalf("%s: %s over %s: %v", version, expr, doc, err)
	}
	return typedItems(result)
}

// T1: toString() y convertsToString() de cada fila, en R4, R4B y R5.
func TestToStringOfADecimalWrittenWithAnExponentIsThePlainForm(t *testing.T) {
	rows := append(append([]struct{ written, plain string }{}, exponentRows...), noExponentRows...)
	for _, row := range rows {
		for _, v := range versionModels {
			doc := expDoc(row.written)
			if got, want := evalExp(t, v.name, v.model, doc, held+".toString()"), "[String "+row.plain+"]"; got != want {
				t.Errorf("%s: %s.toString() = %s, want %s (2.0.0 String form (\\+|-)?\\d+(.\\d+)?)", v.name, row.written, got, want)
			}
			if got := evalExp(t, v.name, v.model, doc, held+".convertsToString()"); got != "[Boolean true]" {
				t.Errorf("%s: %s.convertsToString() = %s, want true", v.name, row.written, got)
			}
		}
	}
}

// T1: un decimal escrito con exponente por la API (NewDecimal) y uno sin
// exponente conservan su texto donde nadie lo cambia; un valor calculado ya se
// escribía sin exponente.
func TestToStringKeepsTheTextOfADecimalWithoutAnExponent(t *testing.T) {
	// 3.0.0: "3.14.toString() returns 3.14". Through the engine, on roots and
	// variables built by the constructors: a canonicalised text (7.50, 0.5)
	// would fail here, not only in StringForm
	type built struct{ name, text, want string }
	var roots []built
	for _, text := range []string{"007.50", ".5", "150", "-0.0"} {
		d, err := types.NewDecimal(text)
		if err != nil {
			t.Fatalf("NewDecimal(%q): %v", text, err)
		}
		if got := d.StringForm(); got != text {
			t.Errorf("StringForm of NewDecimal(%q) = %q, want the text", text, got)
		}
		roots = append(roots, built{"NewDecimal", text, text})
		if mustRead, err := types.ReadDecimal(text); err == nil {
			roots = append(roots, built{"ReadDecimal", text, mustRead.String()})
		}
	}
	for _, row := range append(append([]struct{ written, plain string }{}, exponentRows...), noExponentRows...) {
		roots = append(roots, built{"ReadDecimal", row.written, row.plain})
	}
	roots = append(roots, built{"MustDecimal", "1.50", "1.50"})
	for _, b := range roots {
		var d types.Decimal
		switch b.name {
		case "NewDecimal":
			d, _ = types.NewDecimal(b.text)
		case "MustDecimal":
			d = types.MustDecimal(b.text)
		default:
			d, _ = types.ReadDecimal(b.text)
		}
		for _, expr := range []string{"toString()", "convertsToString()"} {
			want := "[String " + b.want + "]"
			if expr == "convertsToString()" {
				want = "[Boolean true]"
			}
			ctx := eval.NewContextForRoot(types.Collection{d})
			if got, err := fhirpath.MustCompile(expr).EvaluateWithContext(ctx); err != nil || typedItems(got) != want {
				t.Errorf("%s(%q) as root: %s = %v (%v), want %s", b.name, b.text, expr, got, err, want)
			}
			ctx = eval.NewContextForRoot(types.Collection{})
			ctx.SetVariable("x", types.Collection{d})
			got, err := fhirpath.MustCompile("%x." + expr).EvaluateWithContext(ctx)
			if err != nil || typedItems(got) != want {
				t.Errorf("%s(%q) as a variable: %s = %v (%v), want %s", b.name, b.text, expr, got, err, want)
			}
		}
	}
	for _, v := range versionModels {
		doc := `{"resourceType":"Patient"}`
		if got, want := evalExp(t, v.name, v.model, doc, "(1.50 * 2).toString()"), "[String 3.00]"; got != want {
			t.Errorf("%s: (1.50 * 2).toString() = %s, want %s", v.name, got, want)
		}
	}
	// 2.0.0 y 3.0.0 no ponen exponente; el literal 1.5e2 no existe en la
	// gramática, así que la negación se prueba sobre el decimal del recurso
	for _, v := range versionModels {
		if got, want := evalExp(t, v.name, v.model, expDoc("1.5e2"), "(-"+held+").toString()"), "[String -150]"; got != want {
			t.Errorf("%s: (-1.5e2).toString() = %s, want %s", v.name, got, want)
		}
	}
}

// H2: lo que lee String() no cambia: la API, join() sobre Decimals (una
// extensión del motor: 2.0.0 y 3.0.0 definen join() sobre Strings), trace() y la
// medida de crecimiento conservan el texto escrito.
func TestTheTextAsWrittenIsKeptWhereToStringIsNotTheReader(t *testing.T) {
	doc := expDoc("1.5e2")
	for _, v := range versionModels {
		result, err := fhirpath.MustCompile(held).EvaluateWithOptions([]byte(doc), fhirpath.WithModel(v.model))
		if err != nil || len(result) != 1 {
			t.Fatalf("%s: %v %v", v.name, result, err)
		}
		if got := result[0].String(); got != "1.5e2" {
			t.Errorf("%s: Decimal.String() = %q, want the text as written", v.name, got)
		}
		if got := result.String(); got != "[1.5e2]" {
			t.Errorf("%s: Collection.String() = %q, want [1.5e2]", v.name, got)
		}
		if got := evalExp(t, v.name, v.model, doc, held+".join(',')"); got != "[String 1.5e2]" {
			t.Errorf("%s: join() over a Decimal = %s, want the text as written", v.name, got)
		}
	}
	got, err := fhirpath.EvaluateToStrings([]byte(doc), held)
	if err != nil || fmt.Sprint(got) != "[1.5e2]" {
		t.Errorf("EvaluateToStrings = %v (%v), want [1.5e2]", got, err)
	}
}

// T2: ida y vuelta, solo de decimales dentro del rango, de un recurso, escritos
// con exponente y con a lo más DecimalDigits lugares escritos. Cada uno vuelve
// por toDecimal() al mismo valor y a la misma precisión, y su texto cumple la
// regex de String de 2.0.0 y 3.0.0.
func TestToStringOfADecimalWithAnExponentReadsBackThroughToDecimal(t *testing.T) {
	roundTrip := regexp.MustCompile(`^(\+|-)?\d+(\.\d+)?$`)
	for _, row := range exponentRows {
		// los tomados al borde del rango al leerse (precisión de 1001 lugares)
		// se prueban aparte, en la tabla de T1
		if row.written == "0e-1001" || row.written == "10e-1001" {
			continue
		}
		if !roundTrip.MatchString(row.plain) {
			t.Fatalf("test row %s: %q is no String form", row.written, row.plain)
		}
		for _, v := range versionModels {
			doc := expDoc(row.written)
			for expr, want := range map[string]string{
				held + ".toString().toDecimal() = " + held:                              "[Boolean true]",
				held + ".toString().matches('^(\\\\+|-)?\\\\d+(\\\\.\\\\d+)?$')":        "[Boolean true]",
				held + ".toString().toDecimal().precision() = " + held + ".precision()": "[Boolean true]",
				held + ".toString().convertsToDecimal()":                                "[Boolean true]",
			} {
				if got := evalExp(t, v.name, v.model, doc, expr); got != want {
					t.Errorf("%s: %s with %s = %s, want %s", v.name, expr, row.written, got, want)
				}
			}
		}
	}
}

// T3: el decimal escrito con exponente se escribe como el valor de un Quantity
// del mismo número JSON: valueQuantity.value.toString() + " 'mg'" es
// valueQuantity.toString(). Se compara en Go, no con = de FHIRPath. Solo
// números con exponente (-0.0 sin exponente es -0.0 como Decimal y 0.0 'mg' como
// Quantity: FP-11). Fuera del rango, cada resultado se afirma por su cuenta: el
// Decimal conserva su texto y el Quantity FHIR es vacío (plan 010).
func TestToStringOfADecimalAgreesWithTheQuantityValueText(t *testing.T) {
	quantity := func(value string) string {
		return fmt.Sprintf(`{"resourceType":"Observation","status":"final","code":{"text":"c"},"valueQuantity":{"value":%s,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}}`, value)
	}
	for _, row := range exponentRows {
		for _, v := range versionModels {
			doc := quantity(row.written)
			value := evalExp(t, v.name, v.model, doc, "Observation.value.value.toString()")
			whole := evalExp(t, v.name, v.model, doc, "Observation.value.toString()")
			if want := "[String " + row.plain + " 'mg']"; whole != want {
				t.Errorf("%s: valueQuantity.toString() with %s = %s, want %s", v.name, row.written, whole, want)
			}
			if got := strings.TrimSuffix(value, "]") + " 'mg']"; got != whole {
				t.Errorf("%s: value.toString() + unit with %s = %s, valueQuantity.toString() = %s", v.name, row.written, got, whole)
			}
		}
	}
	for _, written := range []string{"1e1000", "-1e1000", "1e-1001", "1e5000"} {
		for _, v := range versionModels {
			doc := quantity(written)
			if got := evalExp(t, v.name, v.model, doc, "Observation.value.value.toString()"); got != "[String "+written+"]" {
				t.Errorf("%s: out of range value.toString() with %s = %s, want its text", v.name, written, got)
			}
			if got := evalExp(t, v.name, v.model, doc, "Observation.value.toString()"); got != "[]" {
				t.Errorf("%s: out of range valueQuantity.toString() with %s = %s, want empty", v.name, written, got)
			}
		}
	}
}

// T6: la frontera del rango y el costo. Dentro (1000 dígitos) se escribe plano;
// fuera (1001) se conserva el texto (plan 010, opción c) y convertsToString()
// es true. Un exponente enorme vuelve de inmediato y sin escribir su forma
// plana: 1e-20000000 serían veinte millones de caracteres.
func TestToStringAtTheBoundOfTheRange(t *testing.T) {
	cases := []struct{ written, want string }{
		{"1e999", "1" + zeros(999)},
		{"1e1000", "1e1000"},
		{"1e-1000", "0." + zeros(999) + "1"},
		{"1e-1001", "1e-1001"},
		{"-1e-1001", "-1e-1001"},
		{"1E+1000", "1E+1000"},
		{"123456789012345678901234567890e990", "123456789012345678901234567890e990"},
	}
	for _, c := range cases {
		for _, v := range versionModels {
			doc := expDoc(c.written)
			if got := evalExp(t, v.name, v.model, doc, held+".toString()"); got != "[String "+c.want+"]" {
				t.Errorf("%s: %s.toString() = %.60s, want %.60s", v.name, c.written, got, "[String "+c.want+"]")
			}
			if got := evalExp(t, v.name, v.model, doc, held+".convertsToString()"); got != "[Boolean true]" {
				t.Errorf("%s: %s.convertsToString() = %s, want true", v.name, c.written, got)
			}
		}
	}
	for _, written := range []string{"1e-20000000", "1e2147483647", "-1e-2147483647", "1e5000000"} {
		doc := expDoc(written)
		expr := fhirpath.MustCompile(held + ".toString()")
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		result, err := expr.EvaluateWithOptions([]byte(doc), fhirpath.WithModel(versionModels[0].model))
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		if err != nil {
			t.Errorf("%s: %v", written, err)
			continue
		}
		if got := typedItems(result); got != "[String "+written+"]" {
			t.Errorf("%s.toString() = %.60s, want its text", written, got)
		}
		if elapsed > time.Second {
			t.Errorf("%s.toString() took %v", written, elapsed)
		}
		if alloc := after.TotalAlloc - before.TotalAlloc; alloc > sweepAllocBound {
			t.Errorf("%s.toString() allocated %d bytes, want at most %d", written, alloc, sweepAllocBound)
		}
	}
}

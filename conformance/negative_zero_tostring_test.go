package conformance

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/funcs"
	"github.com/gofhir/fhirpath/types"
)

// Plan 040 (FP-11): toString() de un cero negativo. Ni 2.0.0 ("(\+|-)?\d+(.\d+)?")
// ni 3.0.0 ("(-)?#0.0#") hablan del signo de un cero: los dos formatos lo
// admiten y ninguno lo exige, y el valor no tiene signo. Deciden las referencias
// (batería de #244 y sondas del plan, §3b/§3c/§4), por ruta:
//   - un cero NEGADO (literal, doble negación, iif, aggregate con semilla): el
//     validador HL7 6.10.2 escribe 0.0 / 0.00 y fhirpath.js 5.2.0 escribe 0,
//     los dos sin signo; el motor quita el signo y conserva los lugares (039);
//   - un cero ESCRITO con signo en un recurso: -0.00 en el validador y en
//     fhirpath.js (modo de decimal preciso); el motor conserva el texto;
//   - un cero escrito con exponente sigue lo decidido en 039 (-0e-3 → 0.000).
// Los esperados salen de esos textos y de los lugares escritos, nunca de una
// corrida del motor.

const negZeroPatient = `{"resourceType":"Patient"}`

// negZeroDecimal pone un decimal donde un recurso lo guarda, en un extension.
func negZeroDecimal(value string) string { return expDoc(value) }

// negZeroQuantity pone el mismo número como el valor de un Quantity.
func negZeroQuantity(value string) string {
	return fmt.Sprintf(`{"resourceType":"Observation","status":"final","code":{"text":"c"},"valueQuantity":{"value":%s,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}}`, value)
}

type negZeroRow struct {
	route string // la ruta que ejercita
	doc   string
	expr  string
	want  string // el resultado tipado, escrito a mano
}

func str(s string) string { return "[String " + s + "]" }

func negZeroRows() []negZeroRow {
	rows := make([]negZeroRow, 0, 96)
	rows = append(rows, []negZeroRow{
		// literales: la negación de un cero no lleva signo y conserva los lugares
		{"literal", negZeroPatient, "(-0.0).toString()", str("0.0")},
		{"literal", negZeroPatient, "(-0.00).toString()", str("0.00")},
		{"literal", negZeroPatient, "(-0.000).toString()", str("0.000")},
		{"literal parenthesised", negZeroPatient, "(-(0.0)).toString()", str("0.0")},
		{"double negation", negZeroPatient, "(-(-0.0)).toString()", str("0.0")},
		{"double negation", negZeroPatient, "(-(-0.00)).toString()", str("0.00")},
		{"negation of a positive zero", negZeroPatient, "(-(0.00)).toString()", str("0.00")},
		{"Integer control", negZeroPatient, "(-0).toString()", str("0")},
		// iif y aggregate llevan el valor negado tal cual
		{"iif", negZeroPatient, "iif(true, -0.00, 1).toString()", str("0.00")},
		{"iif", negZeroPatient, "iif(false, 1, -0.0).toString()", str("0.0")},
		{"seeded aggregate", negZeroPatient, "(1).aggregate($total, -0.00).toString()", str("0.00")},
		// un sum() calculado lleva la escala de sus items (plan 041, H4), también negado (C2)
		{"negated sum", negZeroPatient, "(-(0.00).sum()).toString()", str("0.00")},
		{"negated computed zero", negZeroPatient, "(-(0.00 - 0.00)).toString()", str("0.00")},
		{"computed zero", negZeroPatient, "(0.00 - 0.00).toString()", str("0.00")},
		{"computed zero as a Quantity", negZeroPatient, "(0.00 - 0.00).toQuantity().toString()", str("0.00 '1'")},
		// Quantity: el valor no tiene signo y el Quantity entero ya escribía sin él
		{"Quantity literal", negZeroPatient, "(-0.0 'mg').toString()", str("0.0 'mg'")},
		{"toQuantity of a negated zero", negZeroPatient, "(-0.0).toQuantity().toString()", str("0.0 '1'")},
		// los que no son cero no cambian
		{"non-zero", negZeroPatient, "(-1.5).toString()", str("-1.5")},
		{"non-zero", negZeroPatient, "(-0.5).toString()", str("-0.5")},
		{"non-zero", negZeroPatient, "(-0.05).toString()", str("-0.05")},
		{"non-zero", negZeroPatient, "(-(-1.5)).toString()", str("1.5")},
		{"non-zero", negZeroPatient, "(-(-0.5)).toString()", str("0.5")},
		{"non-zero", negZeroPatient, "(-(-0.05)).toString()", str("0.05")},
		{"non-zero", negZeroPatient, "(-1.50).toString()", str("-1.50")},
		{"positive zero", negZeroPatient, "(0.0).toString()", str("0.0")},
		{"positive zero", negZeroPatient, "(0.00).toString()", str("0.00")},
		// los lectores del signo ven lo mismo en cada ruta
		{"startsWith, literal", negZeroPatient, "(-0.0).toString().startsWith('-')", "[Boolean false]"},
		{"startsWith, non-zero", negZeroPatient, "(-0.5).toString().startsWith('-')", "[Boolean true]"},
		{"startsWith, iif", negZeroPatient, "iif(true, -0.00, 1).toString().startsWith('-')", "[Boolean false]"},
		// sin cambio: el valor, la precisión y los límites
		{"equality", negZeroPatient, "(-0.0) = 0.0", "[Boolean true]"},
		{"round trip", negZeroPatient, "(-0.0).toString().toDecimal() = 0.0", "[Boolean true]"},
		{"precision", negZeroPatient, "(-0.0).precision()", "[Integer 1]"},
		{"precision", negZeroPatient, "(-0.00).precision()", "[Integer 2]"},
		{"low boundary", negZeroPatient, "(-0.00).lowBoundary() = (0.00).lowBoundary()", "[Boolean true]"},
		{"high boundary", negZeroPatient, "(-0.00).highBoundary() = (0.00).highBoundary()", "[Boolean true]"},
	}...)
	// un decimal de un recurso, escrito con signo y sin exponente: se conserva;
	// su negación no lleva signo y conserva los lugares
	for _, z := range []struct{ written, negated string }{
		{"-0.0", "0.0"}, {"-0", "0"}, {"-0.00", "0.00"}, {"-0.000", "0.000"}, {"0.00", "0.00"},
	} {
		rows = append(rows,
			negZeroRow{"resource decimal", negZeroDecimal(z.written), held + ".toString()", str(z.written)},
			negZeroRow{"resource decimal, negated", negZeroDecimal(z.written), "(-" + held + ").toString()", str(z.negated)},
			negZeroRow{"resource decimal, double negation", negZeroDecimal(z.written), "(-(-" + held + ")).toString()", str(z.negated)},
			negZeroRow{"resource decimal, iif", negZeroDecimal(z.written), "iif(true, -" + held + ", 1).toString()", str(z.negated)},
			negZeroRow{"resource decimal, precision", negZeroDecimal(z.written), held + ".precision() = (-" + held + ").precision()", "[Boolean true]"},
			negZeroRow{"resource decimal, equality", negZeroDecimal(z.written), held + " = -" + held, "[Boolean true]"},
			// el valor de un Quantity de un recurso: el valor conserva el texto, el Quantity no
			negZeroRow{"resource Quantity value", negZeroQuantity(z.written), "Observation.value.value.toString()", str(z.written)},
			negZeroRow{"resource Quantity value, negated", negZeroQuantity(z.written), "(-Observation.value.value).toString()", str(z.negated)},
			negZeroRow{"resource Quantity", negZeroQuantity(z.written), "Observation.value.toString()", str(strings.TrimPrefix(z.written, "-") + " 'mg'")},
		)
	}
	// un cero con exponente sigue lo decidido en 039, escrito o negado
	for _, z := range []struct{ written, plain string }{
		{"-0e-3", "0.000"}, {"-0.0e5", "0"}, {"0e-3", "0.000"}, {"-0e0", "0"},
	} {
		rows = append(rows,
			negZeroRow{"resource decimal with an exponent", negZeroDecimal(z.written), held + ".toString()", str(z.plain)},
			negZeroRow{"resource decimal with an exponent, negated", negZeroDecimal(z.written), "(-" + held + ").toString()", str(z.plain)},
		)
	}
	// un cero tomado al borde del rango: -0e-1001 se escribe con 1000 lugares; el
	// escrito sin exponente (1001 lugares) conserva su texto y su negación no
	// lleva signo
	clamped := "0." + zeros(1001)
	rows = append(rows,
		negZeroRow{"clamped, exponent", negZeroDecimal("-0e-1001"), held + ".toString()", str("0." + zeros(1000))},
		negZeroRow{"clamped, exponent, negated", negZeroDecimal("-0e-1001"), "(-" + held + ").toString()", str("0." + zeros(1000))},
		negZeroRow{"clamped, no exponent", negZeroDecimal("-" + clamped), held + ".toString()", str("-" + clamped)},
		negZeroRow{"clamped, no exponent, negated", negZeroDecimal("-" + clamped), "(-" + held + ").toString()", str(clamped)},
	)
	return rows
}

// T1: cada ruta con su cadena escrita a mano, en R4, R4B y R5.
func TestToStringOfANegativeZeroByRoute(t *testing.T) {
	for _, row := range negZeroRows() {
		for _, v := range versionModels {
			result, err := fhirpath.MustCompile(row.expr).EvaluateWithOptions([]byte(row.doc), fhirpath.WithModel(v.model))
			if err != nil {
				t.Errorf("%s: %s [%s]: %v", v.name, row.expr, row.route, err)
				continue
			}
			if got := typedItems(result); got != row.want {
				t.Errorf("%s: %s [%s] = %.90s, want %.90s", v.name, row.expr, row.route, got, row.want)
			}
		}
	}
}

// T1, API: raíces y variables construidas con NewDecimal. Un cero escrito con
// signo conserva su texto; su Negate() y el de uno escrito con + no llevan
// signo y conservan los lugares (H1: se quita toda la corrida de signos).
func TestNegateOfAZeroWrittenThroughTheAPIHasNoSign(t *testing.T) {
	for _, c := range []struct{ written, kept, negated string }{
		{"-0.0", "-0.0", "0.0"},
		{"-0", "-0", "0"},
		{"-0.00", "-0.00", "0.00"},
		{"+0.00", "+0.00", "0.00"},
		{"0.00", "0.00", "0.00"},
		{"-.0", "-.0", ".0"},
		{"-00.00", "-00.00", "00.00"},
		{"-0.", "-0.", "0."},
	} {
		d, err := types.NewDecimal(c.written)
		if err != nil {
			t.Fatalf("NewDecimal(%q): %v", c.written, err)
		}
		negated := d.Negate()
		if got := d.String(); got != c.kept {
			t.Errorf("NewDecimal(%q).String() = %q, want %q", c.written, got, c.kept)
		}
		if got := negated.String(); got != c.negated {
			t.Errorf("NewDecimal(%q).Negate().String() = %q, want %q", c.written, got, c.negated)
		}
		for _, v := range versionModels {
			for _, root := range []struct {
				name string
				d    types.Decimal
				want string
			}{{"kept", d, c.kept}, {"negated", negated, c.negated}} {
				ctx := eval.NewContextForRoot(types.Collection{root.d})
				ctx.SetModel(v.model)
				got, err := fhirpath.MustCompile("toString()").EvaluateWithContext(ctx)
				if err != nil || typedItems(got) != str(root.want) {
					t.Errorf("%s: root %s of %q: toString() = %v (%v), want %s", v.name, root.name, c.written, got, err, root.want)
				}
				ctx = eval.NewContextForRoot(types.Collection{})
				ctx.SetModel(v.model)
				ctx.SetVariable("x", types.Collection{root.d})
				got, err = fhirpath.MustCompile("%x.toString()").EvaluateWithContext(ctx)
				if err != nil || typedItems(got) != str(root.want) {
					t.Errorf("%s: variable %s of %q: %%x.toString() = %v (%v), want %s", v.name, root.name, c.written, got, err, root.want)
				}
			}
			// la negación en FHIRPath de la raíz escrita llega a la misma cadena
			ctx := eval.NewContextForRoot(types.Collection{d})
			ctx.SetModel(v.model)
			got, err := fhirpath.MustCompile("(-$this).toString()").EvaluateWithContext(ctx)
			if err != nil || typedItems(got) != str(c.negated) {
				t.Errorf("%s: (-$this).toString() over root %q = %v (%v), want %s", v.name, c.written, got, err, c.negated)
			}
		}
	}
	// un valor que no es cero no cambia: su signo se invierte como siempre
	for written, want := range map[string]string{"-1.50": "1.50", "1.50": "-1.50", "-0.05": "0.05", "0.05": "-0.05"} {
		d, err := types.NewDecimal(written)
		if err != nil {
			t.Fatalf("NewDecimal(%q): %v", written, err)
		}
		if got := d.Negate().String(); got != want {
			t.Errorf("NewDecimal(%q).Negate().String() = %q, want %q", written, got, want)
		}
	}
}

// T2: los ceros del borde y los calculados quedan fijados aparte, como en 039:
// un cero tomado al borde del rango escribe 1000 lugares, un cero calculado
// escribe los lugares que lleva (plan 041, H1), y el Quantity entero de un cero
// escrito no lleva signo.
func TestToStringOfClampedAndComputedZerosIsPinned(t *testing.T) {
	for _, v := range versionModels {
		for expr, want := range map[string]string{
			"(0.00 - 0.00).toString()":              str("0.00"),
			"(-(0.00 - 0.00)).toString()":           str("0.00"),
			"(0.00 - 0.00).toQuantity().toString()": str("0.00 '1'"),
			"(0.0 * -1).toString()":                 str("0.0"),
			// la resta escribe 0.00 y retiene la escala 2 (plan 041, H1): la
			// negación la conserva, y con ella la precisión y los límites del 0.00
			"(0.00 - 0.00).precision()":                  "[Integer 2]",
			"(0.00 - 0.00).lowBoundary().toString()":     str("-0.00500000"),
			"(0.00 - 0.00).highBoundary().toString()":    str("0.00500000"),
			"(-(0.00 - 0.00)).precision()":               "[Integer 2]",
			"(-(0.00 - 0.00)).lowBoundary().toString()":  str("-0.00500000"),
			"(-(0.00 - 0.00)).highBoundary().toString()": str("0.00500000"),
		} {
			result, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(negZeroPatient), fhirpath.WithModel(v.model))
			if err != nil || typedItems(result) != want {
				t.Errorf("%s: %s = %v (%v), want %s", v.name, expr, result, err, want)
			}
		}
	}
}

// negZeroTraceRecorder guarda lo que trace() registra.
type negZeroTraceRecorder struct{ entries []funcs.TraceEntry }

func (r *negZeroTraceRecorder) Log(entry funcs.TraceEntry) { r.entries = append(r.entries, entry) }

// T5: lo que lee String() no cambia: un cero escrito con signo conserva su
// texto en String(), en EvaluateToStrings, en join() y en trace(), y la medida
// de crecimiento de una raíz -0.00 sigue siendo su texto, cinco bytes.
func TestTheTextOfAWrittenNegativeZeroIsKeptWhereToStringIsNotTheReader(t *testing.T) {
	doc := negZeroDecimal("-0.00")
	for _, v := range versionModels {
		result, err := fhirpath.MustCompile(held).EvaluateWithOptions([]byte(doc), fhirpath.WithModel(v.model))
		if err != nil || len(result) != 1 {
			t.Fatalf("%s: %v %v", v.name, result, err)
		}
		if got := result[0].String(); got != "-0.00" {
			t.Errorf("%s: Decimal.String() = %q, want -0.00", v.name, got)
		}
		if got := result.String(); got != "[-0.00]" {
			t.Errorf("%s: Collection.String() = %q, want [-0.00]", v.name, got)
		}
		if got := evalExp(t, v.name, v.model, doc, held+".join(',')"); got != str("-0.00") {
			t.Errorf("%s: join() over a Decimal = %s, want the text as written", v.name, got)
		}
	}
	if got, err := fhirpath.EvaluateToStrings([]byte(doc), held); err != nil || fmt.Sprint(got) != "[-0.00]" {
		t.Errorf("EvaluateToStrings = %v (%v), want [-0.00]", got, err)
	}
	recorder := &negZeroTraceRecorder{}
	previous := funcs.GetTraceLogger()
	funcs.SetTraceLogger(recorder)
	defer funcs.SetTraceLogger(previous)
	if _, err := fhirpath.Evaluate([]byte(doc), held+".trace('d').toString()"); err != nil {
		t.Fatal(err)
	}
	if len(recorder.entries) != 1 || fmt.Sprint(recorder.entries[0].Input) != "[-0.00]" {
		t.Errorf("trace() logged %v, want one entry [-0.00]", recorder.entries)
	}

	// el piso es el largo del texto, 5: cinco caracteres caben con el límite 1
	// y seis no
	d, err := types.NewDecimal("-0.00")
	if err != nil {
		t.Fatal(err)
	}
	for expr, fits := range map[string]bool{"'abcde'.toChars()": true, "'abcdef'.toChars()": false} {
		ctx := eval.NewContextForRoot(types.Collection{d})
		ctx.SetLimit("maxCollectionSize", 1)
		got, err := fhirpath.MustCompile(expr).EvaluateWithContext(ctx)
		switch {
		case fits && (err != nil || len(got) != 5):
			t.Errorf("%s over a -0.00 root at limit 1: %v (%v), want 5 items", expr, got, err)
		case !fits && (err == nil || !strings.Contains(err.Error(), "collection size")):
			t.Errorf("%s over a -0.00 root at limit 1: %v (%v), want the collection size error", expr, got, err)
		}
	}
}

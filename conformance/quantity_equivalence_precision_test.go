package conformance

import (
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/types"
)

// Plan 043 (FP-45): ~ entre dos Quantities convierte a la unidad menos granular
// y compara los dos valores como Decimales, "rounded to the precision of the
// least precise operand. Trailing zeroes after the decimal are ignored in
// determining precision" (FHIRPath 3.0.0, Equivalence y Quantity Equivalence).
// Los esperados salen de aplicar E1 a mano, nunca de una corrida del motor; cada
// fila lleva su derivación: la unidad, los dos valores, las dos precisiones y el
// par redondeado.
//
// E1: la precisión de cada operando es la de su valor en la unidad menos
// granular, sin ceros finales: los lugares escritos del que ya está en ella, y
// los lugares del valor exacto convertido del otro. Un valor convertido que no
// termina tiene 34 lugares (la política de conversión del plan 042). Los dos se
// redondean una vez, desde el valor exacto, con la mitad lejos del cero.

// qeRow es una pareja de literales y su respuesta en los dos órdenes.
type qeRow struct {
	why         string
	left, right string
	fwd, rev    bool
}

// typedBool es la respuesta de typedItems para un booleano.
func typedBool(b bool) string { return fmt.Sprintf("[Boolean %v]", b) }

func both(why, left, right string, want bool) qeRow { return qeRow{why, left, right, want, want} }

// qeRows son las filas del plan §1 y E2, y las que T1 pide, con su derivación.
var qeRows = []qeRow{
	// §1: lo que pasa de false a true, solo porque el paso del valor convertido
	// lo hacía preciso
	both("m; 2.4 (1 place), 200 cm = 2 m (0 places); 0 places; 2 vs 2", "2.4 'm'", "200 'cm'", true),
	both("g; 1.1 (1), 1000 mg = 1 g (0); 0 places; 1 vs 1", "1.1 'g'", "1000 'mg'", true),
	both("g; 4.041 (3), 4040 mg = 4.04 g (2); 2 places; 4.04 vs 4.04", "4.041 'g'", "4040 'mg'", true),
	both("kg; 1.501 (3), 1500 g = 1.5 kg (1); 1 place; 1.5 vs 1.5", "1.501 'kg'", "1500 'g'", true),
	// y lo que sigue siendo false
	both("m; 2.6 (1), 2 (0); 0 places; 3 vs 2", "2.6 'm'", "200 'cm'", false),
	both("g; 1.1 (1), 1001 mg = 1.001 g (3); 1 place; 1.1 vs 1.0", "1.1 'g'", "1001 'mg'", false),
	both("g; 4 (0), 4600 mg = 4.6 g (1); 0 places; 4 vs 5", "4 'g'", "4600 'mg'", false),
	// lo que la validación de HL7 cuenta de más: un cero final no es precisión
	both("m; 1 (0), 140 cm = 1.4 m (1); 0 places; 1 vs 1", "1 'm'", "140 'cm'", true),
	both("m; 1.0 = 1 (0), 1.4 (1); 0 places; 1 vs 1", "1.0 'm'", "140 'cm'", true),
	both("minute; 1 (0), 30 s = 0.5 minute (1); 0 places; 1 vs round(0.5) = 1", "1 minute", "30 seconds", true),
	both("min; 1 (0), 30 s = 0.5 min (1); 0 places; 1 vs 1", "1 'min'", "30 's'", true),
	// la regla del Decimal, la misma que para estos valores
	both("decimal; 0.5 and 1, 0 places; round(0.5) = 1 vs 1", "0.5", "1", true),
	both("decimal; 1.5 and 2, 0 places; 2 vs 2", "1.5", "2", true),
	both("decimal; 2.5 and 3, 0 places; 3 vs 3", "2.5", "3", true),
	both("decimal; 2.5 and 2, 0 places; 3 vs 2", "2.5", "2", false),
	// un valor convertido que se repite, a 34 lugares (F1)
	both("year; 0.919 (3), 11 months = 0.91666... (34); 3 places; 0.919 vs 0.917", "0.919 years", "11 months", false),
	both("year; 0.917 (3), 0.91666... (34); 3 places; 0.917 vs 0.917", "0.917 years", "11 months", true),
	both("year; 1 (0), 0.91666... (34); 0 places; 1 vs 1", "1 year", "11 months", true),
	both("year; 0.08333333333333331 (17), 1 month = 0.08333... (34); 17 places; ...331 vs ...333 (the lower bound: a 16-place cap says true)",
		"0.08333333333333331 years", "1 month", false),
	both("year; 0.08333333333333333333333333333333332 (35), 0.08333... (34); 34 places; 0.0833333333333333333333333333333333 (34 threes) vs the same",
		"0.08333333333333333333333333333333332 years", "1 month", true),
	both("year; 0.0027397260273972602739726027397261 (34), 1 day = 1/365 = 0.0027397260273972602739726027397260|27... (34); 34 places; ...7261 vs ...7260 (33 rendered digits would say true)",
		"0.0027397260273972602739726027397261 years", "1 day", false),
	both("year; 0.002739726027397260273972602739726 (33), 1/365 (34); 33 places; ...726 vs ...726",
		"0.002739726027397260273972602739726 years", "1 day", true),
	both("hour; 0.34 (2), 20 min = 0.3333... (34); 2 places; 0.34 vs 0.33", "0.34 hours", "20 minutes", false),
	both("hour; 0.33 (2), 0.3333... (34); 2 places; 0.33 vs 0.33", "0.33 hours", "20 minutes", true),
	both("hour; 0.3 (1), 0.3333... (34); 1 place; 0.3 vs 0.3", "0.3 hours", "20 minutes", true),
	both("min; 1.7 (1), 100 s = 1.6666... (34); 1 place; 1.7 vs 1.7", "1.7 'min'", "100 's'", true),
	both("minute; 1.6 (1), 100 seconds = 1.6666... (34); 1 place; 1.6 vs 1.7", "1.6 minutes", "100 seconds", false),
	// E2: lo que pasa de true a false, y de false a true
	both("m; 0.026 (3), 1 [in_i] = 0.0254 m (4); 3 places; 0.026 vs 0.025", "0.026 'm'", "1 '[in_i]'", false),
	both("[in_i]; 3.15 (2), 8 cm = 400/127 = 3.1496... (34); 2 places; 3.15 vs 3.15", "3.15 '[in_i]'", "8 'cm'", true),
	both("year; 1.4 (1), 12 months = 1 year (0); 0 places; round(1.4) = 1 vs 1", "1.4 years", "12 'mo'", true),
	// el empate de unidades con el mismo paso: manda la unidad del operando izquierdo
	{"K against Cel, the same step, the left unit decides. 273.1 K: 1 place, 0 Cel = 273.15 K (2); 1 place; 273.1 vs 273.2. The other way, Cel: 0 (0), 273.1 K = -0.05 Cel (2); 0 places; round(-0.05) = 0 vs 0",
		"273.1 'K'", "0 'Cel'", false, true},
	// los siete ejemplos de 3.0.0, que siguen verdaderos
	both("cm; 2.1 (1), 21 mm = 2.1 cm (1); 1 place; 2.1 vs 2.1", "2.1 'cm'", "21 'mm'", true),
	both("cm; 2 (0), 21 mm = 2.1 cm (1); 0 places; 2 vs round(2.1) = 2", "2 'cm'", "21 'mm'", true),
	both("g; 4 (0), 4000 mg = 4 g (0); 0 places; 4 vs 4", "4 'g'", "4000 'mg'", true),
	both("g; 4 (0), 4040 mg = 4.04 g (2); 0 places; 4 vs 4", "4 'g'", "4040 'mg'", true),
	both("[in_i]; 1 (0), 2.5 cm = 125/127 = 0.98425... (34); 0 places; 1 vs round(0.98) = 1", "1 '[in_i]'", "2.5 'cm'", true),
	both("Cel; 23 (0), 73.4 degF = 23 Cel exactly (0); 0 places; 23 vs 23", "23 'Cel'", "73.4 '[degF]'", true),
	both("a; 1 year = 1 'a' (0); 1 vs 1", "1 year", "1 'a'", true),
	both("year; 1 (0), 11 months = 0.9166... (34); 0 places; 1 vs 1", "1 year", "11 months", true),
	// ceros finales escritos, de un lado y del otro
	both("m; 2.40 = 2.4 (1), 240 cm = 2.4 m (1); 1 place; 2.4 vs 2.4", "2.40 'm'", "240 'cm'", true),
	both("m; 2.40 = 2.4 (1), 260 cm = 2.6 m (1); 1 place; 2.4 vs 2.6", "2.40 'm'", "260 'cm'", false),
	both("g; 1.00 = 1 (0), 1001 mg = 1.001 g (3); 0 places; 1 vs 1", "1.00 'g'", "1001 'mg'", true),
	both("m; 2.00 = 2 (0), 240 cm = 2.4 m (1); 0 places; 2 vs 2", "2.00 'm'", "240 'cm'", true),
	both("m; 1.401 (3), 1400.0 mm = 1.4 m (1, the zero dropped); 1 place; 1.4 vs 1.4", "1.401 'm'", "1400.0 'mm'", true),
	both("m; 1.401 (3), 1400.9 mm = 1.4009 m (4); 3 places; 1.401 vs 1.401", "1.401 'm'", "1400.9 'mm'", true),
	both("m; 1.401 (3), 1400.4 mm = 1.4004 m (4); 3 places; 1.401 vs 1.400", "1.401 'm'", "1400.4 'mm'", false),
	// la misma unidad: la regla del Decimal, los ceros finales sin precisión
	// del lado que sea
	both("g, one unit; 1.4 (1), 1.0 = 1 (0); 0 places; 1 vs 1", "1.4 'g'", "1.0 'g'", true),
	both("g, one unit; 1.4 (1), 1.60 = 1.6 (1); 1 place; 1.4 vs 1.6", "1.4 'g'", "1.60 'g'", false),
	both("g, one unit; 0.01 (2), 0.000 = 0 (0); 0 places; 0 vs 0", "0.01 'g'", "0.000 'g'", true),
	both("g, one unit; 100.0 = 100 (0), 101 (0); 0 places; 100 vs 101", "100.0 'g'", "101 'g'", false),
	// negativos, cero y empates
	both("m; -2.4 (1), -200 cm = -2 m (0); 0 places; -2 vs -2", "-2.4 'm'", "-200 'cm'", true),
	both("m; -2.6 (1), -2 (0); 0 places; round(-2.6) = -3 vs -2", "-2.6 'm'", "-200 'cm'", false),
	both("g; -1.1 (1), -1 (0); 0 places; -1 vs -1", "-1.1 'g'", "-1000 'mg'", true),
	both("g; -1 (0), 1000 mg = 1 g (0); 0 places; -1 vs 1", "-1 'g'", "1000 'mg'", false),
	both("m; 0 (0), 0 cm = 0 (0); 0 vs 0", "0 'm'", "0 'cm'", true),
	both("g; 0.0 = 0 (0), 0 mg = 0 (0); 0 vs 0", "0.0 'g'", "0 'mg'", true),
	both("g; 0 (0), 400 mg = 0.4 g (1); 0 places; 0 vs round(0.4) = 0", "0 'g'", "400 'mg'", true),
	both("g; 0 (0), 600 mg = 0.6 g (1); 0 places; 0 vs round(0.6) = 1", "0 'g'", "600 'mg'", false),
	both("cm; 3 (0), 25 mm = 2.5 cm (1); 0 places; 3 vs round(2.5) = 3 (half away from zero)", "3 'cm'", "25 'mm'", true),
	both("cm; 3 (0), 35 mm = 3.5 cm (1); 0 places; 3 vs round(3.5) = 4", "3 'cm'", "35 'mm'", false),
	both("cm; -3 (0), -25 mm = -2.5 cm (1); 0 places; -3 vs round(-2.5) = -3 (half away from zero)", "-3 'cm'", "-25 'mm'", true),
	both("cm; -3 (0), -35 mm = -3.5 cm (1); 0 places; -3 vs round(-3.5) = -4", "-3 'cm'", "-35 'mm'", false),
	// duraciones, de calendario y UCUM
	both("h; 1.5 (1), 90 min = 1.5 h (1); 1 place; 1.5 vs 1.5", "1.5 'h'", "90 'min'", true),
	both("h; 1.6 (1), 1.5 (1); 1 place; 1.6 vs 1.5", "1.6 'h'", "90 'min'", false),
	both("h; 1.01 (2), 60 min = 1 h (0); 0 places; 1 vs 1", "1.01 'h'", "60 'min'", true),
	both("d; 1.4 (1), 24 h = 1 d (0); 0 places; 1 vs 1", "1.4 'd'", "24 'h'", true),
	both("year; 1.01 (2), 365 days = 1 year (0); 0 places; 1 vs 1", "1.01 years", "365 days", true),
	both("month; 0.5 (1), 14 days = 14/30 = 0.4666... (34); 1 place; 0.5 vs 0.5", "0.5 months", "14 days", true),
	both("a; 1.04 years read as 1.04 'a' (2), 1 'a' (0); 0 places; 1 vs 1", "1.04 years", "1 'a'", true),
	// escalas con desfase: el paso, no el punto
	both("K; 1 (0), -457 degF = 1.4833... K (34); 0 places; 1 vs round(1.48) = 1", "1 'K'", "-457 '[degF]'", true),
	both("K; 273.15 (2), 1.5 mCel = 273.1515 K (4); 2 places; 273.15 vs 273.15", "273.15 'K'", "1.5 'mCel'", true),
	{"K against Cel: 273 K (0), 0 Cel = 273.15 K (2); 0 places; 273 vs 273. The other way, Cel: 0 (0), 273 K = -0.15 Cel (2); 0 places; round(-0.15) = 0 vs 0",
		"273 'K'", "0 'Cel'", true, true},
	{"K against Cel: 273 K (0), 0.4 Cel = 273.55 K (2); 0 places; 273 vs round(273.55) = 274. The other way, Cel: 0.4 (1), 273 K = -0.15 Cel (2); 1 place; 0.4 vs round(-0.15) = -0.2 (half away from zero)",
		"273 'K'", "0.4 'Cel'", false, false},
	// unidades que no se convierten
	both("cm and s do not convert: 3.0.0 says empty, this engine false (FP, plan 043 E3b)", "1 'cm'", "1 's'", false),
}

func (r qeRow) expressions(op string) (forward, reverse string) {
	return r.left + " " + op + " " + r.right, r.right + " " + op + " " + r.left
}

// T1: cada fila en los dos órdenes, y su negación con !~, en R4, R4B y R5.
func TestQuantityEquivalencePrecisionRows(t *testing.T) {
	for _, row := range qeRows {
		forward, reverse := row.expressions("~")
		negForward, negReverse := row.expressions("!~")
		for _, c := range []struct {
			expr string
			want bool
		}{{forward, row.fwd}, {reverse, row.rev}, {negForward, !row.fwd}, {negReverse, !row.rev}} {
			conversionOnce(t, row.why, c.expr, typedBool(c.want))
		}
	}
}

// T1: la misma pareja, cada operando escrito como un Quantity de FHIR en un
// Observation (valueQuantity y referenceRange), con cada versión del modelo.
func TestQuantityEquivalencePrecisionFromResources(t *testing.T) {
	object := func(value, unit string) string {
		return fmt.Sprintf(`{"value":%s,"unit":%q,"system":%q,"code":%q}`, value, unit, nqeUCUM, unit)
	}
	for _, row := range []struct {
		why            string
		lv, lu, rv, ru string
		fwd, rev       bool // valor ~ límite, y límite ~ valor
	}{
		{"m; 2.4 (1), 200 cm = 2 m (0); 0 places; 2 vs 2", "2.4", "m", "200", "cm", true, true},
		{"g; 1.1 (1), 1000 mg = 1 g (0); 0 places; 1 vs 1", "1.1", "g", "1000", "mg", true, true},
		{"g; 4.041 (3), 4040 mg = 4.04 g (2); 2 places; 4.04 vs 4.04", "4.041", "g", "4040", "mg", true, true},
		{"m; 2.6 (1), 2 (0); 0 places; 3 vs 2", "2.6", "m", "200", "cm", false, false},
		{"m; 2.40 (1), 240 cm = 2.4 m (1); 1 place; 2.4 vs 2.4: JSON keeps the trailing zero, E1 drops it", "2.40", "m", "240", "cm", true, true},
		// el sentido: la unidad del operando izquierdo manda donde el factor es 1
		{"K against Cel, the left unit decides. value ~ low: 273.1 K (1), 0 Cel = 273.15 K (2); 1 place; 273.1 vs 273.2. low ~ value: 0 Cel (0), 273.1 K = -0.05 Cel (2); 0 places; 0 vs round(-0.05) = 0",
			"273.1", "K", "0", "Cel", false, true},
		{"m; 0.026 (3), 1 [in_i] = 0.0254 m (4); 3 places; 0.026 vs 0.025, both orders", "0.026", "m", "1", "[in_i]", false, false},
		{"[in_i]; 3.15 (2), 8 cm = 3.1496... in (34); 2 places; 3.15 vs 3.15, both orders", "3.15", "[in_i]", "8", "cm", true, true},
		{"year; 1 'a' (0), 11 mo = 0.91666... a (34); 0 places; 1 vs 1", "1", "a", "11", "mo", true, true},
	} {
		doc := fmt.Sprintf(`{"resourceType":"Observation","status":"final","code":{"text":"c"},`+
			`"valueQuantity":%s,"referenceRange":[{"low":%s}]}`, object(row.lv, row.lu), object(row.rv, row.ru))
		for _, v := range versionModels {
			for _, c := range []struct {
				expr string
				want bool
			}{
				{"Observation.value ~ Observation.referenceRange.low", row.fwd},
				{"Observation.value ~ " + row.rv + " '" + row.ru + "'", row.fwd},
				{"Observation.referenceRange.low ~ Observation.value", row.rev},
				{row.rv + " '" + row.ru + "' ~ Observation.value", row.rev},
			} {
				if got := evalExp(t, v.name, v.model, doc, c.expr); got != typedBool(c.want) {
					t.Errorf("%s: %s over %s %s ~ %s %s = %s, want %v (%s)", v.name, c.expr, row.lv, row.lu, row.rv, row.ru, got, c.want, row.why)
				}
			}
		}
	}
}

// T1: los Quantities de la API, pasados como variables, contra los literales.
func TestQuantityEquivalencePrecisionFromTheAPI(t *testing.T) {
	for _, row := range qeRows {
		if !strings.Contains(row.left, "'") || !strings.Contains(row.right, "'") {
			continue
		}
		l, err1 := types.NewQuantity(row.left)
		r, err2 := types.NewQuantity(row.right)
		if err1 != nil || err2 != nil {
			t.Fatalf("%s, %s: %v %v", row.left, row.right, err1, err2)
		}
		for _, v := range versionModels {
			for _, c := range []struct {
				expr string
				want bool
			}{{"%a ~ %b", row.fwd}, {"%b ~ %a", row.rev}} {
				result, err := fhirpath.MustCompile(c.expr).EvaluateWithOptions([]byte(computedPatient), fhirpath.WithModel(v.model),
					fhirpath.WithVariable("a", types.Collection{l}), fhirpath.WithVariable("b", types.Collection{r}))
				if err != nil {
					t.Fatal(err)
				}
				if got := typedItems(result); got != typedBool(c.want) {
					t.Errorf("%s: %s with a = %s, b = %s = %s, want %v (%s)", v.name, c.expr, row.left, row.right, got, c.want, row.why)
				}
				if got := l.Equivalent(r); got != row.fwd {
					t.Errorf("Quantity.Equivalent(%s, %s) = %v, want %v (%s)", row.left, row.right, got, row.fwd, row.why)
				}
			}
		}
	}
}

// T1 (el índice, E3): 32 rellenos antes de la pareja, para que el índice de
// igualdad entre en juego. = no cambia: 200 cm no es 2.4 m, así que distinct()
// los deja dos, in y contains dicen que no y ~ de las colecciones, que sí
// equivale, empareja uno a uno.
func TestQuantityEquivalencePrecisionKeepsEqualityAndTheIndex(t *testing.T) {
	var fillers []string
	for i := 1; i <= 32; i++ {
		fillers = append(fillers, fmt.Sprintf("%d 'kg'", i*1000))
	}
	list := strings.Join(fillers, " | ")
	for _, row := range []struct{ expr, want string }{
		// 2.4 m y 200 cm son valores distintos: = es falso, y 32 + 2 = 34
		{"(" + list + " | 2.4 'm' | 200 'cm').distinct().count()", "[Integer 34]"},
		{"2.4 'm' in (" + list + " | 200 'cm')", "[Boolean false]"},
		{"(" + list + " | 200 'cm') contains 2.4 'm'", "[Boolean false]"},
		// control positivo: 2 m y 200 cm son iguales, así que 32 + 1 = 33; un índice
		// que no viera ningún Quantity los dejaría dos
		{"(" + list + " | 2 'm' | 200 'cm').distinct().count()", "[Integer 33]"},
		{"2 'm' in (" + list + " | 200 'cm')", "[Boolean true]"},
		{"2.4 'm' = 200 'cm'", "[Boolean false]"},
		{"2.4 'm' != 200 'cm'", "[Boolean true]"},
		// la pareja pasa la equivalencia, como colección, con los rellenos
		{"(" + list + " | 2.4 'm') ~ (" + list + " | 200 'cm')", "[Boolean true]"},
		{"(" + list + " | 2.6 'm') ~ (" + list + " | 200 'cm')", "[Boolean false]"},
	} {
		conversionOnce(t, "= and the index are unchanged; ~ follows E1", row.expr, row.want)
	}
}

// T2 (propiedad): una rutina independiente con big.Rat aplica E1 a parejas de
// masa y de longitud con valores de 0 a 4 lugares, y el motor coincide, en los
// dos órdenes.
func TestQuantityEquivalencePrecisionMatchesAnIndependentRoutine(t *testing.T) {
	type unit struct {
		code string
		size *big.Rat // qué parte de la unidad base es una de ellas
	}
	families := [][]unit{
		{{"kg", big.NewRat(1000, 1)}, {"g", big.NewRat(1, 1)}, {"mg", big.NewRat(1, 1000)}, {"ug", big.NewRat(1, 1000000)}},
		{{"km", big.NewRat(1000, 1)}, {"m", big.NewRat(1, 1)}, {"cm", big.NewRat(1, 100)}, {"mm", big.NewRat(1, 1000)}},
	}
	values := []string{"0", "0.0", "1", "1.0", "1.4", "1.5", "1.6", "2.40", "2.5", "3", "1.501", "4.04", "4.041", "0.25",
		"12.345", "100", "1000", "1500", "-1.5", "-25", "-0.4", "0.0004", "1.0001", "250", "2.4", "-3", "35", "-3.5", "1400.0", "2400.00", "0.50"}
	checked := 0
	for _, family := range families {
		for _, lu := range family {
			for _, ru := range family {
				if lu.code == ru.code {
					continue
				}
				for _, lv := range values {
					for _, rv := range values {
						// el oráculo: la unidad menos granular es la de más tamaño; a igual tamaño no se llega
						want := qeOracle(t, lv, lu.size, rv, ru.size)
						forward := fmt.Sprintf("%s '%s' ~ %s '%s'", lv, lu.code, rv, ru.code)
						reverse := fmt.Sprintf("%s '%s' ~ %s '%s'", rv, ru.code, lv, lu.code)
						for _, expr := range []string{forward, reverse} {
							got, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(computedPatient), fhirpath.WithModel(versionModels[0].model))
							if err != nil {
								t.Fatalf("%s: %v", expr, err)
							}
							if typedItems(got) != typedBool(want) {
								t.Errorf("%s = %s, the independent routine says %v", expr, typedItems(got), want)
							}
							checked++
						}
					}
				}
			}
		}
	}
	if checked < 10000 {
		t.Fatalf("only %d pairs checked", checked)
	}
}

// qeOracle aplica E1 a dos valores de unidades de tamaños distintos: la de más
// tamaño es la menos granular, el otro valor se expresa en ella, cada precisión
// es la de su valor sin ceros finales, y los dos se redondean una vez, con la
// mitad lejos del cero.
func qeOracle(t *testing.T, lv string, lsize *big.Rat, rv string, rsize *big.Rat) bool {
	t.Helper()
	l, ok1 := new(big.Rat).SetString(lv)
	r, ok2 := new(big.Rat).SetString(rv)
	if !ok1 || !ok2 {
		t.Fatalf("bad values %q %q", lv, rv)
	}
	if lsize.Cmp(rsize) < 0 { // la izquierda es la más granular
		lv, l, r, lsize, rsize = rv, r, l, rsize, lsize
	}
	// l ya está en la unidad gruesa; r se convierte
	converted := new(big.Rat).Mul(r, new(big.Rat).Quo(rsize, lsize))
	places := min(nqePlaces(lv), qeExactPlaces(converted))
	return qeRound(l, places).Cmp(qeRound(converted, places)) == 0
}

// qeExactPlaces son los lugares de un racional que termina, sin ceros finales.
func qeExactPlaces(x *big.Rat) int {
	ten := big.NewRat(10, 1)
	y := new(big.Rat).Set(x)
	for p := 0; p < 60; p++ {
		if y.IsInt() {
			return p
		}
		y.Mul(y, ten)
	}
	return 60
}

// qeRound redondea a n lugares con la mitad lejos del cero.
func qeRound(x *big.Rat, n int) *big.Rat {
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil))
	y := new(big.Rat).Mul(x, scale)
	sign := y.Sign()
	abs := new(big.Rat).Abs(y)
	floor := new(big.Int).Quo(abs.Num(), abs.Denom())
	if new(big.Rat).Sub(abs, new(big.Rat).SetInt(floor)).Cmp(big.NewRat(1, 2)) >= 0 {
		floor.Add(floor, big.NewInt(1))
	}
	if sign < 0 {
		floor.Neg(floor)
	}
	return new(big.Rat).Quo(new(big.Rat).SetInt(floor), scale)
}

// T1b: los empates de Decimales con negativos, la regla con signo por sí sola
// (3.0.0 round(): "less than or equal to -0.5 ... will round to -1").
func TestDecimalEquivalenceTiesWithNegatives(t *testing.T) {
	for _, row := range []struct {
		why         string
		left, right string
		want        bool
	}{
		{"0 places; round(-2.5) = -3 vs -3", "-2.5", "-3", true},
		{"0 places; -3 vs round(-2.5) = -3, the other order", "-3", "-2.5", true},
		{"0 places; round(-2.5) = -3 vs -2", "-2.5", "-2", false},
		{"0 places; round(-0.5) = -1 vs -1", "-0.5", "-1", true},
		{"0 places; round(-1.5) = -2 vs -2", "-1.5", "-2", true},
		{"0 places; round(-0.4) = 0 vs 0", "-0.4", "0", true},
		{"0 places; round(2.5) = 3 vs round(-2.5) = -3", "2.5", "-2.5", false},
	} {
		for _, expr := range []string{row.left + " ~ " + row.right, row.right + " ~ " + row.left} {
			conversionOnce(t, row.why, expr, typedBool(row.want))
		}
	}
}

// El emparejamiento voraz de ~ entre colecciones (eval/operators.go, equivalentIn)
// es una desviación conocida, fuera del alcance de 043: cada ítem de la
// izquierda toma el primer compañero libre. La equivalencia de colecciones no
// depende del orden (3.0.0), así que (1 g | 1.1 g) ~ (1100 mg | 1.4 g) debe ser
// true, con el emparejamiento 1 g con 1.4 g (g; 1 (0), 1.4 (1); 0 places; 1 vs
// 1) y 1.1 g con 1100 mg (g; 1.1 (1), 1.1 (1); 1 place; 1.1 vs 1.1). El motor
// responde false con el primer orden, porque 1 g toma 1100 mg (g; 1 (0), 1.1
// (1); 0 places; 1 vs 1) y deja 1.1 g contra 1.4 g (1 place; 1.1 vs 1.4), y true
// con el otro. Se documentan las dos respuestas tal como el motor las da, como
// la desviación conocida (FP nuevo en docs/upstream-findings.md), no como lo
// normativo.
func TestKnownDeviationGreedyPairingOfCollections(t *testing.T) {
	for _, row := range []struct {
		why, expr, want string
	}{
		{"KNOWN DEVIATION (normative: true): 1 g takes 1100 mg first, 1.1 g against 1.4 g is false",
			"(1 'g' | 1.1 'g') ~ (1100 'mg' | 1.4 'g')", "[Boolean false]"},
		{"the other order of the left items: 1.1 g takes 1100 mg, 1 g against 1.4 g is true (normative: true)",
			"(1.1 'g' | 1 'g') ~ (1100 'mg' | 1.4 'g')", "[Boolean true]"},
	} {
		conversionOnce(t, row.why, row.expr, row.want)
	}
	// anidado, la misma desviación: [1 g, 1.1 g] contra [1.4 g, 1100 mg] se
	// empareja 1 g con 1.4 g y 1.1 g con 1100 mg (true), y contra [1100 mg, 1.4 g]
	// deja 1.1 g contra 1.4 g (false); lo normativo es true en los dos
	const nested = `{"resourceType":"Basic","code":{"text":"c"},"x":{"q":[{"value":1,"unit":"g"},{"value":1.1,"unit":"g"}]},` +
		`"y":{"q":[{"value":1.4,"unit":"g"},{"value":1100,"unit":"mg"}]},"z":{"q":[{"value":1100,"unit":"mg"},{"value":1.4,"unit":"g"}]}}`
	for _, row := range []struct{ why, expr, want string }{
		{"nested, 1 g takes 1.4 g first: 1.1 g against 1100 mg is true", "x ~ y", "[true]"},
		{"nested KNOWN DEVIATION (normative: true): 1 g takes 1100 mg first, 1.1 g against 1.4 g is false", "x ~ z", "[false]"},
	} {
		if got, err := evaluateMembership(nil, nested, row.expr); err != nil || got != row.want {
			t.Errorf("%s = %s (%v), want %s (%s)", row.expr, got, err, row.want, row.why)
		}
	}
}

// T1 (E1, sin tope): un cociente exacto que termina conserva todos sus lugares
// significativos, sin tope de 34 ni de 1000; solo uno que no termina tiene 34.
// Los valores salen de la aritmética exacta: 1 cm = 10^-2 m.
func TestQuantityEquivalencePrecisionOfAnExactQuotientHasNoCap(t *testing.T) {
	small := func(places int, digit string) string { return "0." + strings.Repeat("0", places-1) + digit }
	for _, row := range []struct {
		why         string
		left, right string
		fwd, rev    bool
	}{
		// m; 1e-35 (35 lugares), 2e-33 cm = 2e-35 m (35, termina); 35 lugares; 1e-35 vs 2e-35
		{"35 places", small(35, "1") + " 'm'", small(33, "2") + " 'cm'", false, false},
		// m; 2e-35, 2e-33 cm = 2e-35 m; 35 lugares; 2e-35 vs 2e-35
		{"35 places, the same value", small(35, "2") + " 'm'", small(33, "2") + " 'cm'", true, true},
		// m; 1e-999 (999), 2e-997 cm = 2e-999 m (999, termina); 999 lugares; 1e-999 vs 2e-999
		{"999 places", small(999, "1") + " 'm'", small(997, "2") + " 'cm'", false, false},
		{"999 places, the same value", small(999, "2") + " 'm'", small(997, "2") + " 'cm'", true, true},
		// m; 1e-1000 (1000), 2e-998 cm = 2e-1000 m (1000, termina); 1000 lugares; 1e-1000 vs 2e-1000
		{"1000 places", small(1000, "1") + " 'm'", small(998, "2") + " 'cm'", false, false},
		{"1000 places, the same value", small(1000, "1") + " 'm'", small(998, "1") + " 'cm'", true, true},
		// m; 1e-1000 (1000), 1e-1000 cm = 1e-1002 m (1002, termina, pero bajo lo que
		// guarda un Decimal); precisión min(1000, 1002) = 1000; 1e-1000 vs round(1e-1002, 1000) = 0
		{"a quotient that ends below what a Decimal holds", small(1000, "1") + " 'm'", small(1000, "1") + " 'cm'", false, false},
		// un cociente que no termina sigue en 34 lugares: 1 mes = 1/12 año
		{"a quotient that repeats, 34 places", "0.08333333333333333333333333333333332 years", "1 month", true, true},
	} {
		forward, reverse := row.left+" ~ "+row.right, row.right+" ~ "+row.left
		conversionOnce(t, row.why, forward, typedBool(row.fwd))
		conversionOnce(t, row.why, reverse, typedBool(row.rev))
		conversionOnce(t, row.why, row.left+" !~ "+row.right, typedBool(!row.fwd))
	}
}

// T1 (el sentido, anidado): el hijo izquierdo de un objeto Quantity manda la
// unidad igual que un literal. Cada respuesta se deriva a mano y el orden inverso
// tiene la suya propia.
func TestNestedQuantityEquivalenceKeepsTheDirection(t *testing.T) {
	object := func(v, u string) string {
		return fmt.Sprintf(`{"value":%s,"unit":%q,"system":%q,"code":%q}`, v, u, nqeUCUM, u)
	}
	for _, row := range []struct {
		why               string
		lv, lu, rv, ru    string
		forward, backward bool
	}{
		{"K against Cel, the left unit decides: 273.1 K (1), 0 Cel = 273.15 K (2); 1 place; 273.1 vs 273.2. Reverse: Cel; 0 (0), -0.05 (2); 0 places; 0 vs 0",
			"273.1", "K", "0", "Cel", false, true},
		{"m; 0.026 (3), 1 [in_i] = 0.0254 m (4); 3 places; 0.026 vs 0.025", "0.026", "m", "1", "[in_i]", false, false},
		{"[in_i]; 3.15 (2), 8 cm = 3.1496... (34); 2 places; 3.15 vs 3.15", "3.15", "[in_i]", "8", "cm", true, true},
		{"m; 2.4 (1), 200 cm = 2 m (0); 0 places; 2 vs 2", "2.4", "m", "200", "cm", true, true},
	} {
		for _, position := range nqePositions[:2] {
			resource := nqeResource(position.write(nqeValue{json: object(row.lv, row.lu)}), position.write(nqeValue{json: object(row.rv, row.ru)}))
			for _, c := range []struct {
				expr string
				want bool
			}{{"x ~ y", row.forward}, {"y ~ x", row.backward}} {
				got, err := evaluateMembership(nil, resource, c.expr)
				if err != nil || got != boolWant(c.want) {
					t.Errorf("%s as %s over %s %s and %s %s = %s (%v), want %v (%s)", c.expr, position.name, row.lv, row.lu, row.rv, row.ru, got, err, c.want, row.why)
				}
			}
		}
	}
}

// huge es la unidad m dividida n veces por 10^1000: una unidad de 10^(-1000 n) m.
func hugeUnit(n int) string { return "m" + strings.Repeat("/10*1000", n) }

// T1 (costo, revisión de código 2, hallazgo 1): un divisor reducido de miles de
// bits, hecho de potencias de 2 y de 5, no se desgasta de una en una. 1 de la unidad m/10*1000
// es 10^-1000 m, que termina en 1000 lugares; n = 4 y n = 16 son 10^-4000 y
// 10^-16000 m, que terminan más allá de lo que un Decimal guarda.
//
// Las respuestas, a mano bajo E1: la unidad menos granular es m; 1e-1000 m tiene
// 1000 lugares; el valor convertido termina (divisor 2^a 5^b), con 1000, 4000
// o 16000 lugares, y la precisión es el mínimo, 1000. n = 1: 1e-1000 vs 1e-1000,
// true. n = 4 y n = 16: 1e-1000 vs round(1e-4000, 1000) = 0, false.
func TestQuantityEquivalencePrecisionOfAHugeDenominatorIsBounded(t *testing.T) {
	tiny := "0." + strings.Repeat("0", 999) + "1"
	for _, row := range []struct {
		n    int
		want bool
	}{{1, true}, {4, false}, {16, false}} {
		expr := fmt.Sprintf("%s 'm' ~ 1 '%s'", tiny, hugeUnit(row.n))
		conversionOnce(t, fmt.Sprintf("n = %d", row.n), expr, typedBool(row.want))
		conversionOnce(t, fmt.Sprintf("n = %d, the other order", row.n), fmt.Sprintf("1 '%s' ~ %s 'm'", hugeUnit(row.n), tiny), typedBool(row.want))
	}
	// la cota: lo que medía 136 MB por comparación (n = 16) cabe en unos MB
	compiled := fhirpath.MustCompile(fmt.Sprintf("%s 'm' ~ 1 '%s'", tiny, hugeUnit(16)))
	result := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := compiled.EvaluateWithOptions([]byte(computedPatient), fhirpath.WithModel(versionModels[0].model)); err != nil {
				b.Fatal(err)
			}
		}
	})
	if bytes := result.AllocedBytesPerOp(); bytes > 8<<20 {
		t.Errorf("a comparison across a 10^-16000 unit allocates %d bytes, want at most 8 MB", bytes)
	}
	// el tiempo no se acota aquí: bajo carga de CI mide la espera de CPU; lo
	// mide BenchmarkQuantityEquivalentAcrossAHugeUnit
}

func BenchmarkQuantityEquivalentAcrossAHugeUnit(b *testing.B) {
	tiny := "0." + strings.Repeat("0", 999) + "1"
	for _, n := range []int{1, 4, 16} {
		compiled := fhirpath.MustCompile(fmt.Sprintf("%s 'm' ~ 1 '%s'", tiny, hugeUnit(n)))
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := compiled.EvaluateWithOptions([]byte(computedPatient)); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// T1 (calendario, revisión de código 2, hallazgo 3): el redondeo de un valor
// convertido a cero no lo hace preciso a 1000 lugares, ni uno inexacto tiene
// siempre 34. Los literales son decimales exactos; cada derivación, a mano.
//
//   - 1e-1000 seconds ~ 1e-1000 minutes: minute; 1e-1000 (1000 lugares); 1e-1000 s
//     = 1e-1000/60 min = 1.666...e-1002 min, un cociente que se repite (60 tiene
//     el factor 3), de 34 lugares; precisión min(1000, 34) = 34; round(1e-1000,
//     34) = 0 vs round(1.67e-1002, 34) = 0: true. Un cero redondeado con 1000
//     lugares daría 1e-1000 contra 0: false.
//   - (60 + 3e-1000) seconds ~ (1 + 1e-36) minutes: minute; 1.000...001 (36
//     lugares); (60 + 3e-1000)/60 = 1 + 5e-1002 min, que termina (3e-1000/60 =
//     5e-1002), de 1002 lugares; precisión min(36, 1002) = 36; 1.000...001 vs
//     round(1 + 5e-1002, 36) = 1: false. Con 34 lugares para todo inexacto daría
//     1 vs 1: true.
//   - los dos con signo negativo, con las mismas respuestas.
func TestQuantityEquivalencePrecisionOfARoundedZeroAndATerminatingCalendarValue(t *testing.T) {
	tiny := "0." + strings.Repeat("0", 999) + "1"
	three := "0." + strings.Repeat("0", 999) + "3"
	thirtySix := "0." + strings.Repeat("0", 35) + "1"
	for _, sign := range []string{"", "-"} {
		for _, row := range []struct {
			why, left, right string
			want             bool
		}{
			{"a recurring conversion rounded to zero", "(" + sign + tiny + " * 1 second)", "(" + sign + tiny + " * 1 minute)", true},
			{"a terminating conversion of 1002 places", "(" + sign + "(60 + " + three + ") * 1 second)", "(" + sign + "(1 + " + thirtySix + ") * 1 minute)", false},
		} {
			conversionOnce(t, row.why, row.left+" ~ "+row.right, typedBool(row.want))
			conversionOnce(t, row.why+", the other order", row.right+" ~ "+row.left, typedBool(row.want))
			conversionOnce(t, row.why+", !~", row.left+" !~ "+row.right, typedBool(!row.want))
		}
	}
}

// T1 (el sentido, con modelo, revisión de código 2, hallazgo 2): dos hijos
// valueQuantity de una Extension, en R4, R4B y R5. El hijo izquierdo manda la
// unidad: 273.1 K (1 lugar) contra 0 Cel = 273.15 K (2); 1 lugar; 273.1 vs 273.2,
// false. Al revés, Cel: 0 (0) contra 273.1 K = -0.05 Cel (2); 0 lugares;
// 0 vs round(-0.05) = 0, true.
func TestQuantityEquivalenceDirectionOfModelTypedExtensionChildren(t *testing.T) {
	object := func(v, u string) string {
		return fmt.Sprintf(`{"value":%s,"unit":%q,"system":%q,"code":%q}`, v, u, nqeUCUM, u)
	}
	for _, row := range []struct {
		why               string
		lv, lu, rv, ru    string
		forward, backward bool
	}{
		{"K against Cel", "273.1", "K", "0", "Cel", false, true},
		{"m against [in_i]", "0.026", "m", "1", "[in_i]", false, false},
		{"[in_i] against cm", "3.15", "[in_i]", "8", "cm", true, true},
		{"m against cm", "2.4", "m", "200", "cm", true, true},
	} {
		resource := `{"resourceType":"Basic","code":{"text":"c"},"extension":[` +
			`{"url":"u","valueQuantity":` + object(row.lv, row.lu) + `},{"url":"u","valueQuantity":` + object(row.rv, row.ru) + `}]}`
		for _, model := range symmetryModels {
			for _, c := range []struct {
				expr string
				want bool
			}{{"extension[0] ~ extension[1]", row.forward}, {"extension[1] ~ extension[0]", row.backward}} {
				// extension[1] ~ extension[0] es 0 Cel contra 273.1 K: el orden inverso
				got, err := evaluateMembership(model.model, resource, c.expr)
				if err != nil || got != boolWant(c.want) {
					t.Errorf("%s: %s over %s %s and %s %s = %s (%v), want %v (%s)", model.name, c.expr, row.lv, row.lu, row.rv, row.ru, got, err, c.want, row.why)
				}
			}
		}
	}
}

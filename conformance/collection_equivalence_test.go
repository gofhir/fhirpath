package conformance

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// Plan 045 (FP-48, FP-49): `~` entre colecciones. FHIRPath 2.0.0 y 3.0.0: "If
// both operands are collections with multiple items: Each item must be
// equivalent. Comparison is not order dependent. Note that this implies that if
// the collections have a different number of items to compare ... the result
// will be `false`." La lectura (D1) es un emparejamiento uno a uno: cada ítem de
// un lado con uno distinto y equivalente del otro.
//
// Los valores esperados salen de ese emparejamiento, hallado a mano, con la
// regla de los decimales ("rounded to the precision of the least precise
// operand", sin contar ceros finales; la mitad lejos del cero) y la de las
// cantidades (plan 043: a la unidad menos granular). Nunca de correr el motor.
//
// Las listas se escriben con combine(), que conserva los duplicados y el orden:
// `|` los descarta.

// cpRow es un par de listas con su respuesta y el emparejamiento que la explica.
type cpRow struct {
	why         string
	left, right []string
	want        bool
}

var cpRows = []cpRow{
	// Plan §1
	{"1g-1.4g (1 vs 1 at 0 places), 1.1g-1100mg (1.1 vs 1.1)", []string{"1 'g'", "1.1 'g'"}, []string{"1100 'mg'", "1.4 'g'"}, true},
	{"1-0.6 (round 0.6 = 1), 1.4-1.4", []string{"1", "1.4"}, []string{"1.4", "0.6"}, true},
	{"1-0.6, 1.4-1.4, 1.44-1.44", []string{"1", "1.4", "1.44"}, []string{"1.44", "1.4", "0.6"}, true},
	{"no pairing: nothing on the left is equivalent to 7", []string{"1", "1.4"}, []string{"1.4", "7"}, false},
	{"1-1, 2-2", []string{"1", "2"}, []string{"2", "1"}, true},
	{"'a'-'A', 'b'-'B' (case)", []string{"'a'", "'b'"}, []string{"'B'", "'A'"}, true},

	// Caminos largos. 1 es equivalente a 1.41, 1.444 y 0.6 (0 lugares); 1.4 a
	// 1.41 y 1.444 (1 lugar: 1.4), no a 0.6; 1.44 solo a 1.444 (2 lugares:
	// 1.44). El único emparejamiento es 1.44-1.444, 1.4-1.41, 1-0.6
	{"1.44-1.444, 1.4-1.41, 1-0.6", []string{"1", "1.4", "1.44"}, []string{"1.41", "1.444", "0.6"}, true},
	{"no pairing: 7 has no partner", []string{"1", "1.4", "1.44"}, []string{"1.41", "1.444", "7"}, false},

	// Duplicados (D1): cada ítem se usa una vez
	{"1-0.6, 1-1.4", []string{"1", "1"}, []string{"0.6", "1.4"}, true},
	{"1.4 has a partner only in 1.4 and there is one: 0.6 is left over", []string{"1.4", "1.4"}, []string{"1.4", "0.6"}, false},
	{"1, 1, 2 is not 1, 2, 2: one 2 is left for two", []string{"1", "1", "2"}, []string{"1", "2", "2"}, false},
	{"'a','a' against 'a','b'", []string{"'a'", "'a'"}, []string{"'A'", "'b'"}, false},

	// Fechas: la de otra precisión no equivale
	{"each date with its own", []string{"@2020-01-01", "@2020-02"}, []string{"@2020-02", "@2020-01-01"}, true},
	{"@2020 and @2020-01 differ in precision", []string{"@2020", "@2020-01-01"}, []string{"@2020-01", "@2020-01-01"}, false},
	// Tipos mezclados
	{"1-1.0, 'a'-'A', @2020-@2020", []string{"1", "'a'", "@2020"}, []string{"@2020", "'A'", "1.0"}, true},
}

// cpPermutations devuelve todas las permutaciones de items.
func cpPermutations(items []string) [][]string {
	if len(items) <= 1 {
		return [][]string{items}
	}
	var out [][]string
	for i, first := range items {
		rest := append(append([]string{}, items[:i]...), items[i+1:]...)
		for _, p := range cpPermutations(rest) {
			out = append(out, append([]string{first}, p...))
		}
	}
	return out
}

// cpList escribe una lista como una cadena de combine().
func cpList(items []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "(%s)", items[0])
	for _, item := range items[1:] {
		fmt.Fprintf(&b, ".combine(%s)", item)
	}
	return b.String()
}

// cpCheck evalúa left ~ right y !~ en R4, R4B, R5 y sin modelo.
func cpCheck(t *testing.T, resource, left, right string, want bool, why string) {
	t.Helper()
	cpCheckModes(t, resource, left, right, want, want, why)
}

// cpCheckModes es cpCheck con otra respuesta sin modelo.
func cpCheckModes(t *testing.T, resource, left, right string, want, wantWithout bool, why string) {
	t.Helper()
	for _, mode := range membershipModes() {
		want := want
		if mode.model == nil {
			want = wantWithout
		}
		for _, op := range []struct {
			op   string
			want bool
		}{{"~", want}, {"!~", !want}} {
			expr := left + " " + op.op + " " + right
			got, err := evaluateMembership(mode.model, resource, expr)
			if err != nil {
				t.Errorf("%s: %s: %v", mode.name, expr, err)
			} else if got != boolWant(op.want) {
				t.Errorf("%s: %s = %s, want %v (%s)", mode.name, expr, got, op.want, why)
			}
		}
	}
}

// T1: cada fila, en cada orden de los dos lados.
func TestCollectionEquivalenceDoesNotDependOnOrder(t *testing.T) {
	for _, row := range cpRows {
		t.Run(row.why, func(t *testing.T) {
			for _, l := range cpPermutations(row.left) {
				for _, r := range cpPermutations(row.right) {
					cpCheck(t, `{"resourceType":"Basic"}`, cpList(l), cpList(r), row.want, row.why)
				}
			}
		})
	}
}

// T1: un par no simétrico (plan 043): 273.1 'K' ~ 0 'Cel' es false (K, la
// unidad de la izquierda: 273.1 contra 273.15 a 1 lugar, 273.2), y
// 0 'Cel' ~ 273.1 'K' true (Cel: 0 contra -0.05 a 0 lugares). 1 'g' con 1 'g';
// g no convierte a K ni a Cel. La comparación mantiene su dirección.
func TestCollectionEquivalenceKeepsTheDirectionOfANonSymmetricPair(t *testing.T) {
	for _, l := range cpPermutations([]string{"1 'g'", "0 'Cel'"}) {
		for _, r := range cpPermutations([]string{"273.1 'K'", "1 'g'"}) {
			cpCheck(t, `{"resourceType":"Basic"}`, cpList(l), cpList(r), true, "0 Cel ~ 273.1 K, 1 g ~ 1 g")
			cpCheck(t, `{"resourceType":"Basic"}`, cpList(r), cpList(l), false, "273.1 K ~ 0 Cel is false")
		}
	}
}

// T1: elementos FHIR navegados. component.value: [1 g, 1.1 g];
// referenceRange.low: [1100 mg, 1.4 g], el par del §1. El telecom del paciente y
// el del contacto son los mismos dos, en otro orden y con otra caja.
func TestCollectionEquivalenceOfNavigatedElements(t *testing.T) {
	const q = `{"value":%s,"unit":%q,"system":"http://unitsofmeasure.org","code":%q}`
	observation := `{"resourceType":"Observation","status":"final","code":{"text":"c"},"component":[` +
		`{"code":{"text":"a"},"valueQuantity":` + fmt.Sprintf(q, "1", "g", "g") + `},` +
		`{"code":{"text":"b"},"valueQuantity":` + fmt.Sprintf(q, "1.1", "g", "g") + `}],"referenceRange":[` +
		`{"low":` + fmt.Sprintf(q, "1100", "mg", "mg") + `},{"low":` + fmt.Sprintf(q, "1.4", "g", "g") + `}]}`
	cpCheck(t, observation, "Observation.component.value", "Observation.referenceRange.low", true, "1g-1.4g, 1.1g-1100mg")
	cpCheck(t, observation, "Observation.referenceRange.low", "Observation.component.value", true, "the same, swapped")

	patient := `{"resourceType":"Patient","telecom":[{"system":"phone","value":"abc"},{"system":"email","value":"x@y"}],` +
		`"contact":[{"telecom":[{"system":"email","value":"X@Y"},{"system":"phone","value":"ABC"}]}]}`
	cpCheck(t, patient, "Patient.telecom", "Patient.contact.telecom", true, "phone with phone, email with email")
}

// --- T2: hijos anidados ---

// cpNested son dos hijos, escritos como el texto JSON de cada uno, con su
// respuesta. Los tres sitios anidados sin modelo y con él se cubren
// escribiéndolos bajo un nombre que el modelo conoce (referenceRange.low),
// otro que no (component.low) y sin modelo alguno.
type cpNested struct {
	why         string
	left, right string
	want        bool
}

var cpNestedRows = []cpNested{
	// Decimales: §1 y la cadena larga
	{"1-0.6, 1.4-1.4", `"value":[1,1.4]`, `"value":[1.4,0.6]`, true},
	{"1.44-1.444, 1.4-1.41, 1-0.6", `"value":[1,1.4,1.44]`, `"value":[1.41,1.444,0.6]`, true},
	{"7 has no partner", `"value":[1,1.4,1.44]`, `"value":[1.41,1.444,7]`, false},
	// El 1 escrito igual en los dos lados se empareja primero y hay que
	// deshacerlo: 1-0.6 y 1.4-1
	{"alike 1-1 undone: 1-0.6, 1.4-1", `"value":[1,1.4]`, `"value":[1,0.6]`, true},
	{"alike 1-1 undone, other order", `"value":[1.4,1]`, `"value":[0.6,1]`, true},
	{"1.4 and 1.4 against 1 and 0.6: only 1 takes a 1.4", `"value":[1.4,1.4]`, `"value":[1,0.6]`, false},
	// Cantidades como objetos repetidos
	{"1g-1.4g, 1.1g-1100mg",
		`"q":[{"value":1,"unit":"g"},{"value":1.1,"unit":"g"}]`, `"q":[{"value":1100,"unit":"mg"},{"value":1.4,"unit":"g"}]`, true},
	{"the same with the other left order",
		`"q":[{"value":1.1,"unit":"g"},{"value":1,"unit":"g"}]`, `"q":[{"value":1100,"unit":"mg"},{"value":1.4,"unit":"g"}]`, true},
	// Objetos que contienen decimales: {v:1} con {v:0.6}, {v:1.4} con {v:1}
	{"objects holding decimals", `"q":[{"v":1},{"v":1.4}]`, `"q":[{"v":1},{"v":0.6}]`, true},
	{"objects holding decimals, no pairing", `"q":[{"v":1},{"v":1.4}]`, `"q":[{"v":7},{"v":0.6}]`, false},
	// Primitivo con elemento al lado: los dos ítems "a" solo difieren en el
	// decimal de la extensión: (a,1)-(a,0.6), (a,1.4)-(a,1)
	{"items with elements, 1-1 undone",
		`"s":["a","a"],"_s":[{"extension":[{"url":"u","valueDecimal":1}]},{"extension":[{"url":"u","valueDecimal":1.4}]}]`,
		`"s":["a","a"],"_s":[{"extension":[{"url":"u","valueDecimal":1}]},{"extension":[{"url":"u","valueDecimal":0.6}]}]`, true},
	{"items with elements, greedy would take the first",
		`"s":["a","A"],"_s":[{"extension":[{"url":"u","valueDecimal":1}]},{"extension":[{"url":"u","valueDecimal":1.4}]}]`,
		`"s":["A","a"],"_s":[{"extension":[{"url":"u","valueDecimal":1.4}]},{"extension":[{"url":"u","valueDecimal":0.6}]}]`, true},
	{"items with elements, no pairing",
		`"s":["a","a"],"_s":[{"extension":[{"url":"u","valueDecimal":1}]},{"extension":[{"url":"u","valueDecimal":1.4}]}]`,
		`"s":["a","a"],"_s":[{"extension":[{"url":"u","valueDecimal":1.4}]},{"extension":[{"url":"u","valueDecimal":7}]}]`, false},
	// Los mismos elementos junto a valores iguales
	{"equal elements beside the values",
		`"s":["a","b"],"_s":[{"id":"x"},{"id":"x"}]`, `"s":["B","A"],"_s":[{"id":"x"},{"id":"x"}]`, true},
}

// cpNestedResource escribe los dos hijos bajo referenceRange[0].low (que el
// modelo conoce), referenceRange[1].low, component[0].low y component[1].low
// (que no).
func cpNestedResource(left, right string) string {
	return `{"resourceType":"Observation","status":"final","code":{"text":"x"},` +
		`"referenceRange":[{"low":{` + left + `}},{"low":{` + right + `}}],` +
		`"component":[{"code":{"text":"x"},"low":{` + left + `}},{"code":{"text":"x"},"low":{` + right + `}}]}`
}

// T2: cada fila, tipada en los dos lados, en ninguno y en uno, y en los dos
// órdenes de los operandos.
func TestNestedCollectionEquivalenceDoesNotDependOnOrder(t *testing.T) {
	paths := []struct{ name, left, right string }{
		{"both typed", "Observation.referenceRange[0].low", "Observation.referenceRange[1].low"},
		{"neither typed", "Observation.component[0].low", "Observation.component[1].low"},
		{"left typed", "Observation.referenceRange[0].low", "Observation.component[1].low"},
		{"right typed", "Observation.component[0].low", "Observation.referenceRange[1].low"},
	}
	for _, row := range cpNestedRows {
		t.Run(row.why, func(t *testing.T) {
			resource := cpNestedResource(row.left, row.right)
			for _, p := range paths {
				cpCheck(t, resource, p.left, p.right, row.want, row.why+", "+p.name)
				cpCheck(t, resource, p.right, p.left, row.want, row.why+", "+p.name+", swapped")
			}
		})
	}
}

// T2: Extension dentro de Extension, repetida: objetos tipados que contienen
// decimales, 1-0.6 y 1.4-1.
func TestNestedCollectionEquivalenceOfRepeatedExtensions(t *testing.T) {
	ext := func(values ...string) string {
		parts := make([]string, len(values))
		for i, v := range values {
			parts[i] = `{"url":"v","valueDecimal":` + v + `}`
		}
		return `{"url":"u","extension":[` + strings.Join(parts, ",") + `]}`
	}
	resource := `{"resourceType":"Patient","extension":[` + ext("1", "1.4") + `,` + ext("1", "0.6") + `,` + ext("7", "0.6") + `]}`
	cpCheck(t, resource, "Patient.extension[0]", "Patient.extension[1]", true, "1-0.6, 1.4-1")
	cpCheck(t, resource, "Patient.extension[1]", "Patient.extension[0]", true, "swapped")
	cpCheck(t, resource, "Patient.extension[0]", "Patient.extension[2]", false, "7 has no partner")
}

// --- D6 (FP-49): una Quantity repetida responde lo mismo que sola ---

const cpUCUM = `"system":"http://unitsofmeasure.org"`

// cpD6 es la tabla del plan §2: el par de Quantities y la respuesta de un hijo
// suelto, que es la de una repetida.
var cpD6 = []struct {
	why         string
	left, right string
	want        bool
	// Sin modelo responde lo mismo, salvo la clave escrita con un escape
	wantWithout bool
}{
	{"1 g, 1000 mg", `{"value":1,"unit":"g",` + cpUCUM + `,"code":"g"}`, `{"value":1000,"unit":"mg",` + cpUCUM + `,"code":"mg"}`, true, true},
	{"equal quantities with other comparators", `{"value":1,"comparator":"<",` + cpUCUM + `,"code":"g"}`,
		`{"value":1,"comparator":">",` + cpUCUM + `,"code":"g"}`, true, true},
	{"equal quantities with other sibling extensions", `{"value":1,"extension":[{"url":"a","valueString":"x"}],` + cpUCUM + `,"code":"g"}`,
		`{"value":1,"extension":[{"url":"b","valueString":"y"}],` + cpUCUM + `,"code":"g"}`, true, true},
	// mg es miligramo y Mg megagramo: 1 mg no es 1 Mg
	{"code mg, code Mg", `{"value":1,` + cpUCUM + `,"code":"mg"}`, `{"value":1,` + cpUCUM + `,"code":"Mg"}`, false, false},
	// Sin unidad no es cantidad (plan 034): hijo por hijo, los ids difieren
	{"no unit, ids a and b", `{"value":1,"id":"a"}`, `{"value":1,"id":"b"}`, false, false},
	// FP-50: con la clave escrita con un escape (una sola barra en el JSON), con
	// un modelo la forma no la reconoce y se compara hijo por hijo: false. Sin
	// modelo se lee como cantidad: true (RFC 8259, plan 034)
	{"key value written with an escape", `{"\u0076alue":1,"unit":"g"}`, `{"value":1000,"unit":"mg"}`, false, true},
}

// T2: D6 en un camino conocido contra otro conocido y contra uno desconocido.
func TestRepeatedQuantityAnswersAsTheSingleChild(t *testing.T) {
	for _, row := range cpD6 {
		t.Run(row.why, func(t *testing.T) {
			property := func(q string) string { return `{"type":{"text":"t"},"valueQuantity":[` + q + `]}` }
			repeat := `{"resourceType":"Device","property":[` + property(row.left) + `,` + property(row.right) + `],` +
				`"foo":` + property(row.left) + `,"bar":` + property(row.right) + `}`
			for _, p := range [][2]string{
				{"Device.property[0]", "Device.property[1]"}, // conocido contra conocido
				{"Device.property[0]", "Device.bar"},         // conocido contra desconocido
				{"Device.foo", "Device.property[1]"},
			} {
				cpCheckModes(t, repeat, p[0], p[1], row.want, row.wantWithout, row.why)
				cpCheckModes(t, repeat, p[1], p[0], row.want, row.wantWithout, row.why+", swapped")
			}
			// El hijo suelto responde lo mismo
			single := `{"resourceType":"Patient","extension":[{"url":"u","valueQuantity":` + row.left + `},` +
				`{"url":"u","valueQuantity":` + row.right + `}]}`
			cpCheckModes(t, single, "Patient.extension[0]", "Patient.extension[1]", row.want, row.wantWithout, row.why+", single child")
		})
	}
}

// T2: D6 en los dos sentidos, con un par no simétrico.
func TestRepeatedQuantityKeepsTheDirection(t *testing.T) {
	resource := `{"resourceType":"Device","property":[` +
		`{"type":{"text":"t"},"valueQuantity":[{"value":273.1,` + cpUCUM + `,"code":"K"}]},` +
		`{"type":{"text":"t"},"valueQuantity":[{"value":0,` + cpUCUM + `,"code":"Cel"}]}]}`
	cpCheck(t, resource, "Device.property[0]", "Device.property[1]", false, "273.1 K ~ 0 Cel")
	cpCheck(t, resource, "Device.property[1]", "Device.property[0]", true, "0 Cel ~ 273.1 K")
}

// FP-50 (abierto): la clave escrita con un escape. Con un modelo la repetida y
// la suelta responden false, y los valores navegados true.
func TestKnownDeviationEscapedQuantityKey(t *testing.T) {
	const left, right = `{"\u0076alue":1,"unit":"g"}`, `{"value":1000,"unit":"mg"}`
	resource := `{"resourceType":"Device","property":[{"type":{"text":"t"},"valueQuantity":[` + left + `]},` +
		`{"type":{"text":"t"},"valueQuantity":[` + right + `]}]}`
	cpCheckModes(t, resource, "Device.property[0]", "Device.property[1]", false, true, "FP-50: repeat")
	cpCheck(t, resource, "Device.property[0].valueQuantity", "Device.property[1].valueQuantity", true, "FP-50: navigated")
	single := `{"resourceType":"Patient","extension":[{"url":"u","valueQuantity":` + left + `},{"url":"u","valueQuantity":` + right + `}]}`
	cpCheckModes(t, single, "Patient.extension[0]", "Patient.extension[1]", false, true, "FP-50: single")
}

// --- T3 en el motor: contra el oráculo que prueba todo ---

// cpOracleValues son decimales, con empates negativos, y cantidades de masa: la
// equivalencia entre ellos no es transitiva.
var cpOracleValues = []nqeValue{
	nqeNumberValue("1", "1"),
	nqeNumberValue("1.4", "1.4"),
	nqeNumberValue("0.6", "0.6"),
	nqeNumberValue("1.44", "1.44"),
	nqeNumberValue("-1", "-1"),
	nqeNumberValue("-1.5", "-1.5"),
	nqeNumberValue("-2", "-2"),
	nqeQ("1 g", "1", "g", "1"),
	nqeQ("1.1 g", "1.1", "g", "1"),
	nqeQ("1.4 g", "1.4", "g", "1"),
	nqeQ("1100 mg", "1100", "mg", "1/1000"),
}

// cpLiteral escribe un valor del oráculo como literal FHIRPath.
func cpLiteral(v nqeValue) string {
	if v.kind == nqeQuantity {
		value, unit, _ := strings.Cut(v.name, " ")
		return value + " '" + unit + "'"
	}
	return v.name
}

// T3: listas al azar de 2 a 5 valores, como colecciones y como hijos de un
// objeto sin modelo, contra nqeCollectionEquivalent, que prueba todos los
// emparejamientos.
func TestCollectionEquivalenceMatchesTheExhaustiveOracle(t *testing.T) {
	// -1.5 a 0 lugares es -2: la mitad lejos del cero
	if nqeEquivalent(nqeNumberValue("-1", "-1"), nqeNumberValue("-1.5", "-1.5")) {
		t.Fatal("the oracle says -1 ~ -1.5")
	}
	cpCheck(t, `{"resourceType":"Basic"}`, "(-1)", "(-1.5)", false, "-1.5 is -2 at 0 places")

	r := rand.New(rand.NewPCG(45, 4))
	answers := map[bool]int{}
	for range 1500 {
		n := 2 + r.IntN(4)
		lv, rv := make([]nqeValue, 0, n), make([]nqeValue, 0, n)
		ll, rl := make([]string, 0, n), make([]string, 0, n)
		lj, rj := make([]string, 0, n), make([]string, 0, n)
		// Una clase de valor por par de listas, para que las dos respuestas
		// salgan a menudo
		pool := cpOracleValues[:4]
		switch r.IntN(3) {
		case 1:
			pool = cpOracleValues[4:7]
		case 2:
			pool = cpOracleValues[7:]
		}
		for range n {
			a, b := pool[r.IntN(len(pool))], pool[r.IntN(len(pool))]
			lv, rv = append(lv, a), append(rv, b)
			ll, rl = append(ll, cpLiteral(a)), append(rl, cpLiteral(b))
			lj, rj = append(lj, a.json), append(rj, b.json)
		}
		want := nqeCollectionEquivalent(lv, rv)
		answers[want]++
		resource := nqeResource("["+strings.Join(lj, ",")+"]", "["+strings.Join(rj, ",")+"]")
		for _, c := range []struct{ resource, expr string }{
			{`{"resourceType":"Basic"}`, cpList(ll) + " ~ " + cpList(rl)},
			{resource, "x ~ y"},
		} {
			got, err := evaluateMembership(nil, c.resource, c.expr)
			if err != nil || got != boolWant(want) {
				t.Fatalf("%s over %s = %s (%v), want %v", c.expr, c.resource, got, err, want)
			}
		}
	}
	if answers[true] < 200 || answers[false] < 200 {
		t.Fatalf("too few of one answer: %v", answers)
	}
}

// --- Revisión de código, ronda 1 ---

// §1 con un par no simétrico añadido: 273.1 'K' a la izquierda y 0 'Cel' a la
// derecha. Hacia delante 273.1 'K' no tiene pareja (K ~ Cel es false y no
// convierte a g): false. Cambiadas las colecciones: 1100 mg con 1.1 g, 1.4 g
// con 1 g (0 lugares) y 0 Cel con 273.1 K: true.
func TestCollectionEquivalenceWithASearchKeepsTheDirection(t *testing.T) {
	for _, l := range cpPermutations([]string{"1 'g'", "1.1 'g'", "273.1 'K'"}) {
		for _, r := range cpPermutations([]string{"1100 'mg'", "1.4 'g'", "0 'Cel'"}) {
			cpCheck(t, `{"resourceType":"Basic"}`, cpList(l), cpList(r), false, "273.1 K has no partner")
			cpCheck(t, `{"resourceType":"Basic"}`, cpList(r), cpList(l), true, "1100mg-1.1g, 1.4g-1g, 0Cel-273.1K")
		}
	}
}

package conformance

import (
	"fmt"
	"math/big"
	"strings"
	"testing"
)

// Plan 034 (FP-24, FP-25): sin modelo, un Quantity anidado en un valor complejo
// es equivalente igual en cualquier posición (hijo único o ítem de un arreglo)
// y en cualquier orden de los operandos. Los valores esperados salen de
// FHIRPath 3.0.0, no de correr el motor:
//   - Equivalence: "For complex types, equivalence requires all child properties
//     to be equivalent, recursively."
//   - Quantity Equivalence: un número contra una cantidad es una cantidad de
//     unidad '1'; "the dimensions of each quantity must be the same, but not
//     necessarily the unit".
//   - Equivalence, decimales: "Decimal: values must be equal, comparison is done
//     on values rounded to the precision of the least precise operand.
//     Trailing zeroes are not ignored". Quantity Equivalence aplica lo mismo al
//     valor de dos cantidades de la misma unidad; entre unidades distintas el
//     plan 043 (E1) lo decide: se convierte a la unidad menos granular y se
//     compara como Decimal, sin ceros finales, así que el oráculo decide todo
//     par (antes dejaba fuera el resto, como el plan 032).
//   - La equivalencia es simétrica por definición, así que el orden no la cambia.
//
// El oráculo de abajo es código propio del test: clasifica cada valor y aplica
// esas reglas con aritmética racional exacta, sin llamar al motor.

// nqeKind es la clase que el oráculo da a un valor.
type nqeKind int

const (
	nqeQuantity    nqeKind = iota // una cantidad: dimensión y magnitud en la unidad base
	nqeNumber                     // un número JSON
	nqeAdjudicated                // un objeto con solo "value": no es cantidad
	nqeText                       // una cadena de relleno
)

// nqeValue es un valor anidado, escrito en JSON, con su clase para el oráculo.
type nqeValue struct {
	name string
	json string
	kind nqeKind
	dim  string   // la dimensión de una cantidad
	unit string   // su unidad escrita; un número es de unidad "1"
	mag  *big.Rat // su magnitud en la unidad base de la dimensión, o el número
	// lugares decimales con que se escribe el valor; y qué fracción de la unidad
	// base es la unidad en que se escribe (la unidad menos granular manda)
	places int
	own    *big.Rat // el valor escrito, en su propia unidad
	step   *big.Rat
}

const nqeUCUM = "http://unitsofmeasure.org"

// nqePlaces cuenta los lugares decimales con que se escribe un número.
func nqePlaces(value string) int {
	// "Trailing zeroes after the decimal are ignored in determining precision"
	if _, frac, ok := strings.Cut(value, "."); ok {
		return len(strings.TrimRight(frac, "0"))
	}
	return 0
}

func nqeQ(name, value, unit, factor string) nqeValue {
	mag, _ := new(big.Rat).SetString(value)
	f, _ := new(big.Rat).SetString(factor)
	return nqeValue{
		name: name,
		json: fmt.Sprintf(`{"value":%s,"unit":%q,"system":%q,"code":%q}`, value, unit, nqeUCUM, unit),
		kind: nqeQuantity, dim: "mass", unit: unit, own: new(big.Rat).Set(mag), mag: mag.Mul(mag, f), places: nqePlaces(value), step: f,
	}
}

func nqeNumberValue(name, value string) nqeValue {
	mag, _ := new(big.Rat).SetString(value)
	return nqeValue{name: name, json: value, kind: nqeNumber, dim: "1", unit: "1", mag: mag, own: mag,
		places: nqePlaces(value), step: big.NewRat(1, 1)}
}

var nqeValues = []nqeValue{
	nqeQ("1 g", "1", "g", "1"),
	nqeQ("1000 mg", "1000", "mg", "1/1000"),
	nqeQ("2 g", "2", "g", "1"),
	nqeQ("1.1 g", "1.1", "g", "1"),
	nqeNumberValue("number 1", "1"),
	nqeNumberValue("number 1.0", "1.0"),
	{name: "1 unit '1'", json: `{"value":1,"code":"1"}`, kind: nqeQuantity, dim: "1", unit: "1",
		mag: big.NewRat(1, 1), own: big.NewRat(1, 1), step: big.NewRat(1, 1)},
	{name: "adjudication", json: `{"value":1}`, kind: nqeAdjudicated},
	// Sin código ni sistema, solo la unidad: sigue siendo una cantidad, de
	// longitud (1 cm), y no equivale a ninguna de las otras
	{name: "1 cm", json: `{"value":1,"unit":"cm"}`, kind: nqeQuantity, dim: "length", unit: "cm",
		mag: big.NewRat(1, 100), own: big.NewRat(1, 1), step: big.NewRat(1, 100)},
}

var nqeFiller = nqeValue{name: "filler", json: `"x"`, kind: nqeText}

// nqeRound redondea a n lugares decimales, la mitad hacia arriba; los valores
// de la tabla no caen en un empate.
func nqeRound(x *big.Rat, n int) *big.Rat {
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil))
	y := new(big.Rat).Mul(x, scale)
	floor := new(big.Int).Div(y.Num(), y.Denom())
	if new(big.Rat).Sub(y, new(big.Rat).SetInt(floor)).Cmp(big.NewRat(1, 2)) >= 0 {
		floor.Add(floor, big.NewInt(1))
	}
	return new(big.Rat).Quo(new(big.Rat).SetInt(floor), scale)
}

// nqeEquivalent es el oráculo para dos valores sueltos.
func nqeEquivalent(a, b nqeValue) bool {
	quantityLike := func(v nqeValue) bool { return v.kind == nqeQuantity || v.kind == nqeNumber }
	if !quantityLike(a) || !quantityLike(b) {
		// Un objeto que no es cantidad solo equivale a otro escrito igual; contra
		// un número es falso en los dos órdenes (CONFORMANCE.md: se compara como
		// el objeto que es)
		return a.kind == b.kind && a.json == b.json
	}
	// Quantity Equivalence: un número es una cantidad de unidad '1'
	if a.dim != b.dim {
		return false
	}
	if a.unit == b.unit {
		// Decimal: "rounded to the precision of the least precise operand"
		places := min(a.places, b.places)
		// "Trailing zeroes after the decimal are ignored in determining
		// precision": los valores escritos, en su propia unidad
		return nqeRound(a.own, places).Cmp(nqeRound(b.own, places)) == 0
	}
	if a.mag.Cmp(b.mag) == 0 {
		return true
	}
	// Unidades distintas (plan 043, E1): el otro valor se expresa en la unidad
	// menos granular, la de más tamaño o, a igual tamaño, la del operando
	// izquierdo; cada precisión es la de su valor en ella, sin ceros finales, y
	// los dos se redondean una vez
	coarse, fine := a, b
	if b.step.Cmp(a.step) > 0 {
		coarse, fine = b, a
	}
	converted := new(big.Rat).Mul(fine.own, new(big.Rat).Quo(fine.step, coarse.step))
	places := min(coarse.places, qeExactPlaces(converted))
	return nqeRound(coarse.own, places).Cmp(nqeRound(converted, places)) == 0
}

// nqeCollectionEquivalent compara dos colecciones: mismo largo y un
// emparejamiento uno a uno, en cualquier orden ("~ ... in any order"). Un hijo
// único es una colección de uno, y contra un ítem de un arreglo es equivalente
// (plan 034 §1, fila 2).
func nqeCollectionEquivalent(l, r []nqeValue) bool {
	if len(l) != len(r) {
		return false
	}
	used := make([]bool, len(r))
	var match func(i int) bool
	match = func(i int) bool {
		if i == len(l) {
			return true
		}
		for j := range r {
			if !used[j] && nqeEquivalent(l[i], r[j]) {
				used[j] = true
				if match(i + 1) {
					return true
				}
				used[j] = false
			}
		}
		return false
	}
	return match(0)
}

// nqePosition escribe un valor en una posición: hijo único, arreglo de uno, o
// arreglo de dos con el relleno antes o después.
type nqePosition struct {
	name  string
	write func(v nqeValue) string
	items func(v nqeValue) []nqeValue
}

var nqePositions = []nqePosition{
	{"single child", func(v nqeValue) string { return v.json }, func(v nqeValue) []nqeValue { return []nqeValue{v} }},
	{"array of one", func(v nqeValue) string { return "[" + v.json + "]" }, func(v nqeValue) []nqeValue { return []nqeValue{v} }},
	{"array of two, value first", func(v nqeValue) string { return "[" + v.json + "," + nqeFiller.json + "]" },
		func(v nqeValue) []nqeValue { return []nqeValue{v, nqeFiller} }},
	{"array of two, value last", func(v nqeValue) string { return "[" + nqeFiller.json + "," + v.json + "]" },
		func(v nqeValue) []nqeValue { return []nqeValue{nqeFiller, v} }},
}

func nqeResource(left, right string) string {
	return `{"resourceType":"Basic","code":{"text":"c"},"x":{"a":` + left + `},"y":{"a":` + right + `}}`
}

// TestNestedQuantityEquivalenceWithoutAModel: cada par de valores, en cada par
// de posiciones y en los dos órdenes, contra el oráculo.
func TestNestedQuantityEquivalenceWithoutAModel(t *testing.T) {
	for _, lp := range nqePositions {
		for _, rp := range nqePositions {
			t.Run(lp.name+" against "+rp.name, func(t *testing.T) {
				for _, l := range nqeValues {
					for _, r := range nqeValues {
						want := boolWant(nqeCollectionEquivalent(lp.items(l), rp.items(r)))
						resource := nqeResource(lp.write(l), rp.write(r))
						for _, expr := range []string{"x ~ y", "y ~ x"} {
							// x ~ y es l contra r; y ~ x es r contra l, y la
							// equivalencia es simétrica, así que el esperado es el mismo
							got, err := evaluateMembership(nil, resource, expr)
							if err != nil {
								t.Fatalf("%s over %s: %v", expr, resource, err)
							}
							if got != want {
								t.Errorf("%s: %s as %s against %s as %s = %s, want %s (FHIRPath 3.0.0 Equivalence, Quantity Equivalence; plan 034 §2)",
									expr, l.name, lp.name, r.name, rp.name, got, want)
							}
						}
					}
				}
			})
		}
	}
}

// TestNestedQuantityEquivalenceIsSymmetric: el resultado bruto de un par es el
// mismo en los dos órdenes, sin modelo y con R4, R4B y R5. Con un modelo los
// hijos de una extensión se tipan por su nombre, valueQuantity, así que ahí se
// comparan las cantidades; sin modelo, todos los valores y posiciones.
func TestNestedQuantityEquivalenceIsSymmetric(t *testing.T) {
	t.Run("without a model", func(t *testing.T) {
		for _, lp := range nqePositions {
			for _, rp := range nqePositions {
				for _, l := range nqeValues {
					for _, r := range nqeValues {
						forward, err1 := evaluateMembership(nil, nqeResource(lp.write(l), rp.write(r)), "x ~ y")
						backward, err2 := evaluateMembership(nil, nqeResource(lp.write(l), rp.write(r)), "y ~ x")
						if err1 != nil || err2 != nil {
							t.Fatalf("errors: %v, %v", err1, err2)
						}
						if forward != backward {
							t.Errorf("%s as %s against %s as %s: x ~ y = %s, y ~ x = %s",
								l.name, lp.name, r.name, rp.name, forward, backward)
						}
					}
				}
			}
		}
	})
	for _, model := range symmetryModels {
		t.Run(model.name, func(t *testing.T) {
			for _, l := range nqeValues {
				for _, r := range nqeValues {
					if l.kind != nqeQuantity || r.kind != nqeQuantity {
						continue
					}
					resource := `{"resourceType":"Basic","code":{"text":"c"},"extension":[` +
						`{"url":"u","valueQuantity":` + l.json + `},{"url":"u","valueQuantity":` + r.json + `}]}`
					forward, err1 := evaluateMembership(model.model, resource, "extension[0] ~ extension[1]")
					backward, err2 := evaluateMembership(model.model, resource, "extension[1] ~ extension[0]")
					if err1 != nil || err2 != nil {
						t.Fatalf("errors: %v, %v", err1, err2)
					}
					want := boolWant(nqeEquivalent(l, r))
					if forward != backward || forward != want {
						t.Errorf("%s against %s: forward %s, backward %s, want %s", l.name, r.name, forward, backward, want)
					}
				}
			}
		})
	}
}

// TestNestedQuantityEquivalenceHeadlines: las siete filas del plan §1 escritas a
// mano, con el valor esperado después del arreglo, para que un error del
// oráculo no pase inadvertido.
func TestNestedQuantityEquivalenceHeadlines(t *testing.T) {
	const resource = `{"resourceType":"Basic","code":{"text":"c"},` +
		`"x":{"a":{"value":1,"unit":"g"}},"y":{"a":{"value":1000,"unit":"mg"}},` +
		`"z":{"a":[{"value":1000,"unit":"mg"}]},"z1":{"a":[{"value":1,"unit":"g"}]},` +
		`"n":{"q":1},"nq":{"a":1},"m":{"q":{"value":1,"code":"1"}},"na":{"q":[1]},"ma":{"q":[{"value":1,"code":"1"}]},` +
		`"adj":{"q":{"value":1}},"adja":{"q":[{"value":1}]},` +
		`"e1":{"q":{"value":1,"unit":"g"}},"e2":{"q":{"\u0076alue":1,"unit":"g"}},` +
		`"e1a":{"q":[{"value":1,"unit":"g"}]},"e2a":{"q":[{"\u0076alue":1,"unit":"g"}]},` +
		`"ra":{"q":[{"value":1,"unit":"g"},{"value":1,"unit":"g"}]},` +
		`"rb":{"q":[{"value":1000,"unit":"mg"},{"value":2,"unit":"g"}]},` +
		`"rc":{"q":[{"value":1000,"unit":"mg"},{"value":1000,"unit":"mg"}]},` +
		`"r1":{"q":[{"value":1,"unit":"g"}]},"r11":{"q":[{"value":1.1,"unit":"g"}]},` +
		`"u1":{"q":{"value":1,"unit":"g"}},"u2":{"q":{"value":1,"\u0075nit":"g"}},"u1a":{"q":[{"value":1,"unit":"g"}]},"u2a":{"q":[{"value":1,"\u0075nit":"g"}]},` +
		`"bx":{"q":{"value":0,"unit":"g"}},"by":{"q":{"value":1e-1001,"unit":"g"}},` +
		`"ue":{"q":{"value":1000,"\u0075nit":"mg"}},"uea":{"q":[{"value":1000,"\u0075nit":"mg"}]},` +
		`"ea":{"q":{"value":1,"unit":"g"}},"eb":{"q":{"\u0076alue":1000,"unit":"mg"}},"eba":{"q":[{"\u0076alue":1000,"unit":"mg"}]},` +
		`"ec":{"q":{"\u0076alue":1,"unit":"g"}},"me":{"q":{"\u0076alue":1,"code":"1"}},"mea":{"q":[{"\u0076alue":1,"code":"1"}]},` +
		`"mg1":{"q":{"value":1000,"unit":"mg"}},"mg14":{"q":{"value":1400,"unit":"mg"}},` +
		`"g10":{"q":{"value":1.0,"unit":"g"}},"g14":{"q":{"value":1.4,"unit":"g"}},` +
		`"cel":{"q":{"value":1.5,"code":"Cel"}},"kel":{"q":{"value":274.6,"code":"K"}},` +
		`"cela":{"q":[{"value":1.5,"code":"Cel"}]},"kela":{"q":[{"value":274.6,"code":"K"}]}}`
	const (
		citeQ     = `FHIRPath 3.0.0 Quantity Equivalence: "the dimensions of each quantity must be the same, but not necessarily the unit"; plan 034 §1`
		citeNum   = `FHIRPath 3.0.0 Quantity Equivalence: a number is a quantity of unit '1'; plan 034 §1`
		citeEsc   = `RFC 8259: "\u0076alue" is the key "value"; FHIRPath 3.0.0 Equivalence: child properties equivalent, recursively; plan 034 review round 1`
		citePair  = `FHIRPath 3.0.0 Equivalence: collections pair item to item, each item once ("~" between collections); plan 034 review round 1`
		citeRound = `FHIRPath 3.0.0 Equivalence, decimals: rounded to the precision of the least precise operand; plan 034 review round 1`
		citeTie   = `FHIRPath 3.0.0 Quantity Equivalence: "choose the unit of the operator's left argument"; plan 034 review round 1`
		citeAdj   = `FHIRPath 3.0.0 Equivalence, complex types: an object that is no Quantity compares as the object it is; plan 034 §2`
	)
	cases := []luCase{
		// Fila 1: hijo único contra hijo único (ya era verdadera)
		{"x ~ y", "[true]", false, citeQ},
		{"y ~ x", "[true]", false, citeQ},
		// Fila 2: hijo único contra ítem de un arreglo (ya era verdadera)
		{"x ~ z1", "[true]", false, citeQ},
		{"z1 ~ x", "[true]", false, citeQ},
		// Fila 3 (FP-24): ítem de un arreglo contra ítem de un arreglo
		{"z ~ z1", "[true]", false, citeQ},
		{"z1 ~ z", "[true]", false, citeQ},
		// Fila 4 (FP-25): número contra objeto Quantity, en los dos órdenes
		{"n ~ m", "[true]", false, citeNum},
		{"m ~ n", "[true]", false, citeNum},
		// Fila 5 (FP-25): el mismo par, cada uno en un arreglo
		{"na ~ ma", "[true]", false, citeNum},
		{"ma ~ na", "[true]", false, citeNum},
		// Fila 6 (FP-25): número suelto contra un arreglo de un Quantity
		{"n ~ ma", "[true]", false, citeNum},
		{"ma ~ n", "[true]", false, citeNum},
		// Un número contra una cantidad que no es de unidad '1' no es equivalente
		{"nq ~ x", "[false]", false, `FHIRPath 3.0.0 Quantity Equivalence: dimensions differ ('1' against mass)`},
		{"x ~ nq", "[false]", false, `FHIRPath 3.0.0 Quantity Equivalence: dimensions differ ('1' against mass)`},
		// Una adjudicación contra un número: falso en los dos órdenes
		{"n ~ adj", "[false]", false, citeAdj},
		{"adj ~ n", "[false]", false, citeAdj},
		{"na ~ adja", "[false]", false, citeAdj},
		{"adja ~ na", "[false]", false, citeAdj},
		// Una clave escrita con un escape (RFC 8259: \u0076 es "v") es la misma
		// clave; la Quantity se lee igual en las dos escrituras, en los dos órdenes
		{"e1 ~ e2", "[true]", false, citeEsc},
		{"e2 ~ e1", "[true]", false, citeEsc},
		{"e1a ~ e2a", "[true]", false, citeEsc},
		{"e2a ~ e1a", "[true]", false, citeEsc},
		{"e1 ~ e2a", "[true]", false, citeEsc},
		{"e2a ~ e1", "[true]", false, citeEsc},
		// Una clave con un escape se lee como cantidad en cualquier posición, con
		// unidades distintas y contra un número, en los dos órdenes (RFC 8259;
		// plan 034: la misma respuesta en cada posición)
		// Con la clave de la unidad escrita con un escape solo un lado se lee como
		// cantidad por su tipo; los dos objetos se comparan entonces como el objeto
		// que son, hijo por hijo, y las claves son las mismas
		{"u1 ~ u2", "[true]", false, citeEsc},
		{"u2 ~ u1", "[true]", false, citeEsc},
		{"u1a ~ u2a", "[true]", false, citeEsc},
		{"u2a ~ u1a", "[true]", false, citeEsc},
		// 1 g contra 1000 mg con la clave de la unidad escrita con un escape: la
		// misma cantidad en cualquier posición y orden (RFC 8259)
		{"e1 ~ ue", "[true]", false, citeEsc},
		{"ue ~ e1", "[true]", false, citeEsc},
		{"e1a ~ uea", "[true]", false, citeEsc},
		{"uea ~ e1a", "[true]", false, citeEsc},
		{"e1 ~ uea", "[true]", false, citeEsc},
		{"uea ~ e1", "[true]", false, citeEsc},
		// 0 contra 1e-1001: el segundo valor excede los dígitos de un Decimal, así
		// que solo el primero se lee como cantidad; hijo por hijo, los dos valores
		// redondean a cero a la precisión del operando menos preciso (FHIRPath
		// 3.0.0 Equivalence, decimales)
		{"bx ~ by", "[true]", false, citeRound},
		{"by ~ bx", "[true]", false, citeRound},
		{"ea ~ eb", "[true]", false, citeEsc},
		{"eb ~ ea", "[true]", false, citeEsc},
		{"ea ~ eba", "[true]", false, citeEsc},
		{"eba ~ ea", "[true]", false, citeEsc},
		{"e1a ~ eba", "[true]", false, citeEsc},
		{"eba ~ e1a", "[true]", false, citeEsc},
		{"eb ~ ec", "[true]", false, citeEsc},
		{"ec ~ eb", "[true]", false, citeEsc},
		{"eba ~ ec", "[true]", false, citeEsc},
		{"n ~ me", "[true]", false, citeEsc},
		{"me ~ n", "[true]", false, citeEsc},
		{"na ~ mea", "[true]", false, citeEsc},
		{"mea ~ na", "[true]", false, citeEsc},
		{"n ~ mea", "[true]", false, citeEsc},
		{"mea ~ n", "[true]", false, citeEsc},
		// Decimales: "Trailing zeroes after the decimal are ignored in determining
		// precision", así que 1000 mg tiene precisión 0 y 1.0 g también
		{"mg1 ~ mg14", "[false]", false, citeRound},
		{"mg14 ~ mg1", "[false]", false, citeRound},
		{"g10 ~ g14", "[true]", false, citeRound},
		{"g14 ~ g10", "[true]", false, citeRound},
		// Cada ítem de la izquierda se empareja con uno distinto de la derecha:
		// [1 g, 1 g] no equivale a [1000 mg, 2 g], y sí a [1000 mg, 1000 mg]
		{"ra ~ rb", "[false]", false, citePair},
		{"rb ~ ra", "[false]", false, citePair},
		{"ra ~ rc", "[true]", false, citePair},
		{"rc ~ ra", "[true]", false, citePair},
		// Redondeo al decimal menos preciso: 1 g ~ 1.1 g, también dentro de arreglos
		{"r1 ~ r11", "[true]", false, citeRound},
		{"r11 ~ r1", "[true]", false, citeRound},
		// Desempate de la unidad de la izquierda, que el texto manda ("choose the
		// unit of the operator's left argument", en una pareja sin factor de
		// conversión): 1.5 Cel ~ 274.6 K es verdadero y al revés falso, como un
		// hijo único y como el único ítem de un arreglo, y lo fija
		// TestObjectEqualityKeepsTheDirectionsOfItsChildren
		{"cel ~ kel", "[true]", false, citeTie},
		{"kel ~ cel", "[false]", false, citeTie},
		{"cela ~ kela", "[true]", false, citeTie},
		{"kela ~ cela", "[false]", false, citeTie},
		// Fila 7 (FP-26, arreglada por 031): sin factor ni paso constante, no equivale
		{"(1 'B') ~ (14 '1')", "[false]", false, `FHIRPath 3.0.0 Quantity Equivalence: units that do not convert are not equivalent; plan 031 §5`},
		{"(14 '1') ~ (1 'B')", "[false]", false, `FHIRPath 3.0.0 Quantity Equivalence: units that do not convert are not equivalent; plan 031 §5`},
	}
	// Las filas de hijos anidados solo valen sin modelo: con uno, `a` y `q` no
	// son hijos de Basic. La fila 7 no depende del modelo.
	for _, c := range cases {
		got, err := evaluateMembership(nil, resource, c.expr)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s = %s, want %s (%s)", c.expr, got, c.want, c.note)
		}
	}
	runLuCases(t, resource, cases[len(cases)-2:])
}

// TestNestedQuantityEquivalenceWithAModel: la prueba de control con Extension del
// plan §1. Con un modelo se compara cada hijo por su tipo, y el resultado no
// cambia con el arreglo: valueQuantity de 1 g contra 1000 mg es equivalente en
// los dos órdenes, y valueInteger contra valueQuantity no lo es porque el
// nombre del hijo difiere.
func TestNestedQuantityEquivalenceWithAModel(t *testing.T) {
	resource := `{"resourceType":"Basic","code":{"text":"c"},"extension":[` +
		`{"url":"u","valueQuantity":{"value":1,"unit":"g","system":"` + nqeUCUM + `","code":"g"}},` +
		`{"url":"u","valueQuantity":{"value":1000,"unit":"mg","system":"` + nqeUCUM + `","code":"mg"}},` +
		`{"url":"u","valueInteger":1},` +
		`{"url":"u","valueQuantity":{"value":1,"code":"1"}}]}`
	const (
		citeQ = `FHIRPath 3.0.0 Quantity Equivalence: same dimension, equal value; plan 034 §1 (control)`
		citeN = `FHIRPath 3.0.0 Equivalence, complex types: the child names differ (valueInteger, valueQuantity); plan 034 §1 (control)`
	)
	cases := []luCase{
		{"extension[0] ~ extension[1]", "[true]", false, citeQ},
		{"extension[1] ~ extension[0]", "[true]", false, citeQ},
		{"extension[2] ~ extension[0]", "[false]", false, citeN},
		{"extension[0] ~ extension[2]", "[false]", false, citeN},
		{"extension[2] ~ extension[3]", "[false]", false, citeN},
		{"extension[3] ~ extension[2]", "[false]", false, citeN},
	}
	for _, mode := range symmetryModels {
		t.Run(mode.name, func(t *testing.T) {
			for _, c := range cases {
				got, err := evaluateMembership(mode.model, resource, c.expr)
				if err != nil {
					t.Errorf("%s: %v", c.expr, err)
					continue
				}
				if got != c.want {
					t.Errorf("%s = %s, want %s (%s)", c.expr, got, c.want, c.note)
				}
			}
		})
	}
}

// TestNestedQuantityEquivalenceFollowsTheTopLevel: el plan 034 promete la misma
// respuesta en cada posición, así que un par de cantidades de unidades
// distintas, anidado como hijo único o como ítem de un arreglo, da lo que da `~`
// entre los mismos literales, en el mismo orden. Esa relación metamórfica es una
// revisión de simetría y de ruta; no fija ningún valor. Cada par lleva además su
// respuesta propia, escrita a mano con la regla E1 del plan 043 (se convierte a
// la unidad menos granular; la precisión de cada valor, sin ceros finales, es la
// de su valor ahí; se redondean los dos una vez), y se exige igual en el nivel
// superior y anidada (plan 043, F2). Un par que cambia: 1.1 g ~ 1000 mg.
func TestNestedQuantityEquivalenceFollowsTheTopLevel(t *testing.T) {
	pairs := []struct {
		why            string
		lv, lu, rv, ru string
		want           bool
	}{
		{"g; 1 (0), 1000 mg = 1 g (0); 0 places; 1 vs 1", "1", "g", "1000", "mg", true},
		{"g; 4 (0), 4040 mg = 4.04 g (2); 0 places; 4 vs 4", "4", "g", "4040", "mg", true},
		{"g; 1.1 (1), 1000 mg = 1 g (0); 0 places; 1 vs 1 (was false: 1000 mg was given to the milligram)", "1.1", "g", "1000", "mg", true},
		{"g; 1 (0), 1400 mg = 1.4 g (1); 0 places; 1 vs 1", "1", "g", "1400", "mg", true},
		{"g; 2 (0), 1000 mg = 1 g (0); 0 places; 2 vs 1", "2", "g", "1000", "mg", false},
		{"cm; 1 (0), 10 mm = 1 cm (0); 0 places; 1 vs 1", "1", "cm", "10", "mm", true},
		{"m; 2.4 (1), 200 cm = 2 m (0); 0 places; 2 vs 2 (was false)", "2.4", "m", "200", "cm", true},
		{"m; 2.6 (1), 200 cm = 2 m (0); 0 places; 3 vs 2", "2.6", "m", "200", "cm", false},
		{"kg; 1.501 (3), 1500 g = 1.5 kg (1); 1 place; 1.5 vs 1.5 (was false)", "1.501", "kg", "1500", "g", true},
		{"g; 4.041 (3), 4040 mg = 4.04 g (2); 2 places; 4.04 vs 4.04 (was false)", "4.041", "g", "4040", "mg", true},
		{"g; 1.1 (1), 1001 mg = 1.001 g (3); 1 place; 1.1 vs 1.0", "1.1", "g", "1001", "mg", false},
		{"g; 4 (0), 4600 mg = 4.6 g (1); 0 places; 4 vs 5", "4", "g", "4600", "mg", false},
		{"g; 1.0 = 1 (0), 1400 mg = 1.4 g (1); 0 places; 1 vs 1", "1.0", "g", "1400", "mg", true},
	}
	object := func(v, u string) string {
		return fmt.Sprintf(`{"value":%s,"unit":%q,"system":%q,"code":%q}`, v, u, nqeUCUM, u)
	}
	for _, pair := range pairs {
		// la respuesta es simétrica por definición en cada par de la tabla (las
		// unidades no empatan): el mismo esperado en los dos órdenes
		for _, forward := range []bool{true, false} {
			lv, lu, rv, ru := pair.lv, pair.lu, pair.rv, pair.ru
			if !forward {
				lv, lu, rv, ru = rv, ru, lv, lu
			}
			top, err := evaluateMembership(nil, `{"resourceType":"Basic"}`, fmt.Sprintf("%s '%s' ~ %s '%s'", lv, lu, rv, ru))
			if err != nil {
				t.Fatal(err)
			}
			if top != boolWant(pair.want) {
				t.Errorf("%s %s ~ %s %s at the top level = %s, want %v (%s)", lv, lu, rv, ru, top, pair.want, pair.why)
			}
			for _, position := range nqePositions[:2] {
				resource := nqeResource(position.write(nqeValue{json: object(lv, lu)}), position.write(nqeValue{json: object(rv, ru)}))
				got, err := evaluateMembership(nil, resource, "x ~ y")
				if err != nil {
					t.Fatal(err)
				}
				if got != boolWant(pair.want) {
					t.Errorf("%s %s ~ %s %s as %s = %s, want %v (%s)", lv, lu, rv, ru, position.name, got, pair.want, pair.why)
				}
				if got != top {
					t.Errorf("%s %s ~ %s %s as %s = %s, the top level says %s", lv, lu, rv, ru, position.name, got, top)
				}
			}
		}
	}
	// Los hechos, como valores literales, con la derivación a mano
	literals := []luCase{
		{"4 'g' ~ 4040 'mg'", "[true]", false, "Quantity Equivalence: 4040 mg is 4.04 g, rounded to the precision of 4 g"},
		{"4040 'mg' ~ 4 'g'", "[true]", false, "Quantity Equivalence: 4040 mg is 4.04 g, rounded to the precision of 4 g"},
		{"1.1 'g' ~ 1000 'mg'", "[true]", false, "plan 043 E1: 1000 mg is 1 g, no trailing zeroes (0 places); 1.1 g at 0 places is 1"},
		{"1000 'mg' ~ 1.1 'g'", "[true]", false, "plan 043 E1: 1000 mg is 1 g, no trailing zeroes (0 places); 1.1 g at 0 places is 1"},
	}
	for _, c := range literals {
		got, err := evaluateMembership(nil, `{"resourceType":"Basic"}`, c.expr)
		if err != nil || got != c.want {
			t.Errorf("%s = %s (%v), want %s (%s)", c.expr, got, err, c.want, c.note)
		}
	}
}

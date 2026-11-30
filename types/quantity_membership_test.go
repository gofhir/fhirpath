package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/buger/jsonparser"
)

// Plan 027, criterio 2: las operaciones de conjunto que pasan por el índice
// deciden dos elementos como =, con el índice y sin él. Los valores esperados
// salen de la regla del plan (D1 A y D2 A), no de correr el motor: FHIRPath 3.0.0,
// "items are considered duplicates if and only if the equals (=) operator
// returns true".

var (
	qmBigA   = object(`{"value":1e1000,"unit":"mg","id":"a"}`)
	qmBigB   = object(`{"value":1e1000,"unit":"mg","id":"b"}`)
	qmMoneyA = object(`{"value":10,"currency":"USD","id":"a"}`)
	qmMoneyB = object(`{"value":10.0,"currency":"USD","id":"b"}`)
	qmMoneyC = object(`{"value":10,"currency":"USD","id":"c"}`)
	qmMgA    = object(`{"value":1,"unit":"mg","id":"a"}`)
	qmMgB    = object(`{"value":1000,"unit":"ug","id":"b"}`)
)

// withIndexFrom corre fn con el umbral del índice dado.
func withIndexFrom(t *testing.T, from int, fn func()) {
	t.Helper()
	saved := indexFrom
	indexFrom = from
	defer func() { indexFrom = saved }()
	fn()
}

func qmFillers(n int) Collection {
	out := make(Collection, n)
	for i := range out {
		out[i] = NewString(fmt.Sprintf("filler-%d", i))
	}
	return out
}

// qmCollections arma dos colecciones de n elementos: n-3 cadenas, con d de las
// de c que no están en other, y al final tres elementos que son iguales uno a
// uno por =, con ids distintos. El Money de c lleva la clave currency escrita
// con un escape unicode.
func qmCollections(n int) (c, other Collection, d int) {
	l := n - 3
	d = l/4 + 1
	f := qmFillers(l + d)
	c = append(append(Collection{}, f[:l]...), qmBigB, qmMoneyC, qmMgB)
	other = append(append(Collection{}, f[d:l+d]...), qmBigA, qmMoneyA, qmMgA)
	return c, other, d
}

func TestSetOperationsOverQuantitiesAndMoneyThroughTheIndex(t *testing.T) {
	for _, from := range []int{32, 8} {
		withIndexFrom(t, from, func() {
			for _, n := range []int{from - 1, from, from + 8} {
				t.Run(fmt.Sprintf("indexFrom=%d/n=%d", from, n), func(t *testing.T) {
					c, other, d := qmCollections(n)
					overlap := n - 3 - d
					checkSetOperations(t, "specials", c, other)

					// Los tres del final de c están en other, y al revés (D1 A, D2 A,
					// y 1 mg = 1000 ug)
					if got, want := len(c.Intersect(other)), overlap+3; got != want {
						t.Errorf("Intersect has %d items, want %d", got, want)
					}
					if got, want := len(c.Exclude(other)), d; got != want {
						t.Errorf("Exclude has %d items, want %d", got, want)
					}
					if got, want := len(c.Union(other)), n+d; got != want {
						t.Errorf("Union has %d items, want %d", got, want)
					}
					if got, want := len(c.Combine(other).Distinct()), n+d; got != want {
						t.Errorf("Distinct has %d items, want %d", got, want)
					}
					if c.Combine(other).IsDistinct() {
						t.Error("IsDistinct is true for a collection with duplicates")
					}
					// Los de c que son de other, y los tres especiales
					sub := append(append(Collection{}, c[d:n-3]...), c[n-3:]...)
					if !sub.SubsetOf(other) || !other.SupersetOf(sub) {
						t.Error("the specials are not a subset of the other side")
					}
					if c.SubsetOf(other) {
						t.Error("c is a subset of other, but its first fillers are not in it")
					}

					// Dos elementos iguales por = entre n-2 cadenas distintas
					f := qmFillers(n - 2)
					for _, pair := range [][2]Value{{qmBigA, qmBigB}, {qmMoneyA, qmMoneyB}, {qmMoneyA, qmMoneyC}, {qmMgA, qmMgB}} {
						dup := append(append(Collection{}, f...), pair[0], pair[1])
						if dup.IsDistinct() {
							t.Errorf("%s and %s are duplicates, but the collection of %d is distinct", pair[0].String(), pair[1].String(), n)
						}
						if got, want := len(dup.Distinct()), n-1; got != want {
							t.Errorf("Distinct of %s and %s has %d items, want %d", pair[0].String(), pair[1].String(), got, want)
						}
						checkSetOperations(t, "duplicates", dup, Collection{pair[1]})
						if got, want := len(dup.Union(Collection{pair[1]})), n-1; got != want {
							t.Errorf("Union with %s has %d items, want %d", pair[1].String(), got, want)
						}
					}
				})
			}
		})
	}
}

// qmWritings son escrituras de Quantity y Money de FHIR: la misma cantidad con
// otro id, otra unidad, otro texto de unidad, otro orden de claves y un
// comparador, y Money con otro id, otra escritura del monto y la clave
// currency escrita con escape. Quedan fuera las unidades de calendario, cuyo =
// no es transitivo (plan 027, A2).
var qmWritings = []string{
	`{"value":1,"unit":"mg","id":"a"}`, `{"value":1,"unit":"mg","id":"b"}`, `{"value":1,"unit":"mg"}`,
	`{"value":1000,"unit":"ug"}`, `{"value":0.001,"unit":"g"}`, `{"value":1.0,"unit":"milligram","system":"http://unitsofmeasure.org","code":"mg"}`,
	`{"code":"mg","system":"http://unitsofmeasure.org","unit":"mg","value":1}`, `{"value":1,"unit":"mg","comparator":"<"}`,
	`{"value":2,"unit":"mg"}`, `{"value":1,"unit":"cm"}`, `{"value":1,"unit":"s"}`, `{"value":1}`, `{"value":1,"id":"z"}`,
	`{"value":1e1000,"unit":"mg","id":"a"}`, `{"value":1e1000,"unit":"mg","id":"b"}`, `{"value":1e1000,"unit":"g"}`,
	`{"value":2e1000,"unit":"mg"}`, `{"value":1e1000}`,
	`{"value":10,"currency":"USD"}`, `{"value":10,"currency":"USD","id":"a"}`, `{"value":10.0,"currency":"USD","id":"b"}`,
	`{"value":1e1,"currency":"USD"}`, `{"value":10,"currency":"USD","id":"c"}`, `{"value":10,"currency":"EUR"}`,
	`{"value":11,"currency":"USD"}`,
}

// TestQuantityAndMoneyObjectsAreSymmetricAndTransitive: entre las escrituras de
// arriba, = es simétrica y transitiva (plan 027, la regla del §3 no agrega una
// asimetría propia), y la pertenencia y las operaciones de conjunto responden lo
// que =.
func TestQuantityAndMoneyObjectsAreSymmetricAndTransitive(t *testing.T) {
	n := len(qmWritings)
	objects := make([]*ObjectValue, n)
	for i, w := range qmWritings {
		objects[i] = object(w)
	}
	eq := make([][]bool, n)
	for i := range eq {
		eq[i] = make([]bool, n)
		for j := range n {
			eq[i][j] = objects[i].Equal(objects[j])
		}
	}
	var equal int
	for i := range n {
		if !eq[i][i] && !object(qmWritings[i]).Equal(objects[i]) {
			t.Errorf("%s is not equal to itself", qmWritings[i])
		}
		for j := range n {
			if eq[i][j] {
				equal++
			}
			if eq[i][j] != eq[j][i] {
				t.Errorf("%s = %s is %v, the reverse %v", qmWritings[i], qmWritings[j], eq[i][j], eq[j][i])
			}
			// Pertenencia y operaciones de conjunto, como =
			one, two := Collection{objects[i]}, Collection{objects[j]}
			if got := one.Contains(objects[j]); got != eq[j][i] && got != eq[i][j] {
				t.Errorf("%s contains %s is %v, but = says %v", qmWritings[i], qmWritings[j], got, eq[i][j])
			}
			if got, want := len(one.Union(two)) == 1, eq[i][j]; got != want {
				t.Errorf("(%s | %s).count() = 1 is %v, but = says %v", qmWritings[i], qmWritings[j], got, want)
			}
			if got := one.Intersect(two).Count() == 1; got != eq[j][i] {
				t.Errorf("%s intersect %s is %v, but = says %v", qmWritings[i], qmWritings[j], got, eq[j][i])
			}
			if got := one.Exclude(two).Empty(); got != eq[j][i] {
				t.Errorf("%s exclude %s is %v, but = says %v", qmWritings[i], qmWritings[j], got, eq[j][i])
			}
			for k := range n {
				if eq[i][j] && eq[j][k] && !eq[i][k] {
					t.Errorf("%s = %s and %s = %s, but %s = %s is false", qmWritings[i], qmWritings[j], qmWritings[j], qmWritings[k], qmWritings[i], qmWritings[k])
				}
			}
		}
	}
	if equal < 3*n {
		t.Errorf("only %d equal pairs: the sweep tests too little", equal)
	}
}

// TestObjectEqualityOfQuantitiesAndMoney: ObjectValue.Equal entre dos objetos
// que se leen como cantidad, entre dos Quantity más allá de la cota (D1 A) y
// entre dos Money (D2 A) decide como =; lo demás sigue por el JSON.
func TestObjectEqualityOfQuantitiesAndMoney(t *testing.T) {
	tests := []struct {
		name, a, b string
		want       bool
	}{
		{"the id does not count", qmWritings[0], qmWritings[1], true},
		{"mg and ug", qmWritings[2], qmWritings[3], true},
		{"mg and g", qmWritings[2], qmWritings[4], true},
		{"the unit text does not count", qmWritings[2], qmWritings[5], true},
		{"the order of the keys does not count", qmWritings[5], qmWritings[6], true},
		{"the comparator is not read", qmWritings[2], qmWritings[7], true},
		{"another value", qmWritings[2], qmWritings[8], false},
		{"another dimension", qmWritings[9], qmWritings[10], false},
		{"overflowing, the same value and unit", qmWritings[13], qmWritings[14], true},
		{"overflowing, another unit", qmWritings[13], qmWritings[15], false},
		{"overflowing, another value", qmWritings[13], qmWritings[16], false},
		{"overflowing against a value in range", qmWritings[13], qmWritings[2], false},
		{"Money, the id does not count", qmWritings[19], qmWritings[20], true},
		{"Money, the amount written another way", qmWritings[18], qmWritings[21], true},
		{"Money, an escaped key", qmWritings[19], qmWritings[22], true},
		{"Money, another currency", qmWritings[18], qmWritings[23], false},
		{"Money, another amount", qmWritings[18], qmWritings[24], false},
		{"a Money against a Quantity", qmWritings[18], `{"value":10,"unit":"mg"}`, false},
	}
	for _, tt := range tests {
		a, b := object(tt.a), object(tt.b)
		if got := a.Equal(b); got != tt.want {
			t.Errorf("%s: %s = %s is %v, want %v", tt.name, tt.a, tt.b, got, tt.want)
		}
		if got := b.Equal(a); got != tt.want {
			t.Errorf("%s: %s = %s is %v, want %v", tt.name, tt.b, tt.a, got, tt.want)
		}
	}
}

// Plan 027, ronda 1 (R1b y R1c): pares que = iguala por su JSON aunque uno no
// se lea como Money o cantidad, y claves escapadas. El índice, el recorrido y
// Equal deben responder lo mismo, en los dos órdenes, con la colección por
// encima y por debajo del umbral del índice.
func checkPairThroughIndexAndScan(t *testing.T, a, b *ObjectValue, wantEqual bool) {
	t.Helper()
	if got := a.Equal(b); got != wantEqual {
		t.Errorf("%s Equal %s = %v, want %v", a.String(), b.String(), got, wantEqual)
	}
	if got := b.Equal(a); got != wantEqual {
		t.Errorf("%s Equal %s = %v, want %v", b.String(), a.String(), got, wantEqual)
	}
	if got := (Collection{b}).Contains(a); got != wantEqual {
		t.Errorf("{%s}.Contains(%s) = %v, want %v", b.String(), a.String(), got, wantEqual)
	}
	if got := (Collection{a}).Contains(b); got != wantEqual {
		t.Errorf("{%s}.Contains(%s) = %v, want %v", a.String(), b.String(), got, wantEqual)
	}
	for _, from := range []int{8, 1 << 30} {
		withIndexFrom(t, from, func() {
			for _, n := range []int{4, 40} {
				f := qmFillers(n)
				for _, pair := range [][2]*ObjectValue{{a, b}, {b, a}} {
					dup := append(append(Collection{}, f...), pair[0], pair[1])
					want := n + 2
					if wantEqual {
						want = n + 1
					}
					if got := len(dup.Distinct()); got != want {
						t.Errorf("indexFrom=%d n=%d: Distinct of %s and %s has %d items, want %d", from, n, pair[0].String(), pair[1].String(), got, want)
					}
					if got := len(dup.Intersect(Collection{pair[1]})); (got == 1) != wantEqual {
						t.Errorf("indexFrom=%d n=%d: Intersect with %s keeps %d", from, n, pair[1].String(), got)
					}
					checkSetOperations(t, "pair", dup, Collection{pair[1]})
				}
			}
		})
	}
}

func TestUnreadableValueOrCurrencyStillAgreesWithEqual(t *testing.T) {
	for _, tc := range [][2]string{
		{`{"value":5,"currency":"USD"}`, `{"value":[5],"currency":"USD"}`},
		{`{"value":5,"currency":"USD"}`, `{"value":null,"value":5,"currency":"USD"}`},
		{`{"value":5,"currency":"USD"}`, `{"value":5,"currency":["USD"]}`},
		{`{"value":5,"code":"mg","unit":"mg"}`, `{"value":[5],"code":"mg","unit":"mg"}`},
		{`{"value":5,"code":"mg","unit":"mg"}`, `{"value":null,"value":5,"code":"mg","unit":"mg"}`},
		{`{"value":5,"code":"mg","unit":"mg"}`, `{"value":5,"code":["mg"],"unit":"mg"}`},
	} {
		a, b := object(tc[0]), object(tc[1])
		t.Run(tc[0]+" "+tc[1], func(t *testing.T) {
			checkPairThroughIndexAndScan(t, a, b, a.Equal(b))
		})
	}
}

// Una clave "value" escrita con escape es la clave "value": una cantidad de 1 g
// es una de 1000 mg, por =, por Contains y por el índice.
func TestEscapedValueKeyIsTheValueKey(t *testing.T) {
	g := object("{\"\\u0076alue\":1,\"unit\":\"g\",\"system\":\"http://unitsofmeasure.org\",\"code\":\"g\"}")
	mg := object("{\"\\u0076alue\":1000,\"unit\":\"mg\",\"system\":\"http://unitsofmeasure.org\",\"code\":\"mg\"}")
	for _, o := range []*ObjectValue{g, mg} {
		if !strings.Contains(string(o.data), `\`) {
			t.Fatalf("%s has no backslash: the test does not escape the key", o.data)
		}
	}
	checkPairThroughIndexAndScan(t, g, mg, true)
	// Y contra el mismo escrito sin escape
	plain := object(`{"value":1000,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}`)
	checkPairThroughIndexAndScan(t, g, plain, true)
}

// Una narrativa con \" y un Identifier anidado con "value" no hacen del
// recurso una cantidad ni un Money: la primera etapa no pasa por un escape que
// no escribe una letra de la clave.
func TestNarrativeEscapeIsNotAQuantityCandidate(t *testing.T) {
	patient := object(`{"resourceType":"Patient","text":{"div":"<div class=\"x\">a\nb</div>"},` +
		`"identifier":[{"system":"urn:s","value":"123"}]}`)
	if !strings.Contains(string(patient.data), `\"`) {
		t.Fatal("the narrative has no escaped quote")
	}
	// El "value" del Identifier anidado puede pasar la primera etapa, no la
	// segunda: el "value" del objeto no existe
	if patient.mayBeQuantityOrMoney() {
		t.Errorf("%s is no candidate", patient.data)
	}
	// Sin el Identifier, el escape de la narrativa no pasa ni la primera etapa
	if bare := object(`{"resourceType":"Patient","text":{"div":"<div class=\"x\">a\nb</div>"}}`); bare.mayHaveValueKey() {
		t.Errorf("%s passes the first stage", bare.data)
	}
	// Un escape de una letra de la clave sí pasa, en minúscula o mayúscula
	for _, s := range []string{`{"value":1}`, `{"value":1}`, `{"value":1}`} {
		if o := object(s); !o.mayHaveValueKey() || !o.mayBeQuantityOrMoney() {
			t.Errorf("%s is a candidate", s)
		}
	}
}

// Las claves escritas con escapes en mayúscula (l, n) se leen igual:
// por =, Contains y el índice.
func TestUppercaseHexEscapedKeysAreRead(t *testing.T) {
	money := object("{\"\\u0076a\\u006Cue\":10,\"curre\\u006Ecy\":\"USD\",\"id\":\"a\"}")
	moneyPlain := object(`{"value":10.0,"currency":"USD","id":"b"}`)
	qty := object("{\"va\\u006Cue\":1,\"unit\":\"g\",\"system\":\"http://unitsofmeasure.org\",\"code\":\"g\"}")
	qtyPlain := object(`{"value":1000,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}`)
	if !money.mayBeQuantityOrMoney() || !qty.mayBeQuantityOrMoney() {
		t.Fatal("an escaped key is read")
	}
	if _, cur := money.readOwnKeys(); !cur {
		t.Error("the escaped currency key is read")
	}
	checkPairThroughIndexAndScan(t, money, moneyPlain, true)
	checkPairThroughIndexAndScan(t, qty, qtyPlain, true)
}

// El recorrido de bytes de las claves propias lee como jsonparser.Get, que
// decodifica, en objetos con anidados, duplicados, espacios y escapes.
func TestScanOwnKeysAgreesWithGet(t *testing.T) {
	for _, s := range []string{
		`{"value":5,"currency":"USD"}`,
		`{ "value" : -5.5e2 , "currency" : null }`,
		`{"value":"5","currency":"USD"}`,
		`{"value":null,"value":5}`,
		`{"value":[5],"currency":["USD"]}`,
		`{"a":{"value":5,"currency":"x"},"b":[{"value":1}]}`,
		`{"a":"x\"value\":5","value":7}`,
		`{"id":"a","extension":[{"url":"u","valueString":"x"}],"currency":"USD","value":10}`,
		`{"value":01}`,
		`{"value":1.}`,
		`{"value":5}`,
		// una barra escapada y la comilla que cierra, en una cadena larga
		`{"a":"0123456789012345678901234567890123\\","currency":1,"value":5}`,
		`{"value":{"value":5}}`,
		`{}`,
	} {
		n1, c1, ok := scanOwnKeys([]byte(s))
		if !ok {
			t.Errorf("%s: scan gave up", s)
			continue
		}
		if n2, c2 := ownKeysByReaders([]byte(s)); n1 != n2 || c1 != c2 {
			t.Errorf("%s: scan (%v,%v), Get (%v,%v)", s, n1, c1, n2, c2)
		}
	}
	if _, _, ok := scanOwnKeys([]byte("{\"\\u0076alue\":5}")); ok {
		t.Error("an escaped own key goes to jsonparser.Get")
	}
}

// Plan 027, ronda 2 (R2a): jsonparser lee como clave toda cadena de la
// profundidad 1 a la que siguen dos puntos, también sin una coma antes (JSON
// mal formado que el motor acepta): con él, un Money y una cantidad con un
// "id" sin coma son los mismos que sin el "id".
func TestKeyWithoutCommaIsReadAsJSONParserReadsIt(t *testing.T) {
	const ucum = `"system":"http://unitsofmeasure.org"`
	for _, tt := range []struct{ name, a, b string }{
		{"Money", `{"id":"x" "value":5,"currency":"USD"}`, `{"value":5.0,"currency":"USD"}`},
		{"Quantity", `{"id":"x" "value":5,` + ucum + `,"code":"mg"}`, `{"value":5000,` + ucum + `,"code":"ug"}`},
	} {
		for _, s := range []string{tt.a, tt.b} {
			// el recorrido no se rinde y responde lo que jsonparser
			n1, c1, ok := scanOwnKeys([]byte(s))
			n2, c2 := ownKeysByReaders([]byte(s))
			if !ok || n1 != n2 || c1 != c2 {
				t.Errorf("%s: scan (%v,%v,%v), Get (%v,%v)", s, n1, c1, ok, n2, c2)
			}
		}
		t.Run(tt.name, func(t *testing.T) {
			checkPairThroughIndexAndScan(t, object(tt.a), object(tt.b), true)
		})
	}
	// una cadena sin dos puntos es un valor, y no impide hallar las claves
	if n, c, ok := scanOwnKeys([]byte(`{"a" "b" "value":5 "currency":1}`)); !ok || !n || !c {
		t.Errorf("a value string without colon: (%v,%v,%v)", n, c, ok)
	}
}

// ownKeysByReaders es la lectura de moneyFields y quantityValue, escrita aquí
// con jsonparser.Get: lo que readOwnKeys no puede contar de menos.
func ownKeysByReaders(data []byte) (number, hasCurrency bool) {
	v, dt, _, err := jsonparser.Get(data, "value")
	number = err == nil && dt == jsonparser.Number && jsonNumber(v)
	_, dt, _, err = jsonparser.Get(data, "currency")
	hasCurrency = err == nil && dt != jsonparser.NotExist
	return number, hasCurrency
}

// Plan 027, ronda 3 (R3b): un cierre que deja el objeto antes de su fin
// ({"x"]...) lo lee jsonparser.Get a su manera, y el recorrido se rinde ante
// él: el Money con ese "id" mal cerrado sigue siendo el mismo que sin él, como
// en main.
func TestUnmatchedCloseIsReadAsJSONParserReadsIt(t *testing.T) {
	for _, s := range []string{
		`{"x"]"value":10,"currency":"USD"}`,
		`{"x"}"value":10,"currency":"USD"}`,
		`{"a":[1]]"value":10,"currency":"USD"}`,
		`{[[{]]"value":0}}`,
	} {
		n1, c1 := NewObjectValue([]byte(s)).readOwnKeys()
		if n2, c2 := ownKeysByReaders([]byte(s)); n1 != n2 || c1 != c2 {
			t.Errorf("%s: readOwnKeys (%v,%v), Get (%v,%v)", s, n1, c1, n2, c2)
		}
	}
	checkPairThroughIndexAndScan(t, object(`{"x"]"value":10,"currency":"USD"}`), object(`{"value":10.0,"currency":"USD"}`), true)
}

// Sobre todo dato que empieza como objeto, readOwnKeys no cuenta de menos lo
// que leen moneyFields y quantityValue: sobra a lo más una comparación, nunca
// falta. En JSON válido, el recorrido responde lo mismo cada vez que no se
// rinde.
func FuzzReadOwnKeysAgreesWithGet(f *testing.F) {
	for _, s := range []string{
		`{"value":5,"currency":"USD"}`,
		`{"a":"x\"value\":5","value":7}`,
		`{"text":{"div":"<div xmlns=\"x\">\\\"value\\\":1</div>"},"value":[{"value":2}],"currency":1}`,
		`{"value":null,"value":5}`,
		`{"value":{"value":5},"currency":{"currency":"x"}}`,
		`{"a":[[{"value":1}]],"value":-0.5E+3}`,
		// una comilla escapada en una cadena corta y en una larga (más de 32
		// bytes, que se salta con IndexByte), seguidas de una llave
		`{"":{"":"\"{\""},"currency":0}`,
		`{"":{"":"0123456789012345678901234567890123456789\"{\""},"currency":0}`,
		// una barra escapada y la comilla que sí cierra, en una cadena larga
		`{"a":"0123456789012345678901234567890123\\","currency":1,"value":5}`,
		// una clave sin coma antes, y una cadena que es un valor
		`{"id":"x" "value":5,"currency":"USD"}`,
		`{"a" "b" "value":5 "currency":1}`,
		// un cierre antes del fin, y uno que no es el de su apertura
		`{"x"]"value":10,"currency":"USD"}`,
		`{[[{]]"value":0}}`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		data := []byte(s)
		trimmed := bytes.TrimLeft(data, " \t\r\n")
		if len(trimmed) == 0 || trimmed[0] != '{' {
			t.Skip()
		}
		n2, c2 := ownKeysByReaders(data)
		n1, c1 := NewObjectValue(data).readOwnKeys()
		if n2 && !n1 || c2 && !c1 {
			t.Errorf("%s: readOwnKeys (%v,%v), Get (%v,%v)", s, n1, c1, n2, c2)
		}
		if n2 && !NewObjectValue(data).mayBeQuantityOrMoney() {
			t.Errorf("%s: the first stage misses a number value", s)
		}
		if !json.Valid(data) {
			return
		}
		if n3, c3, ok := scanOwnKeys(data); ok && (n3 != n2 || c3 != c2) {
			t.Errorf("%s: scan (%v,%v), Get (%v,%v)", s, n3, c3, n2, c2)
		}
	})
}

// Plan 027, ronda 2 (R2b): el índice guarda la lectura por tipo de cada
// elemento objeto, y los elementos que entran después de la primera pregunta
// con un objeto también se leen y se hallan.
func TestEqualityIndexReadsItemsAddedAfterTheFirstObjectProbe(t *testing.T) {
	withIndexFrom(t, 8, func() {
		x := NewEqualityIndex(UnknownQueries)
		for _, f := range qmFillers(12) {
			x.AddIfAbsent(f)
		}
		if !x.indexed {
			t.Fatal("the index is not active")
		}
		if !x.AddIfAbsent(qmMgA) || x.AddIfAbsent(qmMgB) {
			t.Fatal("1 mg and 1000 ug are one element")
		}
		if x.reads == nil {
			t.Fatal("an object probe reads the items it compares")
		}
		// entran después de la lectura: cantidad, Money y un objeto que no es
		// ninguno de los dos
		for _, v := range []*ObjectValue{qmMoneyA, object(`{"value":2,"unit":"g"}`), object(`{"a":1}`)} {
			if !x.AddIfAbsent(v) {
				t.Fatalf("%s was not added", v.String())
			}
		}
		if len(x.reads) != len(x.items) {
			t.Fatalf("reads has %d entries for %d items", len(x.reads), len(x.items))
		}
		for _, tt := range []struct {
			probe string
			want  bool
		}{
			{`{"value":2000,"unit":"mg"}`, true},
			{`{"value":10.0,"currency":"USD","id":"z"}`, true},
			{`{"value":10,"currency":"EUR"}`, false},
			{`{"a":1.0}`, true},
			{`{"value":3,"unit":"g"}`, false},
		} {
			p := object(tt.probe)
			if got := x.Contains(p); got != tt.want {
				t.Errorf("Contains(%s) = %v, want %v", tt.probe, got, tt.want)
			}
			if got := x.items.Contains(p); got != tt.want {
				t.Errorf("scan Contains(%s) = %v, want %v", tt.probe, got, tt.want)
			}
		}
	})
}

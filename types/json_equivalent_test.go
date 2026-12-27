package types

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/buger/jsonparser"
)

// FuzzEquivalentASCII holds the comparison of strings as written to the one
// String.Equivalent makes, on every text it decides.
func FuzzEquivalentASCII(f *testing.F) {
	for _, seed := range [][2]string{
		{"ABC", "abc"},
		{"  a \t b ", "a b"},
		{"a b", "ab"},
		{"", " "},
		{"x\ny", "X Y"},
		{"é", "É"},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		got, decided := equivalentASCII([]byte(a), []byte(b))
		if !decided {
			return
		}
		if want := NewString(a).Equivalent(NewString(b)); got != want {
			t.Fatalf("equivalentASCII(%q, %q) = %v, String.Equivalent says %v", a, b, got, want)
		}
	})
}

// symmetricUnits son unidades, tal como se escriben, entre las que ~ responde lo
// mismo en los dos sentidos, sepan o no convertirse: masas y longitudes, que
// UCUM define por un factor potencia de diez, y '1'. Es la lista de lo que se
// exige, escrita sin llamar a ninguna comparación ni conversión del motor.
//
// Fuera de ella ~ puede depender del sentido, y una unidad se escribe de muchas
// formas ('K{a}' y '1.K' son 'K'), así que no se enumeran las excepciones:
//   - dos escalas de un mismo tamaño de paso y distinto cero, como 'K' y 'Cel':
//     ninguna es menos granular y ~ convierte a la de la izquierda;
//   - un factor cero, como '0' y '0.g' (FP-51).
var symmetricUnits = map[string]bool{
	"1": true, "kg": true, "g": true, "mg": true, "ug": true,
	"km": true, "m": true, "cm": true, "mm": true,
}

// symmetryExpected dice si ~ entre los dos textos tiene que responder igual en
// los dos sentidos: si cada unidad de uno y cada unidad del otro son la misma o
// son las dos de symmetricUnits. De un texto que no es JSON no se exige nada: sus
// unidades no se pueden leer.
func symmetryExpected(x, y []byte) bool {
	if !json.Valid(x) || !json.Valid(y) {
		return false
	}
	right := unitsIn(y)
	for _, a := range unitsIn(x) {
		for _, b := range right {
			if a != b && (!symmetricUnits[a] || !symmetricUnits[b]) {
				return false
			}
		}
	}
	return true
}

// unitsIn lista, a cualquier profundidad, las unidades de cada objeto con
// "value" (todo code y unit que escriba, o '1' si ninguno) y '1' por cada otro
// número, que se compara como una cantidad de esa unidad. Las claves y los
// textos se leen sin escapes.
func unitsIn(data []byte) []string {
	var found []string
	var walk func(value []byte, dataType jsonparser.ValueType)
	walk = func(value []byte, dataType jsonparser.ValueType) {
		switch dataType {
		case jsonparser.Object:
			hasValue, units := false, []string(nil)
			jsonparser.ObjectEach(value, func(key, child []byte, childType jsonparser.ValueType, _ int) error {
				switch string(key) {
				case "value":
					hasValue = true
					if childType == jsonparser.Number {
						return nil
					}
				case "code", "unit":
					if text, err := jsonparser.ParseString(child); err == nil && childType == jsonparser.String {
						units = append(units, text)
					}
				}
				walk(child, childType)
				return nil
			})
			if hasValue && len(units) == 0 {
				units = append(units, "1")
			}
			if hasValue {
				found = append(found, units...)
			}
		case jsonparser.Array:
			jsonparser.ArrayEach(value, func(item []byte, itemType jsonparser.ValueType, _ int, _ error) {
				walk(item, itemType)
			})
		case jsonparser.Number:
			found = append(found, "1")
		}
	}
	walk(data, jsonparser.Object)
	return found
}

// Las masas se convierten por un factor, así que ~ es simétrica: 4040 mg son
// 4.04 g, 4 a los 0 lugares de 4 g; 4600 mg son 4.6 g, 5.
func TestEquivalentJSONIsSymmetricBetweenMasses(t *testing.T) {
	const quantity = `{"q":{"value":%s,"system":"http://unitsofmeasure.org","code":%q}}`
	four := []byte(fmt.Sprintf(quantity, "4", "g"))
	for _, c := range []struct {
		mg   string
		want bool
	}{{"4040", true}, {"4600", false}} {
		other := []byte(fmt.Sprintf(quantity, c.mg, "mg"))
		if got := equivalentJSON(four, other); got != c.want {
			t.Errorf("4 g ~ %s mg = %v, want %v", c.mg, got, c.want)
		}
		if got := equivalentJSON(other, four); got != c.want {
			t.Errorf("%s mg ~ 4 g = %v, want %v", c.mg, got, c.want)
		}
	}
}

// La exigencia no puede quedar vacía: se pide entre masas y entre objetos sin
// cantidades, y no donde ~ depende del sentido.
func TestSymmetryExpected(t *testing.T) {
	for _, c := range []struct {
		x, y string
		want bool
	}{
		{`{"a":"b"}`, `{"a":"B"}`, true},
		{`{"value":"abc"}`, `{"value":"ABC"}`, true},
		{`{"q":{"value":4,"code":"g"}}`, `{"q":{"value":4040,"code":"mg"}}`, true},
		{`{"q":{"value":4,"code":"K"}}`, `{"q":{"value":5,"code":"K"}}`, true},
		{`{"q":{"value":273.1,"code":"K{a}"}}`, `{"q":{"value":0,"code":"Cel"}}`, false},
		{`{"q":[{"value":1,"code":"g"},{"value":0,"code":"0"}]}`, `{"q":[{"value":1,"code":"g"}]}`, false},
	} {
		if got := symmetryExpected([]byte(c.x), []byte(c.y)); got != c.want {
			t.Errorf("symmetryExpected(%s, %s) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

// FuzzEquivalentJSON checks that equivalence of objects is reflexive and
// symmetric, and holds wherever equality does. Symmetry is asked only of the
// pairs symmetryExpected tells.
func FuzzEquivalentJSON(f *testing.F) {
	for _, seed := range [][2]string{
		{`{"code":"ABC"}`, `{"code":"abc"}`},
		{`{"a":[{"x":1},{"y":2}]}`, `{"a":[{"y":2},{"x":1}]}`},
		{`{"a":1.0,"b":"x"}`, `{"b":"X","a":1}`},
		{`{"given":["A",null],"_given":[null,{"id":"x"}]}`, `{"given":["a",null],"_given":[null,{"id":"X"}]}`},
		{`{"d":"2020-01-01T10:00:00Z"}`, `{"d":"2020-01-01T10:00:00+00:00"}`},
		{`{"a":[]}`, `{}`},
		{`{"q":{"value":4,"system":"http://unitsofmeasure.org","code":"g"}}`, `{"q":{"value":4040,"system":"http://unitsofmeasure.org","code":"mg"}}`},
		{`{"v":[1,0.6]}`, `{"v":[1.4,1]}`},
		{`{"value":"abc"}`, `{"value":"ABC"}`},
		{`{"q":{"value":273.1,"code":"K"}}`, `{"q":{"value":0,"code":"Cel"}}`},
		{`{"q":{"value":0,"code":"7"}}`, `{"q":{"value":0,"code":"0"}}`},
		{`{"q":{"value":273.1,"code":"K{a}"}}`, `{"q":{"value":0,"code":"Cel"}}`},
		{`{"q":{"value":273.1,"code":"1.K"}}`, `{"q":{"value":0,"code":"Cel"}}`},
		{`{"q":{"value":0,"code":"0.g"}}`, `{"q":{"value":0,"code":"g"}}`},
		{`{"q":{"\u0076alue":0,"code":"7"}}`, `{"q":{"value":0,"code":"0"}}`},
		{`{"a":0.E2000000000,"":1}`, `{"":0,"a":0}`},
		{`{"":1E8227822}`, `{"":[9]}`},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		x, y := []byte(a), []byte(b)
		if !equivalentJSON(x, x) {
			t.Fatalf("equivalentJSON(%q, itself) is false", a)
		}
		ab, ba := equivalentJSON(x, y), equivalentJSON(y, x)
		if ab != ba && symmetryExpected(x, y) {
			t.Fatalf("equivalentJSON(%q, %q) = %v, but the other way round %v", a, b, ab, ba)
		}
		if sameJSON(x, y) && !ab {
			t.Fatalf("%q and %q are equal but not equivalent", a, b)
		}
	})
}

// FuzzEquivalentJSONStrings holds a string child to what reading it gives: two
// objects that differ in one string are equivalent exactly where the two
// strings, read as navigation reads them, are.
func FuzzEquivalentJSONStrings(f *testing.F) {
	for _, seed := range [][2]string{
		{"a , b", "a,b"},
		{"[ 1 ]", "[1]"},
		{"2024", " 2024"},
		{"ABC", "abc"},
		{"x\ny", "X Y"},
		{"2020-01-01T10:00:00Z", "2020-01-01T10:00:00+00:00"},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		x, err := json.Marshal(map[string]string{"k": a})
		if err != nil {
			return
		}
		y, err := json.Marshal(map[string]string{"k": b})
		if err != nil {
			return
		}
		xs, _, _, _ := jsonparser.Get(x, "k")
		ys, _, _, _ := jsonparser.Get(y, "k")
		want := valueEquivalent(jsonValue(xs, jsonparser.String, false), jsonValue(ys, jsonparser.String, false))
		if got := equivalentJSON(x, y); got != want {
			t.Fatalf("equivalentJSON(%s, %s) = %v, reading the strings gives %v", x, y, got, want)
		}
	})
}

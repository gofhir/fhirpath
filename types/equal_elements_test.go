package types

import (
	"fmt"
	"testing"
)

// FHIR R4, Quantity: value, comparator, unit, system y code son elementos
// aparte. FHIRPath, Equals: "For complex types, equality requires all child
// properties to be equal, recursively."
func TestEqualElementsComparesAQuantityByItsElements(t *testing.T) {
	const ucumSystem = `"system":"http://unitsofmeasure.org"`
	gram := `{"value":1,"unit":"g",` + ucumSystem + `,"code":"g"}`
	for _, tt := range []struct {
		name, left, right string
		elements, equal   bool
	}{
		{"the same bytes", gram, gram, true, true},
		{"keys in another order", gram, `{"code":"g",` + ucumSystem + `,"unit":"g","value":1}`, true, true},
		{"a trailing zero", gram, `{"value":1.0,"unit":"g",` + ucumSystem + `,"code":"g"}`, true, true},
		{"an escaped unit", `{"value":1,"unit":"g"}`, `{"value":1,"unit":"\u0067"}`, true, true},
		{"a null element", `{"value":1,"unit":"g"}`, `{"value":1,"unit":"g","code":null}`, true, true},
		{"another unit", gram, `{"value":1000,"unit":"mg",` + ucumSystem + `,"code":"mg"}`, false, true},
		{"another display", gram, `{"value":1,"unit":"gram",` + ucumSystem + `,"code":"g"}`, false, true},
		{"a comparator", gram, `{"value":1,"comparator":"<","unit":"g",` + ucumSystem + `,"code":"g"}`, false, true},
		{"an id", gram, `{"id":"a","value":1,"unit":"g",` + ucumSystem + `,"code":"g"}`, false, true},
		{"units that read as one instant", `{"value":1,"unit":"2020-01-01T00:00:00Z","code":"g"}`,
			`{"value":1,"unit":"2019-12-31T19:00:00-05:00","code":"g"}`, false, true},
		{"Money with an id", `{"value":30,"currency":"USD"}`, `{"id":"a","value":30.0,"currency":"USD"}`, false, true},
		{"Money in another currency", `{"value":30,"currency":"USD"}`, `{"value":30,"currency":"EUR"}`, false, false},
		{"another value", gram, `{"value":2,"unit":"g",` + ucumSystem + `,"code":"g"}`, false, false},
		{"a resource", `{"resourceType":"Patient","id":"p"}`, `{"id":"p","resourceType":"Patient"}`, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			left, right := NewObjectValue([]byte(tt.left)), NewObjectValue([]byte(tt.right))
			if got := left.EqualElements(right); got != tt.elements {
				t.Errorf("EqualElements = %v, want %v", got, tt.elements)
			}
			if got := right.EqualElements(left); got != tt.elements {
				t.Errorf("EqualElements the other way = %v, want %v", got, tt.elements)
			}
			if got := left.Equal(right); got != tt.equal {
				t.Errorf("Equal = %v, want %v", got, tt.equal)
			}
		})
	}
}

// Un objeto dentro de otro que no es cantidad se compara por sus elementos:
// EqualElements responde lo mismo que = sobre los dos objetos envueltos.
func TestEqualElementsIsTheEqualityOfANestedObject(t *testing.T) {
	objects := make([]string, 0, 143)
	for _, value := range []string{"1", "1.0", "1000", "1e3", "-0", "0", `"1"`, "null", "1e1200", "[1]", "23000000000000000000"} {
		for _, rest := range []string{
			``, `,"unit":"g"`, `,"unit":"mg"`, `,"unit":"\u0067"`, `,"unit":"g","code":null`, `,"unit":"1"`,
			`,"unit":"g","id":"a"`, `,"comparator":"<","unit":"g"`, `,"currency":"USD"`, `,"currency":"USD","id":"a"`,
			`,"unit":"g","_unit":{"id":"z"}`, `,"unit":"g","extension":[{"url":"u","valueQuantity":{"value":1,"unit":"g"}}]`,
			`,"unit":"g","extension":[{"url":"u","valueQuantity":{"value":1000,"unit":"mg"}}]`,
		} {
			objects = append(objects, fmt.Sprintf(`{"value":%s%s}`, value, rest))
		}
	}
	equal := 0
	for _, a := range objects {
		for _, b := range objects {
			left, right := NewObjectValue([]byte(a)), NewObjectValue([]byte(b))
			got := left.EqualElements(right)
			want := NewObjectValue([]byte(`{"q":` + a + `}`)).Equal(NewObjectValue([]byte(`{"q":` + b + `}`)))
			if got != want {
				t.Fatalf("EqualElements(%s, %s) = %v, want %v", a, b, got, want)
			}
			if got {
				equal++
				if !left.Equal(right) {
					t.Fatalf("%s and %s have equal elements and are not equal", a, b)
				}
			}
		}
	}
	if equal <= len(objects) {
		t.Fatalf("%d pairs equal of %d objects: no two objects written apart are", equal, len(objects))
	}
}

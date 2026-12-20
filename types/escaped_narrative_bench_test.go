package types

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkEquivalentEscapedNarrative: 32 objetos con un div de texto
// narrativo (comillas escapadas, sin ningún value) en un hijo repetido, con los
// ids al revés y en otra capitalización. Un \" no es el escape de una letra de
// "value", así que no debe costar la lectura del tipo de cada pareja (plan 034,
// revisión de código, ronda 3).
func BenchmarkEquivalentEscapedNarrative(b *testing.B) {
	build := func(reverse, upper bool) *ObjectValue {
		items := make([]string, 0, 32)
		for i := range 32 {
			n := i
			if reverse {
				n = 31 - i
			}
			id := fmt.Sprintf("item-%02d", n)
			if upper {
				id = strings.ToUpper(id)
			}
			items = append(items, fmt.Sprintf(
				`{"id":%q,"div":"<div xmlns=\"http://www.w3.org/1999/xhtml\"><p class=\"a\">Entry %d</p></div>"}`, id, n))
		}
		return object(`{"a":[` + strings.Join(items, ",") + `]}`)
	}
	x, y := build(false, false), build(true, true)
	if !x.Equivalent(y) {
		b.Fatal("the two objects are not equivalent")
	}
	b.ReportAllocs()
	for range b.N {
		_ = x.Equivalent(y)
	}
}

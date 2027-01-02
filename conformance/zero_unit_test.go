package conformance

import "testing"

const citeZeroUnit = `UCUM §8: "A positive integer number may appear in place of a simple unit symbol"; UC-2, plan 046`

// UCUM §8 solo admite enteros positivos como unidad, y gofhir/ucum rechaza el
// cero desde 4.6.5 (UC-2, FP-51 cerrado): como con toda unidad inválida, = es
// vacío y ~ false, en los dos sentidos, y multiplicar por él da vacío
func TestAZeroUnitIsNoUnit(t *testing.T) {
	runLuCases(t, luObsFixture, []luCase{
		{expr: "0 '1' = 5 '0'", want: "[]", note: citeZeroUnit},
		{expr: "5 '0' = 0 '1'", want: "[]", note: citeZeroUnit},
		{expr: "0 '7' ~ 0 '0'", want: "[false]", note: citeZeroUnit},
		{expr: "0 '0' ~ 0 '7'", want: "[false]", note: citeZeroUnit},
		{expr: "0 'g' ~ 0 '0.g'", want: "[false]", note: citeZeroUnit},
		{expr: "0 '0.g' ~ 0 'g'", want: "[false]", note: citeZeroUnit},
		{expr: "2 'm' * 3 '0'", want: "[]", note: citeZeroUnit},
		{expr: "2 '0' * 3 'm'", want: "[]", note: citeZeroUnit},
	})
}

// Los enteros positivos sí son unidades, y responden igual en los dos sentidos:
// 7 '1' y 1 '7' son el mismo número.
func TestAPositiveIntegerIsAUnit(t *testing.T) {
	runLuCases(t, luObsFixture, []luCase{
		{expr: "7 '1' = 1 '7'", want: "[true]", note: citeZeroUnit},
		{expr: "1 '7' = 7 '1'", want: "[true]", note: citeZeroUnit},
		{expr: "7 '1' ~ 1 '7'", want: "[true]", note: citeZeroUnit},
		{expr: "1 '7' ~ 7 '1'", want: "[true]", note: citeZeroUnit},
	})
}

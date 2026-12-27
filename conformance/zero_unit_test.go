package conformance

import "testing"

const citeZeroUnit = `UCUM §8: "A positive integer number may appear in place of a simple unit symbol"; UC-2, plan 046`

// Pérdida conocida (plan 046, FP-51): UCUM §8 solo admite enteros positivos como
// unidad, su gramática (Exhibit 1) admite también el cero, y gofhir/ucum lo
// acepta (UC-2, por decidir). Un '0' vale cero, así que se convierte desde él y
// no hacia él, y la respuesta depende del sentido, lo que ninguna de las dos
// lecturas pide. Por §8, como con toda unidad inválida, = es vacío y ~ false en
// los dos sentidos. Este test falla cuando la respuesta cambie, y sus filas se
// mueven entonces.
func TestKnownLossAZeroUnitIsAccepted(t *testing.T) {
	runLuCases(t, luObsFixture, []luCase{
		{expr: "0 '1' = 5 '0'", want: "[true]", note: "KNOWN LOSS, by §8: []; " + citeZeroUnit},
		{expr: "5 '0' = 0 '1'", want: "[false]", note: "KNOWN LOSS, by §8: []; " + citeZeroUnit},
		{expr: "0 '7' ~ 0 '0'", want: "[true]", note: "KNOWN LOSS, by §8: [false]; " + citeZeroUnit},
		{expr: "0 '0' ~ 0 '7'", want: "[false]", note: "the same by §8; " + citeZeroUnit},
		{expr: "0 'g' ~ 0 '0.g'", want: "[true]", note: "KNOWN LOSS, by §8: [false]; " + citeZeroUnit},
		{expr: "0 '0.g' ~ 0 'g'", want: "[false]", note: "the same by §8; " + citeZeroUnit},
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

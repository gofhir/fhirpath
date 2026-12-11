package conformance

import (
	"fmt"
	"math/big"
	"strings"
	"testing"
)

// Plan 032 (FP-30): un número contra una cantidad de escala diminuta o enorme
// responde igual en los dos órdenes. Los valores esperados salen de FHIRPath
// 3.0.0, Quantity Equality: un Integer o Decimal contra una cantidad se compara
// como una cantidad de unidad '1', y la conversión es exacta, así que
// 0 '10*35' = 1 es falso en ambos órdenes y 1 '10*-35' es igual a
// 0.00000000000000000000000000000000001. Ninguno sale de correr el motor: el
// oráculo es aritmética racional exacta (math/big) sobre la definición UCUM de
// cada unidad (10*35 = 10^35, 10*-35 = /10*35 = 10^-35, 10*300 = 10^300).
//
// Para ~ (FHIRPath 3.0.0 Quantity Equivalence: las dos cantidades se expresan
// en la unidad menos granular y se comparan redondeadas a la precisión del
// operando menos preciso) solo se afirman los casos que no dependen de esa
// precisión: exactamente iguales (verdadero) o a una distancia de al menos una
// unidad de la unidad menos granular (falso, pues ningún redondeo a cero o más
// decimales los junta). Los que difieren menos que eso (0 '10*35' ~ 1) se dejan
// fuera: el texto no fija el lugar del redondeo de un entero.

type nqUnit struct {
	code string
	exp  int // la unidad vale 10^exp en la unidad '1'
}

var nqUnits = []nqUnit{{"10*35", 35}, {"10*-35", -35}, {"10*300", 300}, {"/10*35", -35}}

var nqValues = []string{"0", "1", "3"}

var nqNumbers = []string{
	"0", "1", "0.01", "3", "100",
	"100000000000000000000000000000000000.0",
	"123456789012345678901234567890123456.0",
	"0." + strings.Repeat("0", 34) + "1",
}

func nqRat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic("bad rational " + s)
	}
	return r
}

func nqScale(exp int) *big.Rat {
	p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(exp))), nil)
	if exp < 0 {
		return new(big.Rat).SetFrac(big.NewInt(1), p)
	}
	return new(big.Rat).SetInt(p)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func nqFixture() string {
	lows := make([]string, 0, len(nqValues)*len(nqUnits))
	for _, u := range nqUnits {
		for _, v := range nqValues {
			lows = append(lows, fmt.Sprintf(`{"low":{"value":%s,"system":%q,"code":%q}}`, v, luSystem, u.code))
		}
	}
	return `{"resourceType":"Observation","status":"final","code":{"text":"c"},"referenceRange":[` + strings.Join(lows, ",") + `]}`
}

func nqCases() []luCase {
	const (
		citeEq    = `FHIRPath 3.0.0 Quantity Equality: a number is a quantity of unit '1' and the conversion is exact`
		citeOrder = `FHIRPath 3.0.0 comparison: a number is a quantity of unit '1', compared on exact values`
		citeEqv   = `FHIRPath 3.0.0 Quantity Equivalence: equal, or at least one unit of the less granular unit apart`
		citeUnion = `FHIRPath 3.0.0 |, in, contains: "items are considered duplicates if and only if the equals (=) operator returns true"`
	)
	b := func(v bool) string { return fmt.Sprintf("[%v]", v) }
	var cs []luCase
	i := 0
	for _, u := range nqUnits {
		scale := nqScale(u.exp)
		coarse := new(big.Rat).Set(scale)
		if coarse.Cmp(big.NewRat(1, 1)) < 0 {
			coarse = big.NewRat(1, 1)
		}
		for _, v := range nqValues {
			q := new(big.Rat).Mul(nqRat(v), scale) // la cantidad, en la unidad '1'
			forms := []string{
				fmt.Sprintf("Observation.referenceRange[%d].low", i),
				fmt.Sprintf("(%s '%s')", v, u.code),
			}
			i++
			for _, n := range nqNumbers {
				cmp := q.Cmp(nqRat(n)) // orden de la cantidad contra el número
				diff := new(big.Rat).Sub(q, nqRat(n))
				diff.Abs(diff).Quo(diff, coarse)
				equiv, equivKnown := cmp == 0, cmp == 0 || diff.Cmp(big.NewRat(1, 1)) >= 0
				for _, x := range forms {
					cs = append(cs,
						// la cantidad ante el número, y el número ante la cantidad
						luCase{expr: fmt.Sprintf("%s = %s", x, n), want: b(cmp == 0), note: citeEq},
						luCase{expr: fmt.Sprintf("%s = %s", n, x), want: b(cmp == 0), note: citeEq},
						luCase{expr: fmt.Sprintf("%s != %s", x, n), want: b(cmp != 0), note: citeEq},
						luCase{expr: fmt.Sprintf("%s != %s", n, x), want: b(cmp != 0), note: citeEq},
						luCase{expr: fmt.Sprintf("%s < %s", x, n), want: b(cmp < 0), note: citeOrder},
						luCase{expr: fmt.Sprintf("%s < %s", n, x), want: b(cmp > 0), note: citeOrder},
						luCase{expr: fmt.Sprintf("%s <= %s", x, n), want: b(cmp <= 0), note: citeOrder},
						luCase{expr: fmt.Sprintf("%s <= %s", n, x), want: b(cmp >= 0), note: citeOrder},
						luCase{expr: fmt.Sprintf("%s > %s", x, n), want: b(cmp > 0), note: citeOrder},
						luCase{expr: fmt.Sprintf("%s > %s", n, x), want: b(cmp < 0), note: citeOrder},
						luCase{expr: fmt.Sprintf("%s >= %s", x, n), want: b(cmp >= 0), note: citeOrder},
						luCase{expr: fmt.Sprintf("%s >= %s", n, x), want: b(cmp <= 0), note: citeOrder},
					)
					count := "[2]"
					if cmp == 0 {
						count = "[1]"
					}
					cs = append(cs,
						luCase{expr: fmt.Sprintf("(%s | %s).count()", x, n), want: count, note: citeUnion},
						luCase{expr: fmt.Sprintf("(%s | %s).count()", n, x), want: count, note: citeUnion},
						luCase{expr: fmt.Sprintf("%s in %s", x, n), want: b(cmp == 0), note: citeUnion},
						luCase{expr: fmt.Sprintf("%s in %s", n, x), want: b(cmp == 0), note: citeUnion},
						luCase{expr: fmt.Sprintf("%s contains %s", x, n), want: b(cmp == 0), note: citeUnion},
						luCase{expr: fmt.Sprintf("%s contains %s", n, x), want: b(cmp == 0), note: citeUnion},
					)
					if equivKnown {
						cs = append(cs,
							luCase{expr: fmt.Sprintf("%s ~ %s", x, n), want: b(equiv), note: citeEqv},
							luCase{expr: fmt.Sprintf("%s ~ %s", n, x), want: b(equiv), note: citeEqv},
						)
					}
				}
			}
		}
	}
	return cs
}

// TestNumberQuantitySymmetry: cada operador contra cada par de número y
// cantidad, en los dos órdenes, con la cantidad leída de un recurso y escrita
// como literal.
func TestNumberQuantitySymmetry(t *testing.T) {
	runLuCases(t, nqFixture(), nqCases())
}

// TestNumberQuantityHeadlines: los casos del plan §1 escritos a mano, para que
// un error del oráculo de arriba no pase inadvertido.
func TestNumberQuantityHeadlines(t *testing.T) {
	const (
		tiny = "0.00000000000000000000000000000000001"  // 1e-35, 35 decimales
		huge = "100000000000000000000000000000000000.0" // 1e35, 36 dígitos
		cite = `FHIRPath 3.0.0 Quantity Equality: a number is a quantity of unit '1', the conversion is exact; plan 032 §1`
	)
	cases := []luCase{
		{`(0 '10*35') = 1`, "[false]", false, cite},
		{`1 = (0 '10*35')`, "[false]", false, cite},
		{`(0 '10*35') != 1`, "[true]", false, cite},
		{`1 != (0 '10*35')`, "[true]", false, cite},
		{`(0 '10*35') < 1`, "[true]", false, cite},
		{`1 > (0 '10*35')`, "[true]", false, cite},
		{`(0 '10*35') >= 1`, "[false]", false, cite},
		{`((0 '10*35') | 1).count()`, "[2]", false, cite},
		{`(1 | (0 '10*35')).count()`, "[2]", false, cite},
		{`(1 '10*-35') = ` + tiny, "[true]", false, cite},
		{tiny + ` = (1 '10*-35')`, "[true]", false, cite},
		{`(1 '/10*35') = ` + tiny, "[true]", false, cite},
		{tiny + ` = (1 '/10*35')`, "[true]", false, cite},
		{`(1 '10*35') = ` + huge, "[true]", false, cite},
		{huge + ` = (1 '10*35')`, "[true]", false, cite},
		{`(1 '10*300') = 1`, "[false]", false, cite},
		{`1 = (1 '10*300')`, "[false]", false, cite},
		{`1 < (1 '10*300')`, "[true]", false, cite},
		{`(1 '10*-35') = 0`, "[false]", false, cite},
		{`0 = (1 '10*-35')`, "[false]", false, cite},
		{`(1 '10*-35') > 0`, "[true]", false, cite},
		{`(1 '10*35') ~ ` + huge, "[true]", false, `FHIRPath 3.0.0 Quantity Equivalence: equal values are equivalent`},
		{huge + ` ~ (1 '10*35')`, "[true]", false, `FHIRPath 3.0.0 Quantity Equivalence: equal values are equivalent`},
	}
	runLuCases(t, nqFixture(), cases)
	fixtureFirst := `Observation.referenceRange[0].low`
	runLuCases(t, nqFixture(), []luCase{{fixtureFirst + ` = 1`, "[false]", false, cite}, {`1 = ` + fixtureFirst, "[false]", false, cite}})
}

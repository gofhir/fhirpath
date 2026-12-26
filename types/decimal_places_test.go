package types

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// Plan 041 (T2): propiedad de la división de decimales (H2, H3). Para pares
// generados (escalas 0-4, signos, ceros, divisores con y sin primos
// distintos de 2 y 5), una rutina de prueba con big.Rat da el cociente exacto
// y la escala preferida de H2, aparte del motor:
//   - un cociente que termina es exacto, a max(scale(a) - scale(b), 0) o a los
//     lugares que lo contienen, el mayor, y q * b = a;
//   - uno que no termina tiene 16 lugares (H3) y queda a medio lugar del 16.º
//     del valor exacto.

// ratOfDecimal es el valor exacto de un decimal.
func ratOfDecimal(d decimal.Decimal) *big.Rat {
	r := new(big.Rat).SetInt(d.Coefficient())
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(absInt32(d.Exponent()))), nil)
	if d.Exponent() >= 0 {
		return r.Mul(r, new(big.Rat).SetInt(scale))
	}
	return r.Quo(r, new(big.Rat).SetInt(scale))
}

func absInt32(n int32) int32 {
	if n < 0 {
		return -n
	}
	return n
}

// endsInPlaces dice si un racional tiene escritura decimal finita: su divisor
// reducido no tiene más primos que 2 y 5. Los lugares que lleva son los de
// big.Rat.FloatPrec, que la prueba no usa: se cuentan multiplicando por 10
// hasta que el número es entero.
func endsInPlaces(r *big.Rat) (places int, ok bool) {
	denominator := new(big.Int).Set(r.Denom())
	for _, p := range []int64{2, 5} {
		prime := big.NewInt(p)
		for new(big.Int).Rem(denominator, prime).Sign() == 0 {
			denominator.Quo(denominator, prime)
		}
	}
	if denominator.Cmp(big.NewInt(1)) != 0 {
		return 0, false
	}
	scaled := new(big.Rat).Set(r)
	ten := new(big.Rat).SetInt64(10)
	for !scaled.IsInt() {
		scaled.Mul(scaled, ten)
		places++
	}
	return places, true
}

// writtenScale es la escala de un decimal escrito: sus lugares, con piso en 0.
func writtenScale(d decimal.Decimal) int {
	if d.Exponent() >= 0 {
		return 0
	}
	return int(-d.Exponent())
}

// quotientLabel escribe un par de operandos para un mensaje.
func quotientLabel(a, b decimal.Decimal) string { return a.String() + " / " + b.String() }

// checkQuotient compara un cociente con lo que dicen H2 y H3, calculado aparte
// con big.Rat: devuelve si el cociente exacto termina.
func checkQuotient(t *testing.T, a, b, got decimal.Decimal) bool {
	t.Helper()
	exact := new(big.Rat).Quo(ratOfDecimal(a), ratOfDecimal(b))
	places, ok := endsInPlaces(exact)
	if ok {
		// H2: la escala preferida, subida a los lugares que contienen el valor
		want := max(writtenScale(a)-writtenScale(b), 0, places)
		if writtenScale(got) != want || got.Exponent() != int32(-want) {
			t.Errorf("%s = %s, want %d places", quotientLabel(a, b), got.String(), want)
		}
		if ratOfDecimal(got).Cmp(exact) != 0 {
			t.Errorf("%s = %s, not the exact quotient", quotientLabel(a, b), got.String())
		}
		// q * b = a
		if product := ratOfDecimal(got.Mul(b)); product.Cmp(ratOfDecimal(a)) != 0 {
			t.Errorf("(%s) * b = %v, want a", quotientLabel(a, b), product)
		}
		return true
	}
	// H3: 16 lugares y a medio lugar del valor exacto
	if got.Exponent() != -DivisionPlaces {
		t.Errorf("%s = %s, want %d places", quotientLabel(a, b), got.String(), DivisionPlaces)
	}
	half := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Mul(big.NewInt(2), new(big.Int).Exp(big.NewInt(10), big.NewInt(DivisionPlaces), nil)))
	difference := new(big.Rat).Sub(ratOfDecimal(got), exact)
	if difference.Abs(difference).Cmp(half) > 0 {
		t.Errorf("%s = %s, more than half a unit of the 16th place from the exact quotient", quotientLabel(a, b), got.String())
	}
	return false
}

// pairs genera operandos: exponentes de -4 a 2 (los positivos son los de un
// decimal de un recurso, 1e1, cuya escala es 0, el piso de H2), signos en los
// dos, ceros, y divisores con y sin primos distintos de 2 y 5.
func pairs(seed int64, n int, f func(a, b decimal.Decimal)) {
	rng := rand.New(rand.NewSource(seed))
	divisors := []int64{1, 2, 4, 5, 8, 10, 16, 20, 25, 40, 50, 100, 125, 128, 200, 250, 1024, 3125, 3, 6, 7, 9, 11, 12, 13, 15, 21, 30, 33, 49, 70, 99, 101}
	for range n {
		a := int64(rng.Intn(2_000_001) - 1_000_000)
		if rng.Intn(12) == 0 {
			a = 0
		}
		b := divisors[rng.Intn(len(divisors))]
		if rng.Intn(3) == 0 {
			b = int64(rng.Intn(9_999) + 1)
		}
		if rng.Intn(2) == 0 {
			b = -b
		}
		f(decimal.New(a, int32(rng.Intn(7)-4)), decimal.New(b, int32(rng.Intn(7)-4)))
	}
}

func TestDivisionOfDecimalsFollowsThePreferredScaleOrSixteenPlaces(t *testing.T) {
	terminating, recurring := 0, 0
	pairs(41, 1500, func(a, b decimal.Decimal) {
		got, err := NewDecimalFromDecimal(a).Divide(NewDecimalFromDecimal(b))
		if err != nil {
			t.Fatalf("%s: %v", quotientLabel(a, b), err)
		}
		if checkQuotient(t, a, b, got.Value()) {
			terminating++
		} else {
			recurring++
		}
	})
	// el generador ejercita las dos ramas
	if terminating < 400 || recurring < 200 {
		t.Errorf("%d terminating and %d recurring pairs generated, want at least 400 and 200", terminating, recurring)
	}
}

// Un Quantity dividido por un número aplica la misma regla a su valor (H2, H3),
// con el divisor con signo: la propiedad de arriba, con su propio oráculo de
// big.Rat y no con el Decimal.Divide de producción.
func TestDivisionOfAQuantityByANumberFollowsTheSameRule(t *testing.T) {
	negatives := 0
	pairs(42, 800, func(a, b decimal.Decimal) {
		got, err := NewQuantityFromDecimal(a, "mg").Divide(b)
		if err != nil {
			t.Fatalf("%s 'mg': %v", quotientLabel(a, b), err)
		}
		if got.Unit() != "mg" {
			t.Errorf("%s 'mg' has unit %q", quotientLabel(a, b), got.Unit())
		}
		checkQuotient(t, a, b, got.Value())
		if b.Sign() < 0 {
			negatives++
		}
	})
	if negatives < 200 {
		t.Errorf("%d negative divisors generated, want at least 200", negatives)
	}
}

// Los operandos fuera de DecimalDigits no se dividen (revisión de código 1,
// hallazgo 4): un decimal de 1e5000000 que un recurso guarda escribiría cinco
// millones de dígitos, y el cociente de la API, como el operador, desborda.
func TestDivisionOfAnOperandBeyondTheBoundOverflowsAtOnce(t *testing.T) {
	huge := decimal.New(1, 5_000_000)
	started := time.Now()
	if _, err := NewDecimalFromDecimal(MustDecimal("1").value).Divide(NewDecimalFromDecimal(huge)); !errors.Is(err, ErrDecimalRange) {
		t.Errorf("1 / 1e5000000: %v, want ErrDecimalRange", err)
	}
	if _, err := NewDecimalFromDecimal(huge).Divide(MustDecimal("3")); !errors.Is(err, ErrDecimalRange) {
		t.Errorf("1e5000000 / 3: %v, want ErrDecimalRange", err)
	}
	if _, err := NewQuantityFromDecimal(decimal.New(1, 1), "mg").Divide(huge); !errors.Is(err, ErrDecimalRange) {
		t.Errorf("10 'mg' / 1e5000000: %v, want ErrDecimalRange", err)
	}
	if _, err := NewQuantityFromDecimal(huge, "mg").Divide(decimal.New(3, 0)); !errors.Is(err, ErrDecimalRange) {
		t.Errorf("1e5000000 'mg' / 3: %v, want ErrDecimalRange", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("took %v, want an answer without expanding the operand", elapsed)
	}
}

// MeanOf no acota el total, solo el promedio (C2), y un promedio fuera del
// rango desborda (hallazgo 2).
func TestMeanOfBoundsTheMeanAndNotTheTotal(t *testing.T) {
	total := NewDecimalFromDecimal(decimal.New(18, 999)) // 18e999: 1001 dígitos, fuera
	if mean, ok := MeanOf(total, 2); !ok || mean.String() != "9"+strings.Repeat("0", 999) {
		t.Errorf("mean of 18e999 over 2 = %v (%v), want 9e999", mean, ok)
	}
	if _, ok := MeanOf(NewDecimalFromDecimal(decimal.New(18, 999)), 1); ok {
		t.Error("a mean of 18e999 is in the range, want an overflow")
	}
	if _, ok := MeanOf(NewQuantityFromDecimal(decimal.New(9, 1002), "mg"), 2); ok {
		t.Error("a mean of 4.5e1002 'mg' is in the range, want an overflow")
	}
	if mean, ok := MeanOf(NewQuantityFromDecimal(decimal.New(40, -1), "mg"), 4); !ok || mean.String() != "1.0 'mg'" {
		t.Errorf("4.0 'mg' over 4 = %v (%v), want 1.0 'mg'", mean, ok)
	}
}

// Una cuenta que no es positiva no es un promedio, y no se divide (revisión de
// código 2, hallazgo 3): MeanOf(1, 0) se colgaba y MeanOf(0.00, 0) daba 0.00.
func TestMeanOfACountThatIsNotPositiveIsNoMean(t *testing.T) {
	for _, count := range []int64{0, -1, -1000, math.MinInt64} {
		for _, total := range []Value{MustDecimal("1"), MustDecimal("0.00"), NewQuantityFromDecimal(decimal.New(1, 0), "mg")} {
			if mean, ok := MeanOf(total, count); ok {
				t.Errorf("MeanOf(%v, %d) = %v, want no mean", total, count, mean)
			}
		}
	}
}

// Un total fuera de lo que el motor guarda no entra en DivRound, que entra en
// pánico con un exponente de 2^31, pero uno oversized con un promedio dentro del
// rango sigue dando su promedio (hallazgo 4). Los valores son de las reglas: un
// promedio es el total entre la cuenta, y está en el rango si su parte entera
// tiene a lo sumo 1000 dígitos.
func TestMeanOfAnOversizedTotal(t *testing.T) {
	for _, exponent := range []int32{math.MaxInt32, math.MaxInt32 - 1, 1 << 30, 5000, 1021, math.MinInt32, -5000} {
		for _, total := range []Value{NewDecimalFromDecimal(decimal.New(1, exponent)), NewQuantityFromDecimal(decimal.New(7, exponent), "mg")} {
			if mean, ok := MeanOf(total, 1); ok {
				t.Errorf("MeanOf(1e%d, 1) = %.40v, want no mean", exponent, mean)
			}
		}
	}
	// 1e1011 entre 1e18 es 1e993: un total fuera del rango, un promedio dentro
	mean, ok := MeanOf(NewDecimalFromDecimal(decimal.New(1, 1011)), 1_000_000_000_000_000_000)
	if want := "1" + strings.Repeat("0", 993); !ok || mean.String() != want {
		t.Errorf("1e1011 over 1e18 = %.30v (%v), want 1e993", mean, ok)
	}
	// y el mismo con una cantidad: 18e1010 entre 2 es 9e1010, fuera del rango
	if _, ok := MeanOf(NewQuantityFromDecimal(decimal.New(18, 1010), "mg"), 2); ok {
		t.Error("9e1010 'mg' is in the range, want an overflow")
	}
	// un coeficiente de dos millones de bits no tiene un promedio en el rango y
	// no se divide
	huge := decimal.NewFromBigInt(new(big.Int).Lsh(big.NewInt(1), 2_000_000), 0)
	started := time.Now()
	if _, ok := MeanOf(NewDecimalFromDecimal(huge), 3); ok {
		t.Error("the mean of 2^2000000 is in the range, want an overflow")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("took %v, want an answer without dividing the total", elapsed)
	}
}

// El divisor 2^10000000 se rechaza por el largo de su coeficiente, sin contar
// sus dígitos (hallazgo 6): contarlos cuesta una potencia de diez, 107 ms contra
// 0.23 ms de InDecimalRange.
func TestDivisionByAHugeCoefficientIsRejectedByItsBitLength(t *testing.T) {
	huge := decimal.NewFromBigInt(new(big.Int).Lsh(big.NewInt(1), 10_000_000), 0)
	best := time.Hour
	for range 5 {
		started := time.Now()
		if _, err := MustDecimal("1").Divide(NewDecimalFromDecimal(huge)); !errors.Is(err, ErrDecimalRange) {
			t.Fatalf("1 / 2^10000000: %v, want ErrDecimalRange", err)
		}
		best = min(best, time.Since(started))
	}
	if best > 20*time.Millisecond {
		t.Errorf("the rejection took %v at best, want a few milliseconds", best)
	}
}

// Un divisor 5^1400, dentro del rango, no cuesta una división por factor: sus
// cinco se cuentan por lotes (hallazgo 5). Su cociente tiene 1400 lugares, más
// que DecimalDigits, y se redondea a 16: 1/5^1400 es 0.0000000000000000.
func TestDivisionByAPowerOfFiveCountsItsFactorsInBatches(t *testing.T) {
	got, err := MustDecimal("1").Divide(NewDecimalFromDecimal(decimal.NewFromBigInt(new(big.Int).Exp(big.NewInt(5), big.NewInt(1400), nil), 0)))
	if err != nil || got.String() != "0.0000000000000000" {
		t.Fatalf("1 / 5^1400 = %v (%v), want 0.0000000000000000", got, err)
	}
	// contra una división por cada cinco, en la misma corrida: 5^1400 son 1400
	// cocientes de 3250 bits uno por uno y unas 22 por lotes
	five := big.NewInt(5)
	power := new(big.Int).Exp(five, big.NewInt(1400), nil)
	oneByOne, batched := time.Hour, time.Hour
	for range 30 {
		started := time.Now()
		n, quotient, remainder := new(big.Int).Set(power), new(big.Int), new(big.Int)
		for {
			quotient.QuoRem(n, five, remainder)
			if remainder.Sign() != 0 {
				break
			}
			n, quotient = quotient, n
		}
		oneByOne = min(oneByOne, time.Since(started))
		started = time.Now()
		removeFactor(new(big.Int).Set(power), five)
		batched = min(batched, time.Since(started))
	}
	if batched*5 > oneByOne {
		t.Errorf("removeFactor took %v and one division per factor %v: want at least 5 times less", batched, oneByOne)
	}
	// y 5^k, k <= 1000, termina con k lugares: 1 / 5^3 es 0.008
	for k := int64(0); k <= 1000; k += 7 {
		divisor := decimal.NewFromBigInt(new(big.Int).Exp(big.NewInt(5), big.NewInt(k), nil), 0)
		got, err := MustDecimal("1").Divide(NewDecimalFromDecimal(divisor))
		if err != nil {
			t.Fatal(err)
		}
		// 1/5^k = 2^k / 10^k: k lugares y el coeficiente 2^k
		want := decimal.NewFromBigInt(new(big.Int).Lsh(big.NewInt(1), uint(k)), int32(-k))
		if got.Value().Cmp(want) != 0 || int64(got.Value().Exponent()) != -k {
			t.Errorf("1 / 5^%d has %d places, want %d and the value 2^%d / 10^%d", k, -got.Value().Exponent(), k, k, k)
		}
	}
}

// removeFactor cuenta los cinco de cualquier potencia, con restos de otros
// primos y a través de los lotes.
func TestRemoveFactorCountsEveryPower(t *testing.T) {
	five := big.NewInt(5)
	for k := 0; k <= 300; k++ {
		for _, rest := range []int64{1, 3, 7, 4, 1000003} {
			n := new(big.Int).Exp(five, big.NewInt(int64(k)), nil)
			n.Mul(n, big.NewInt(rest))
			if got := removeFactor(n, five); got != k || n.Cmp(big.NewInt(rest)) != 0 {
				t.Fatalf("5^%d * %d: counted %d and left %v", k, rest, got, n)
			}
		}
	}
}

// SumQuantities no depende del orden de sus ítems (revisión de código 2,
// hallazgo 1): todas las permutaciones dan el mismo valor, o todas dan vacío.
// Los valores salen de las reglas: la unidad final es la más fina a la que se
// convierten todas, directamente; el que ya está en ella conserva su escala, el
// convertido pierde los ceros de la conversión y el total lleva la mayor escala;
// de un calendario a un UCUM el resultado se nombra en el calendario.
func TestSumQuantitiesDoesNotDependOnTheOrder(t *testing.T) {
	cases := []struct {
		name  string
		items []string
		want  string // "" es vacío
	}{
		// + de un año y un segundo es vacío, así que la suma lo es, por donde se empiece
		{"year, day and second", []string{"1 year", "1 day", "1 's'"}, ""},
		{"year and second", []string{"1 year", "1 's'"}, ""},
		{"year and day", []string{"1 year", "1 day"}, "366 day"},
		{"day and second", []string{"1 day", "1 's'"}, "86401 seconds"},
		{"UCUM year and day", []string{"1 'a'", "1 day"}, "366.25 day"},
		{"UCUM year and second", []string{"1 'a'", "1 's'"}, "31557601 's'"},
		{"three masses", []string{"1 'g'", "1 'mg'", "0.0015 'g'"}, "1002.5 'mg'"},
		{"a converted scale is lost", []string{"1.00 'g'", "1 'mg'"}, "1001 'mg'"},
		{"a written scale is kept", []string{"2.00 'mg'", "1 'g'"}, "1002.00 'mg'"},
		{"mass and length", []string{"1 'g'", "1 'm'", "1 'mg'"}, ""},
		{"a special unit, twice", []string{"1 'Cel'", "2 'Cel'", "0.5 'Cel'"}, "3.5 'Cel'"},
		{"a special unit and another", []string{"1 'Cel'", "1 'K'", "1 'Cel'"}, ""},
		// 1e-18 minute son 6e-17 s, y la suma lleva los 17 lugares de la conversión
		{"a conversion keeps its exact factor", []string{"0.000000000000000001 minute", "1 's'"}, "1.00000000000000006 seconds"},
		// year llega a second y no a 's', que valen lo mismo: la unidad final es second
		// (el año de 365 días son 31536000 s), y es la misma en las seis órdenes
		{"year, a UCUM second and a calendar second", []string{"1 year", "1 's'", "1 second"}, "31536002 second"},
		{"the same, with minutes and hours", []string{"0.000000000000000001 minute", "1 'min'", "1 hour"}, "61.000000000000000001 minutes"},
	}
	for _, c := range cases {
		permute(len(c.items), func(order []int) {
			quantities := make([]Quantity, len(order))
			for i, k := range order {
				value, unit, _ := strings.Cut(c.items[k], " ")
				quantities[i] = NewQuantityFromDecimal(decimal.RequireFromString(value), strings.Trim(unit, "'"))
			}
			total, ok := SumQuantities(quantities)
			got := ""
			if ok {
				got = total.String()
			}
			if got != c.want {
				t.Errorf("%s: order %v sums to %q, want %q", c.name, order, got, c.want)
			}
		})
	}
}

// permute llama a visit con cada permutación de 0..n-1.
func permute(n int, visit func([]int)) {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	var rec func(k int)
	rec = func(k int) {
		if k == n {
			visit(order)
			return
		}
		for i := k; i < n; i++ {
			order[k], order[i] = order[i], order[k]
			rec(k + 1)
			order[k], order[i] = order[i], order[k]
		}
	}
	rec(0)
}

// La unidad final se elige con un número lineal de cambios de unidad en las unidades
// (revisión de código 3, hallazgo R4): 256 unidades con anotación valen lo
// mismo y la primera, por texto, es la final. Todas contra todas serían 65,792.
func TestFinestUnitConvertsLinearlyInTheUnits(t *testing.T) {
	units := make([]string, 256)
	for i := range units {
		units[i] = fmt.Sprintf("mg{a%03d}", i)
	}
	conversions := 0
	counted := func(from, to string) (decimal.Decimal, error) {
		conversions++
		return unitStep(from, to)
	}
	unit, ok := finestUnit(units, counted)
	if !ok || unit != units[0] {
		t.Errorf("finestUnit = %q (%v), want %q", unit, ok, units[0])
	}
	if conversions > 4*len(units) {
		t.Errorf("%d conversions for %d units, want at most %d", conversions, len(units), 4*len(units))
	}
	// la final es la última por texto: 255 g con anotación y un ug. Probar cada
	// candidato contra todas, con cada g fallando en el ug del final, son 65,280
	// cambios de unidad
	units = units[:255]
	for i := range units {
		units[i] = fmt.Sprintf("g{a%03d}", i)
	}
	units = append(units, "ug")
	conversions = 0
	if unit, ok := finestUnit(units, counted); !ok || unit != "ug" {
		t.Errorf("finestUnit(255 g and ug) = %q (%v), want ug", unit, ok)
	}
	if conversions > 4*len(units) {
		t.Errorf("%d conversions for %d units, want at most %d", conversions, len(units), 4*len(units))
	}
	// y con unidades de distinto valor sigue siendo la más fina: g, mg y ug
	if unit, ok := finestUnit([]string{"g", "mg", "ug"}, unitStep); !ok || unit != "ug" {
		t.Errorf("finestUnit(g, mg, ug) = %q (%v), want ug", unit, ok)
	}
}

// Un operando fuera del rango no se suma (hallazgo R6): 1e5000000 'g' se
// rechaza de inmediato y sin reservar su escritura (18 MB y 253 ms antes).
func TestSumQuantitiesRejectsAnOperandBeyondTheBound(t *testing.T) {
	huge := NewQuantityFromDecimal(decimal.New(1, 5_000_000), "g")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	_, ok := SumQuantities([]Quantity{huge})
	elapsed := time.Since(started)
	runtime.ReadMemStats(&after)
	if ok {
		t.Error("the sum of 1e5000000 'g' is in the range, want an overflow")
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
		t.Errorf("the rejection allocated %d bytes, want less than a megabyte", allocated)
	}
	if elapsed > 20*time.Millisecond {
		t.Errorf("the rejection took %v, want an answer without writing the operand", elapsed)
	}
	if _, both := SumQuantities([]Quantity{NewQuantityFromDecimal(decimal.New(1, 1), "mg"), huge}); both {
		t.Error("the sum with 1e5000000 'g' is in the range, want an overflow")
	}
	// el total sí puede pasar el rango, para que el promedio lo acote: dos 9e999
	nine := NewQuantityFromDecimal(decimal.New(9, 999), "g")
	total, ok := SumQuantities([]Quantity{nine, nine})
	if !ok || total.Value().Cmp(decimal.New(18, 999)) != 0 {
		t.Errorf("9e999 + 9e999 = %v (%v), want 18e999", total, ok)
	}
}

// Un cociente con un desplazamiento enorme y sin ceros que contar no cuenta los
// ceros del final uno a uno (hallazgo R5): 10^1999 x 10^-1000 entre 1 costaba
// 903 µs y es un cociente más.
func TestDivisionWithAHugeShiftDoesNotCountZerosOneByOne(t *testing.T) {
	dividend := NewDecimalFromDecimal(decimal.NewFromBigInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(1999), nil), -1000))
	best := time.Hour
	for range 30 {
		started := time.Now()
		got, err := dividend.Divide(MustDecimal("1"))
		if err != nil {
			t.Fatal(err)
		}
		best = min(best, time.Since(started))
		// 10^999 entre 1, con la escala de 1000 lugares del dividendo
		if want := "1" + strings.Repeat("0", 999) + "." + strings.Repeat("0", 1000); got.String() != want {
			t.Fatalf("10^999 / 1 = %.20s…, want %.20s…", got.String(), want)
		}
	}
	if best > 300*time.Microsecond {
		t.Errorf("the division took %v at best, want a few microseconds, not the 903 µs of one division per zero", best)
	}
	// y con ceros que contar, por lotes: 10^999 x 10^-100 entre 1e999 es 10^-100,
	// 100 lugares, con 999 ceros de coeficiente por contar
	counted := NewDecimalFromDecimal(decimal.NewFromBigInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(999), nil), -100))
	if got, err := counted.Divide(NewDecimalFromDecimal(decimal.New(1, 999))); err != nil || got.String() != "0."+strings.Repeat("0", 99)+"1" {
		t.Errorf("10^899 / 1e999 = %.30v (%v), want 1e-100", got, err)
	}
	// y con ceros que contar, por lotes: 10^1999 x 10^-2000 es 0.1, un lugar
	tenth := NewDecimalFromDecimal(decimal.NewFromBigInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(1999), nil), -2000))
	if got, err := tenth.Divide(MustDecimal("1")); err == nil {
		t.Errorf("an operand of 2000 places divided: %v", got)
	}
	almost := NewDecimalFromDecimal(decimal.NewFromBigInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(1000), nil), -1000))
	// 10^1000 x 10^-1000 es 1, de 1000 lugares de escala, y entre 4 es 0.25 a 1000 lugares
	if got, err := almost.Divide(MustDecimal("4")); err != nil || got.String() != "0.25"+strings.Repeat("0", 998) {
		t.Errorf("1.000…/4 = %.30v (%v), want 0.25 followed by zeros up to 1000 places", got, err)
	}
}

// Un promedio de 1e999 y 1e-999 está en el rango aunque su suma lleve 1999
// dígitos (hallazgo R1): la guarda cuenta el exponente.
func TestMeanOfATotalWithManyDigitsAndANegativeExponent(t *testing.T) {
	total := decimal.New(1, 999).Add(decimal.New(1, -999))
	mean, ok := MeanOf(NewDecimalFromDecimal(total), 2)
	// 5e998 + 5e-1000: 999 dígitos enteros y 1000 decimales
	want := "5" + strings.Repeat("0", 998) + "." + strings.Repeat("0", 999) + "5"
	if !ok || mean.String() != want {
		t.Errorf("mean of 1e999 and 1e-999 = %.30v (%v), want 5e998 + 5e-1000", mean, ok)
	}
	// la misma suma de una cantidad
	quantity, ok := MeanOf(NewQuantityFromDecimal(total, "g"), 2)
	if !ok || quantity.String() != want+" 'g'" {
		t.Errorf("mean of 1e999 and 1e-999 'g' = %.30v (%v), want 5e998 + 5e-1000 'g'", quantity, ok)
	}
	// un total de 1e1019 y un divisor de 10 dígitos tiene 1010 dígitos enteros: fuera
	if _, ok := MeanOf(NewDecimalFromDecimal(decimal.New(1, 1019)), 1_000_000_000); ok {
		// 1e1019/1e9 = 1e1010, 1011 dígitos
		t.Error("a mean of 1011 integer digits is in the range, want an overflow")
	}
}

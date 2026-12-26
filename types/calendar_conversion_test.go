package types

import (
	"math"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/gofhir/fhirpath/internal/decimals"
)

// Plan 042 (A2, T5): la API pública de Quantity guarda el rango del operando
// antes de hacer racional su valor, como lo hace la ruta de la expresión
// (funcs/conversion.go). Un exponente fuera de DecimalDigits no se convierte
// por ninguno de los dos caminos, y la guarda va antes de Rat(): un exponente
// de dos mil millones no se expande, no se espera (CONFORMANCE.md, rango de
// conversión: "Operations that cause arithmetic overflow or underflow will
// result in empty").

// withinSeconds corre f y falla la prueba si tarda: una guarda ausente expande
// 10^exponente y no vuelve.
func withinSeconds(t *testing.T, name string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: no terminó: el operando se expandió antes de guardar su rango", name)
	}
}

func TestConvertToRefusesAnOperandBeyondTheBoundBeforeExpandingIt(t *testing.T) {
	exponents := []int32{-1001, 1001, -1 << 20, 1 << 20, math.MinInt32, math.MaxInt32, -2000000000, 2000000000}
	conversions := []struct{ from, to, why string }{
		{"minute", "second", "calendar to calendar"},
		{"year", "month", "year against month"},
		{"minute", "s", "calendar to its UCUM twin"},
		{"year", "ks", "calendar year across to UCUM"},
		{"min", "s", "UCUM to UCUM"},
		{"s", "minute", "UCUM to the keyword"},
	}
	for _, exponent := range exponents {
		for _, c := range conversions {
			q := NewQuantityFromDecimal(decimal.New(1, exponent), c.from)
			withinSeconds(t, c.why, func() {
				if got, ok := q.ConvertTo(c.to); ok {
					t.Errorf("1e%d %s in %s (%s) = %s, want no conversion", exponent, c.from, c.to, c.why, got)
				}
			})
		}
	}
}

func TestOperandsBeyondTheBoundDoNotAddOrCompareByConverting(t *testing.T) {
	one := NewQuantityFromDecimal(decimal.NewFromInt(1), "second")
	for _, exponent := range []int32{-1001, 1001, math.MinInt32, math.MaxInt32} {
		far := NewQuantityFromDecimal(decimal.New(1, exponent), "minute")
		withinSeconds(t, "Add", func() {
			if sum, err := far.Add(one); err == nil {
				t.Errorf("1e%d minute + 1 second = %s, want an error", exponent, sum)
			}
			if sum, err := one.Add(far); err == nil {
				t.Errorf("1 second + 1e%d minute = %s, want an error", exponent, sum)
			}
			if difference, err := far.Subtract(one); err == nil {
				t.Errorf("1e%d minute - 1 second = %s, want an error", exponent, difference)
			}
		})
		withinSeconds(t, "SumQuantities", func() {
			if total, ok := SumQuantities([]Quantity{far, one}); ok {
				t.Errorf("sum of 1e%d minute and 1 second = %s, want none", exponent, total)
			}
		})
		withinSeconds(t, "Equivalent", func() {
			if far.Equivalent(one) || one.Equivalent(far) {
				t.Errorf("1e%d minute ~ 1 second, want false", exponent)
			}
		})
	}
}

// El borde mismo, dentro: 1000 lugares y 1000 dígitos se convierten.
func TestConvertToAcceptsAnOperandAtTheBound(t *testing.T) {
	smallest := NewQuantityFromDecimal(decimal.New(1, -1000), "minute")
	got, ok := smallest.ConvertTo("second")
	if !ok || !got.Value().Equal(decimal.New(6, -999)) {
		t.Errorf("1e-1000 minute in seconds = %s (%v), want 6e-999", got, ok)
	}
	ucum, ok := NewQuantityFromDecimal(decimal.New(1, -1000), "min").ConvertTo("s")
	if !ok || !ucum.Value().Equal(decimal.New(6, -999)) {
		t.Errorf("1e-1000 'min' in seconds = %s (%v), want 6e-999", ucum, ok)
	}
}

// A3: una conversión distinta de cero por debajo de 10^-1000 es vacía, y 10^-1000
// mismo se conserva; en los dos caminos.
func TestAConversionBelowTheSmallestDecimalIsEmpty(t *testing.T) {
	for _, c := range []struct {
		from, to string
		value    decimal.Decimal
		want     decimal.Decimal
		ok       bool
		rule     string
	}{
		{"millisecond", "second", decimal.New(1, -1000), decimal.Decimal{}, false, "1e-1000 ms is 1e-1003 s"},
		{"millisecond", "second", decimal.New(1, -998), decimal.Decimal{}, false, "1e-998 ms is 1e-1001 s"},
		{"millisecond", "second", decimal.New(1, -997), decimal.New(1, -1000), true, "1e-997 ms is 1e-1000 s, the smallest"},
		{"ms", "s", decimal.New(1, -1000), decimal.Decimal{}, false, "UCUM: 1e-1000 ms is 1e-1003 s"},
		{"ms", "s", decimal.New(1, -997), decimal.New(1, -1000), true, "UCUM: 1e-997 ms is 1e-1000 s"},
		{"millisecond", "second", decimal.Zero, decimal.Zero, true, "zero stays zero"},
		{"ms", "s", decimal.Zero, decimal.Zero, true, "UCUM: zero stays zero"},
	} {
		got, ok := NewQuantityFromDecimal(c.value, c.from).ConvertTo(c.to)
		if ok != c.ok || (ok && !got.Value().Equal(c.want)) {
			t.Errorf("%s: %se%d %s in %s = %s (%v), want %s (%v)", c.rule, c.value.Coefficient(), c.value.Exponent(), c.from, c.to, got, ok, c.want, c.ok)
		}
	}
}

// La cota de lo exacto es la del motor: decimals no importa types, así que las
// dos constantes se atan aquí (plan 042, D4b).
func TestTheExactBoundOfAConversionIsTheEnginesBound(t *testing.T) {
	if decimals.ExactPlaces != DecimalDigits {
		t.Errorf("decimals.ExactPlaces = %d, DecimalDigits = %d", decimals.ExactPlaces, DecimalDigits)
	}
	if decimals.RepeatingPlaces != 34 {
		t.Errorf("decimals.RepeatingPlaces = %d, want 34 (what a UCUM conversion has always kept)", decimals.RepeatingPlaces)
	}
}

// La conversión de calendario, con su camino corto, da lo mismo que el racional
// exacto escrito por decimals.FromRat (plan 042, D1 y D2). Los largos se
// escriben aquí, en milisegundos, de lo que dice el texto de 3.0.0; un año
// contra un mes es 12.
func TestTheCalendarConversionIsTheExactRational(t *testing.T) {
	const day = 86400 * 1000
	lengths := map[string]int64{
		"year": 365 * day, "month": 30 * day, "week": 7 * day, "day": day,
		"hour": 3600 * 1000, "minute": 60 * 1000, "second": 1000, "millisecond": 1,
	}
	ratio := func(from, to string) *big.Rat {
		switch {
		case from == "year" && to == "month":
			return big.NewRat(12, 1)
		case from == "month" && to == "year":
			return big.NewRat(1, 12)
		}
		return big.NewRat(lengths[from], lengths[to])
	}
	// valores con 0, pocos y muchos lugares, y de signo y tamaño distintos
	values := []string{"0", "1", "-1", "1.5", "-2.25", "7", "60", "3", "0.001", "0.1", "12345.6789", "1e0"}
	for places := 1; places <= 40; places += 3 {
		values = append(values, "0."+strings.Repeat("0", places-1)+"1", "-0."+strings.Repeat("0", places-1)+"7")
	}
	values = append(values, "0."+strings.Repeat("0", 999)+"1", "9"+strings.Repeat("9", 40)+".5", "123456789012345678901234567890.123456789")
	for from := range lengths {
		for to := range lengths {
			if from == to {
				continue
			}
			for _, text := range values {
				value, err := decimal.NewFromString(strings.TrimSuffix(text, "e0"))
				if err != nil {
					t.Fatal(err)
				}
				want, wantOK := longDivision(new(big.Rat).Mul(ratio(from, to), value.Rat()))
				got, handled, err := convertCalendar(value, from, to)
				if !handled || (err == nil) != wantOK {
					t.Errorf("%s %s in %s: handled %v, error %v, want ok %v", text, from, to, handled, err, wantOK)
					continue
				}
				if wantOK && (got.Exponent() != want.Exponent() || got.Coefficient().Cmp(want.Coefficient()) != 0) {
					t.Errorf("%s %s in %s = %se%d, want %se%d", text, from, to, got.Coefficient(), got.Exponent(), want.Coefficient(), want.Exponent())
				}
			}
		}
	}
}

// longDivision escribe un racional como la división larga a mano, sin pasar por
// decimals.FromRat: exacto si termina en 1000 lugares; si no, 34 lugares
// redondeados al más lejano de cero en el empate (D1, D2); ok es falso para un
// valor distinto de cero que 10^-1000 no alcanza (A3). Revisión de código 1,
// hallazgo 5: el esperado no sale del código que se prueba.
func longDivision(r *big.Rat) (decimal.Decimal, bool) {
	if r.Sign() == 0 {
		return decimal.New(0, 0), true
	}
	negative := r.Sign() < 0
	num := new(big.Int).Abs(r.Num())
	den := r.Denom()
	ten := big.NewInt(10)
	digits := new(big.Int)
	remainder := new(big.Int)
	whole, rest := new(big.Int).QuoRem(num, den, remainder)
	digits.Set(whole)
	places := 0
	for remainder.Sign() != 0 && places < decimals.ExactPlaces {
		remainder.Mul(remainder, ten)
		digit, next := new(big.Int).QuoRem(remainder, den, rest)
		remainder.Set(next)
		digits.Mul(digits, ten).Add(digits, digit)
		places++
	}
	if remainder.Sign() != 0 {
		// no termina en 1000 lugares: 34 lugares, el último redondeado
		places = decimals.RepeatingPlaces
		scaled := new(big.Int).Mul(num, new(big.Int).Exp(ten, big.NewInt(int64(places)), nil))
		quotient, rem := new(big.Int).QuoRem(scaled, den, new(big.Int))
		digits.Set(quotient)
		if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(den) >= 0 {
			digits.Add(digits, big.NewInt(1))
		}
		if digits.Sign() == 0 {
			// 34 lugares lo escriben como 0 (D2); por debajo de 10^-1000 no hay valor (A3)
			floor := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Exp(ten, big.NewInt(decimals.ExactPlaces), nil))
			if new(big.Rat).Abs(r).Cmp(floor) < 0 {
				return decimal.Decimal{}, false
			}
			return decimal.New(0, 0), true
		}
	}
	// sin ceros a la derecha
	for places > 0 && new(big.Int).Mod(digits, ten).Sign() == 0 {
		digits.Quo(digits, ten)
		places--
	}
	return signed(digits, negative, places), true
}

func signed(digits *big.Int, negative bool, places int) decimal.Decimal {
	if negative {
		digits = new(big.Int).Neg(digits)
	}
	return decimal.NewFromBigInt(digits, -int32(places))
}

// Revisión de código 1, hallazgos 2 y 3: la suma y la resta pedian solo al
// operando que se convierte estar dentro de la cota, y ConvertTo devolvia la
// misma cantidad fuera de ella o un resultado fuera de ella.
func TestAnOperandBeyondTheBoundFailsInEitherOrderAndUnit(t *testing.T) {
	tiny := NewQuantityFromDecimal(decimal.New(1, -1001), "second")
	huge := NewQuantityFromDecimal(decimal.New(1, 1001), "second")
	minute := NewQuantityFromDecimal(decimal.NewFromInt(1), "minute")
	// los que se cancelan dan un resultado dentro de la cota: solo la guarda de los
	// operandos los rechaza
	for _, pair := range [][2]Quantity{{tiny, minute}, {minute, tiny}, {huge, minute}, {minute, huge}, {tiny, tiny.Negate()}, {huge, huge.Negate()}, {tiny, tiny}, {huge, huge}} {
		if got, err := pair[0].Add(pair[1]); err == nil {
			t.Errorf("%v + %v = %v, want an error: an operand is beyond the bound", pair[0], pair[1], got)
		}
		if got, err := pair[0].Subtract(pair[1]); err == nil {
			t.Errorf("%v - %v = %v, want an error: an operand is beyond the bound", pair[0], pair[1], got)
		}
	}
}

func TestConvertToHoldsTheBoundOnEveryPath(t *testing.T) {
	for _, row := range []struct {
		rule        string
		value       decimal.Decimal
		from, to    string
		wantConvert bool
	}{
		{"an operand past the bound is not converted, even to its own unit", decimal.New(1, -1001), "min", "min", false},
		{"the same, from a calendar unit", decimal.New(1, -1001), "minute", "minute", false},
		{"1e998 years is 3.1536e1005 seconds: past the bound (365 days/year, 86400 s/day)", decimal.New(1, 998), "year", "second", false},
		{"1e998 'a' is 3.1557…e1005 's' (UCUM, 365.25 days)", decimal.New(1, 998), "a", "s", false},
		{"1e990 years is 3.1536e997 seconds: inside", decimal.New(1, 990), "year", "second", true},
		{"the own unit at the bound is kept", decimal.New(1, 999), "min", "min", true},
	} {
		_, ok := NewQuantityFromDecimal(row.value, row.from).ConvertTo(row.to)
		if ok != row.wantConvert {
			t.Errorf("%s: ConvertTo ok = %v, want %v", row.rule, ok, row.wantConvert)
		}
	}
}

// Revisión de código 2, hallazgo 3: el resultado de una suma o resta públicas
// también guarda la cota, aunque los dos operandos estén dentro de ella.
func TestASumOrDifferenceBeyondTheBoundIsAnError(t *testing.T) {
	big9 := NewQuantityFromDecimal(decimal.New(9, 999), "m") // 9e999, el mayor que cabe cerca
	if _, err := big9.Add(big9); err == nil {
		t.Error("9e999 m + 9e999 m = 1.8e1000 m: want an error, it is past the bound")
	}
	if _, err := big9.Subtract(big9.Negate()); err == nil {
		t.Error("9e999 m - (-9e999 m) = 1.8e1000 m: want an error, it is past the bound")
	}
	// y dentro de la cota, la suma sigue siendo la suma: 4e999 + 4e999 = 8e999
	four := NewQuantityFromDecimal(decimal.New(4, 999), "m")
	sum, err := four.Add(four)
	if err != nil || !sum.Value().Equal(decimal.New(8, 999)) {
		t.Errorf("4e999 m + 4e999 m = %v, %v, want 8e999 m", sum, err)
	}
}

// El orden de un paso que el decimal no escribe sale del racional: la posición de
// su primer dígito. 1/(3·10^40) = 3.33…e-41 (34 lugares lo escriben como cero) y
// 1/(3·10^1003) = 3.33…e-1004 (menos de lo que el motor guarda).
func TestTheOrderOfAStepComesFromTheRational(t *testing.T) {
	pow := func(n int64) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(n), nil) }
	for _, row := range []struct {
		rule string
		step *big.Rat
		want decimal.Decimal
	}{
		{"1/(3e40) = 3.3e-41", new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Mul(big.NewInt(3), pow(40))), decimal.New(1, -41)},
		{"1/(3e1003) = 3.3e-1004", new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Mul(big.NewInt(3), pow(1003))), decimal.New(1, -1004)},
		{"1e-1003 is exact, its own order", new(big.Rat).SetFrac(big.NewInt(1), pow(1003)), decimal.New(1, -1003)},
		{"7e5 is written: 700000, whose order is 5", new(big.Rat).SetInt(new(big.Int).Mul(big.NewInt(7), pow(5))), decimal.New(7, 5)},
	} {
		got := stepOf(row.step)
		if got.NumDigits()+int(got.Exponent()) != row.want.NumDigits()+int(row.want.Exponent()) {
			t.Errorf("%s: stepOf has its first digit at %d, want %d", row.rule, got.NumDigits()+int(got.Exponent()), row.want.NumDigits()+int(row.want.Exponent()))
		}
	}
	for _, row := range []struct {
		rule string
		step decimal.Decimal
		want decimal.Decimal
	}{
		{"1/60 = 0.0166…: first digit at 10^-2", decimal.NewFromInt(60), decimal.New(1, -2)},
		{"1/1000 = 10^-3 exactly", decimal.NewFromInt(1000), decimal.New(1, -3)},
		{"1/(1.5e1003) = 6.6e-1004", decimal.New(15, 1002), decimal.New(1, -1004)},
		{"1/10^1003 = 10^-1003", decimal.New(1, 1003), decimal.New(1, -1003)},
	} {
		if got := inverseOrder(row.step); !got.Equal(row.want) {
			t.Errorf("%s: inverseOrder = %v, want %v", row.rule, got, row.want)
		}
	}
}

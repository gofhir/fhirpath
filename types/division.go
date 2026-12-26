package types

import (
	"math"
	"math/big"
	"math/bits"

	"github.com/shopspring/decimal"
)

// Resultado de dividir sobre coeficientes: hecho, redondeo a DivisionPlaces
// (no termina o pide más de DecimalDigits lugares) o desborde de la aritmética
// de 64 bits, que sigue por los big.Int.
const (
	divideDone = iota
	divideRounded
	divideOverflow
)

var (
	powersOfTen  = [...]uint64{1, 10, 100, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18, 1e19}
	powersOfFive = func() (p [28]uint64) {
		p[0] = 1
		for i := 1; i < len(p); i++ {
			p[i] = p[i-1] * 5
		}
		return p
	}()
)

// smallCoefficient dice que un decimal es de pocos dígitos y de exponente lejos
// de la cota: su coeficiente de a lo sumo 49 bits (15 dígitos) cabe en un int64
// con holgura. Se decide por el largo en bits del coeficiente y no contando sus
// dígitos, que cuesta una potencia de diez (revisión de código 2, hallazgo 6).
func smallCoefficient(d decimal.Decimal, coefficient *big.Int) bool {
	exponent := int64(d.Exponent())
	return exponent >= -DecimalDigits && exponent+16 <= DecimalDigits && coefficient.BitLen() <= 49
}

// divideDecimals divide a entre b, que no es cero (plan 041, H2 y H3). Una
// política del motor: el texto de FHIRPath no dice la escala de un cociente.
//
// Un cociente que termina es exacto, a la escala que prefiere la aritmética
// decimal general (IEEE 754-2008, BigDecimal.divide): scale(a) - scale(b),
// subida a los lugares mínimos que contienen el valor exacto. La escala de un
// operando es su escala guardada con piso en 0, y la del resultado también: una
// adaptación, 1.00 / 1e1 es 0.10 y 20 / 2.00 es 10. Uno que no termina, o que
// necesita más de DecimalDigits lugares, se redondea a DivisionPlaces lugares,
// empates lejos del cero.
//
// Si el cociente termina se decide sobre el cociente mismo y no sobre el de los
// coeficientes: 1e1 / 2^1001 es exacto a 1000 lugares aunque 1 / 2^1001 pida
// 1001. Los coeficientes se reducen por su máximo común divisor y el exponente
// guardado queda aparte, como un entero: el cociente termina si el divisor
// reducido es 2^x·5^y, y entonces tiene max(x, y) lugares, sin expandir nada.
//
// Con acotado, un operando fuera de DecimalDigits no se divide (false): llega
// de un recurso y escribirlo cuesta sus dígitos (#232). Sin él, la división
// sirve a un total que el promedio acota después (MeanOf).
func divideDecimals(a, b decimal.Decimal, bounded bool) (decimal.Decimal, bool) {
	ca, cb := a.Coefficient(), b.Coefficient()
	small := smallCoefficient(a, ca) && smallCoefficient(b, cb)
	if bounded && !small && (!InDecimalRange(a) || !InDecimalRange(b)) {
		return decimal.Decimal{}, false
	}
	shift := int64(a.Exponent()) - int64(b.Exponent())
	if shift < -4*DecimalDigits || shift > 4*DecimalDigits {
		return a.DivRound(b, DivisionPlaces), true
	}
	preferred := scaleOf(a) - scaleOf(b)
	if small {
		q, status := divideSmall(ca.Int64(), cb.Int64(), shift, preferred)
		switch status {
		case divideDone:
			return q, true
		case divideRounded:
			return a.DivRound(b, DivisionPlaces), true
		}
	}
	if q, ok := divideBig(a, b, ca, cb, shift, preferred); ok {
		return q, true
	}
	return a.DivRound(b, DivisionPlaces), true
}

// absInt64 es el valor absoluto de v como uint64, también el de math.MinInt64.
func absInt64(v int64) uint64 {
	if v < 0 {
		return -uint64(v) //nolint:gosec // el complemento a dos de un negativo es su valor absoluto
	}
	return uint64(v)
}

// scaleUp es num·2^(m-twos)·5^(m-fives)·10^e, donde e puede ser negativo (y
// entonces el 10^-e divide, sin resto, porque lo que se quita son ceros). false
// si no cabe en 64 bits.
func scaleUp(num uint64, m, twos, fives int, e int64) (uint64, bool) {
	n := num
	if m > twos {
		if bits.Len64(n)+m-twos > 64 {
			return 0, false
		}
		n <<= m - twos
	}
	if m > fives {
		if m-fives >= len(powersOfFive) {
			return 0, false
		}
		hi, lo := bits.Mul64(n, powersOfFive[m-fives])
		if hi != 0 {
			return 0, false
		}
		n = lo
	}
	switch {
	case e > 0:
		if e >= int64(len(powersOfTen)) {
			return 0, false
		}
		hi, lo := bits.Mul64(n, powersOfTen[e])
		if hi != 0 {
			return 0, false
		}
		n = lo
	case e < 0:
		if -e >= int64(len(powersOfTen)) {
			return 0, false
		}
		n /= powersOfTen[-e]
	}
	return n, true
}

// divideSmall es divideDecimals sobre coeficientes de hasta 15 dígitos, en
// uint64 y sin big.Int: la división ordinaria.
func divideSmall(ca, cb, shift, preferred int64) (quotient decimal.Decimal, status int) {
	negative := (ca < 0) != (cb < 0)
	num, den := absInt64(ca), absInt64(cb)
	if num == 0 {
		if places := max(preferred, 0); places <= DecimalDigits {
			return decimal.New(0, int32(-places)), divideDone
		}
		return decimal.Decimal{}, divideRounded
	}
	divisor, rest := num, den
	for rest != 0 {
		divisor, rest = rest, divisor%rest
	}
	num, den = num/divisor, den/divisor
	twos := bits.TrailingZeros64(den)
	den >>= twos
	fives := 0
	for den%5 == 0 {
		den /= 5
		fives++
	}
	if den != 1 {
		return decimal.Decimal{}, divideRounded
	}
	m := max(twos, fives)
	places := int64(0)
	switch {
	case m > 0:
		places = max(int64(m)-shift, 0)
	case shift < 0:
		// un entero con ceros finales: 10 a 10^-2 es 0.1, un lugar
		zeros := int64(0)
		for n := num; n%10 == 0; n /= 10 {
			zeros++
		}
		places = max(-shift-zeros, 0)
	}
	places = max(places, preferred)
	if places > DecimalDigits {
		return decimal.Decimal{}, divideRounded
	}
	n, ok := scaleUp(num, m, twos, fives, shift-int64(m)+places)
	if !ok || n > math.MaxInt64 {
		return decimal.Decimal{}, divideOverflow
	}
	coefficient := int64(n)
	if negative {
		coefficient = -coefficient
	}
	return decimal.New(coefficient, int32(-places)), divideDone
}

// removeFactor divide n por la mayor potencia de f que lo divide y dice cuál es
// el exponente. Lo hace por lotes: sube por f, f², f⁴…, que cuestan una división
// cada una, y baja por las mismas, de modo que una potencia 5^1400 cuesta unas
// 22 cocientes y no 1400 (revisión de código 2, hallazgo 5).
func removeFactor(n, f *big.Int) int {
	powers := []*big.Int{f}
	exponent, count := 1, 0
	quotient, remainder := new(big.Int), new(big.Int)
	for {
		quotient.QuoRem(n, powers[len(powers)-1], remainder)
		if remainder.Sign() != 0 {
			break
		}
		n.Set(quotient)
		count += exponent
		next := new(big.Int).Mul(powers[len(powers)-1], powers[len(powers)-1])
		powers = append(powers, next)
		exponent *= 2
	}
	// n ya no tiene f^exponent; lo que le queda de f es menor que eso, y se
	// quita por los cuadrados de abajo hacia arriba
	for i := len(powers) - 2; i >= 0; i-- {
		exponent /= 2
		quotient.QuoRem(n, powers[i], remainder)
		if remainder.Sign() == 0 {
			n.Set(quotient)
			count += exponent
		}
	}
	return count
}

// divideBig es lo mismo con big.Int, para los coeficientes que no caben en 15
// dígitos o cuyo cociente desborda 64 bits. false: no termina, o pide más de
// DecimalDigits lugares, y se redondea.
func divideBig(a, b decimal.Decimal, ca, cb *big.Int, shift, preferred int64) (decimal.Decimal, bool) {
	num, den := ca.Abs(ca), cb.Abs(cb)
	// un divisor de más de 20,000 bits tiene más lugares que la cota
	if den.BitLen() > 20_000 {
		return decimal.Decimal{}, false
	}
	negative := a.Sign()*b.Sign() < 0
	if num.Sign() == 0 {
		places := max(preferred, 0)
		return decimal.New(0, int32(-places)), places <= DecimalDigits //nolint:gosec // acotado en la guarda
	}
	g := new(big.Int).GCD(nil, nil, num, den)
	num.Quo(num, g)
	den.Quo(den, g)
	zeroBits := den.TrailingZeroBits()
	den.Rsh(den, zeroBits)
	twos := int64(zeroBits) //nolint:gosec // un divisor de a lo sumo 20,000 bits
	fives := int64(removeFactor(den, big.NewInt(5)))
	if den.Cmp(big.NewInt(1)) != 0 {
		return decimal.Decimal{}, false
	}
	m := max(twos, fives)
	places := int64(0)
	switch {
	case m > 0:
		places = max(m-shift, 0)
	case shift < 0:
		// si la escala preferida ya cubre el desplazamiento, los ceros del final no
		// cambian los lugares y no se cuentan; si no, se cuentan por lotes
		if preferred < -shift {
			zeros := int64(removeFactor(num, big.NewInt(10)))
			// num ya perdió esos ceros: se les devuelve abajo con e
			places = max(-shift-zeros, 0)
			shift += zeros
		} else {
			places = -shift
		}
	}
	places = max(places, preferred)
	if places > DecimalDigits {
		return decimal.Decimal{}, false
	}
	num.Lsh(num, uint(m-twos)) //nolint:gosec // m >= twos
	if m > fives {
		num.Mul(num, new(big.Int).Exp(big.NewInt(5), big.NewInt(m-fives), nil))
	}
	if e := shift - m + places; e > 0 {
		num.Mul(num, new(big.Int).Exp(big.NewInt(10), big.NewInt(e), nil))
	} else if e < 0 {
		num.Quo(num, new(big.Int).Exp(big.NewInt(10), big.NewInt(-e), nil))
	}
	if negative {
		num.Neg(num)
	}
	return decimal.NewFromBigInt(num, int32(-places)), true
}

// scaleOf es la escala de un decimal: los lugares que lleva después de la coma,
// con piso en 0.
func scaleOf(d decimal.Decimal) int64 {
	return max(-int64(d.Exponent()), 0)
}

// MeanOf divide el total de un promedio entre su cuenta: un Decimal o un
// Quantity, exacto si termina y a 16 lugares si no (plan 041, H2 y H3). El
// total no se acota ni se redondea, y es el promedio el que se acota: dos 9e999
// de un recurso no tienen suma dentro del rango pero sí un promedio de 9e999
// (C2). false: el promedio desborda, y el promedio es vacío.
func MeanOf(total Value, count int64) (Value, bool) {
	// una cuenta que no es positiva no es un promedio
	if count <= 0 {
		return nil, false
	}
	divisor := decimal.NewFromInt(count)
	switch v := total.(type) {
	case Decimal:
		quotient, ok := meanQuotient(v.value, divisor)
		if !ok {
			return nil, false
		}
		return WithinRange(Decimal{value: quotient})
	case Quantity:
		quotient, ok := meanQuotient(v.value, divisor)
		if !ok {
			return nil, false
		}
		return WithinRange(Quantity{value: quotient, unit: v.unit})
	}
	return nil, false
}

// meanQuotient divide un total entre una cuenta si el promedio puede caber: un
// total es la suma de operandos del rango, a lo sumo unos dígitos más allá de
// él, y uno con un exponente o un coeficiente mucho mayor, o de un exponente
// por debajo de lo que el motor guarda, no tiene un promedio dentro del rango y
// no se divide, que DivRound entra en pánico con un exponente de 2^31 (revisión
// de código 2, hallazgo 4). La cuenta tiene a lo sumo 19 dígitos.
func meanQuotient(total, divisor decimal.Decimal) (decimal.Decimal, bool) {
	exponent := int64(total.Exponent())
	if exponent > DecimalDigits+20 || exponent < -4*DecimalDigits {
		return decimal.Decimal{}, false
	}
	// el promedio tiene al menos los dígitos enteros del total menos los de la
	// cuenta: exponente más dígitos del coeficiente, y no los del coeficiente
	// solos, que 1e999 y 1e-999 suman 1999 dígitos y un promedio de 999
	// (revisión de código 3, hallazgo R1)
	if width := int64(total.Coefficient().BitLen()); exponent+(width-1)*30102/100000+1-19 > DecimalDigits {
		return decimal.Decimal{}, false
	}
	quotient, _ := divideDecimals(total, divisor, false)
	return quotient, true
}

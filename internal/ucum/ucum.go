// Package ucum adapts UCUM unit handling to the exact decimal arithmetic this
// engine uses.
//
// It holds no unit table of its own. Every question about a unit — is it valid,
// is it commensurable with another, what converts one into the other, what unit
// results from multiplying two — is answered by github.com/gofhir/ucum, which
// parses the full UCUM grammar from the official definitions. That covers
// prefixes, compound expressions such as mg/kg/d, annotations, and the special
// scales where conversion is affine rather than a factor.
//
// Conversions run through the library's exact rational API so that results are
// free of float64 rounding: 1 'L' is exactly 1000 'mL', which decides whether an
// equality holds.
package ucum

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/shopspring/decimal"

	ucumlib "github.com/gofhir/ucum/v4"

	"github.com/gofhir/fhirpath/internal/decimals"
)

// exactDigits bounds the decimal expansion of a conversion whose exact result is
// a repeating fraction — 100 '[degF]' in 'Cel' is 340/9. FHIR caps decimals at
// 18 digits, so this leaves ample headroom before any value the engine can hold.
const exactDigits = 34

var (
	serviceOnce sync.Once
	service     ucumlib.ExactService
	serviceErr  error
)

// exact returns the shared UCUM service, loading the definitions once. The
// service is immutable after construction and safe for concurrent use.
func exact() (ucumlib.ExactService, error) {
	serviceOnce.Do(func() {
		service, serviceErr = ucumlib.NewExact()
	})
	return service, serviceErr
}

// Comparable reports whether two unit codes measure the same dimension, which is
// what makes comparing or adding their quantities meaningful. Unknown or
// malformed codes are not comparable to anything.
func Comparable(from, to string) bool {
	svc, err := exact()
	if err != nil {
		return false
	}
	ok, err := svc.IsComparable(from, to)
	return err == nil && ok
}

// Convert expresses a value given in one unit in terms of another, exactly.
//
// Returns an error when the units are not commensurable or either is unknown.
// Affine scales such as Cel and [degF] are handled: converting between them is
// not a multiplication, and the library applies the offset.
func Convert(value decimal.Decimal, from, to string) (decimal.Decimal, error) {
	if from == to {
		return value, nil
	}

	svc, err := exact()
	if err != nil {
		return decimal.Decimal{}, err
	}

	converted, err := svc.ConvertRat(toRat(value), from, to)
	if err != nil {
		// Logarithmic and trigonometric scales have no exact rational form; the
		// library's float path is the defined route for those.
		if errors.Is(err, ucumlib.ErrNotRational) {
			approximate, floatErr := svc.Convert(value.InexactFloat64(), from, to)
			if floatErr != nil {
				return decimal.Decimal{}, floatErr
			}
			// Zero on a logarithmic scale is minus infinity, which no decimal holds
			if math.IsInf(approximate, 0) || math.IsNaN(approximate) {
				return decimal.Decimal{}, fmt.Errorf("%w: %s in %s", ErrNotFinite, from, to)
			}
			return decimal.NewFromFloat(approximate), nil
		}
		return decimal.Decimal{}, err
	}

	return fromRat(converted)
}

// ConvertRat expresa un valor exacto en otra unidad, sin redondear: el racional
// que calcula la conversión, donde Convert lo escribe como decimal. Una escala
// logarítmica no tiene forma racional, y NotRational reconoce su error.
func ConvertRat(value *big.Rat, from, to string) (*big.Rat, error) {
	if from == to {
		return value, nil
	}
	svc, err := exact()
	if err != nil {
		return nil, err
	}
	return svc.ConvertRat(value, from, to)
}

// CanonicalRat da un valor en la unidad canónica de su dimensión, exacto, y el
// código de esa unidad: 37 'Cel' es 310.15 'K'. Dos valores iguales en
// cualquier unidad de una dimensión tienen el mismo racional y la misma unidad
// canónicos. Devuelve un error para una unidad que la biblioteca rechaza, y uno
// que NotRational reconoce.
func CanonicalRat(value *big.Rat, code string) (*big.Rat, string, error) {
	svc, err := exact()
	if err != nil {
		return nil, "", err
	}
	pair, err := svc.CanonicalRat(value, code)
	if err != nil {
		return nil, "", err
	}
	return pair.Value, pair.Code, nil
}

// canonicalLine es cómo una unidad lleva un valor a su unidad canónica: el
// valor por scale más offset, que es cero en una escala de razón y no lo es en
// una con desplazamiento, como Cel. err es el error de la unidad, si lo tiene.
type canonicalLine struct {
	scale, offset *big.Rat
	unit          string
	err           error
}

// canonicals guarda la recta de cada unidad ya leída. La unidad viene de la
// entrada y leerla puede costar (un exponente de [pi] se calcula exacto), así
// que se lee una vez; el mapa tiene un tope y, lleno, descarta una entrada al
// azar, de modo que unidades hostiles no lo ocupan para siempre.
var (
	canonicalsMu sync.Mutex
	canonicals   = map[string]canonicalLine{}
)

// maxCanonicals acota cuántas unidades guarda canonicals.
const maxCanonicals = 4096

// Canonical es CanonicalRat con la recta de la unidad guardada: la biblioteca
// lee cada unidad una vez, y cada valor cuesta una multiplicación y una suma.
// Una unidad cuya conversión no es una recta (un logaritmo) devuelve el error
// que NotRational reconoce, y una de recta enorme, ErrLineTooLarge.
func Canonical(value *big.Rat, code string) (*big.Rat, string, error) {
	canonicalsMu.Lock()
	line, found := canonicals[code]
	canonicalsMu.Unlock()
	if !found {
		line = readCanonicalLine(code)
		canonicalsMu.Lock()
		if len(canonicals) >= maxCanonicals {
			for evicted := range canonicals {
				delete(canonicals, evicted)
				break
			}
		}
		canonicals[code] = line
		canonicalsMu.Unlock()
	}
	if line.err != nil {
		return nil, "", line.err
	}
	canonical := new(big.Rat).Mul(value, line.scale)
	if line.offset.Sign() != 0 {
		canonical.Add(canonical, line.offset)
	}
	return canonical, line.unit, nil
}

// MaxCanonicalLineBits acota la recta que Canonical aplica: [pi]99 repetido
// nueve veces es un racional de cientos de miles de bits, y multiplicar cada
// valor por él cuesta milisegundos (code review 028, ronda 2). Las unidades de
// los recursos quedan muy por debajo.
const MaxCanonicalLineBits = 1 << 12

// ErrLineTooLarge es el error de Canonical para una unidad cuya recta supera
// MaxCanonicalLineBits.
var ErrLineTooLarge = errors.New("ucum: the unit's canonical scale is too large")

// ratBits es el largo en bits de un racional, numerador más divisor.
func ratBits(r *big.Rat) int {
	return r.Num().BitLen() + r.Denom().BitLen()
}

// errNotALine reporta una unidad cuya forma canónica no es una recta del valor.
var errNotALine = fmt.Errorf("%w: the canonical form is not a line", ucumlib.ErrNotRational)

// readCanonicalLine lee la recta de una unidad de tres puntos: 0 da el
// desplazamiento, 1 menos 0 la escala, y 2 comprueba que sea una recta.
func readCanonicalLine(code string) canonicalLine {
	// 1 primero: con el tamaño de su forma canónica basta para descartar una
	// recta enorme sin pagar los otros dos puntos
	one, unit, err := CanonicalRat(big.NewRat(1, 1), code)
	if err != nil {
		return canonicalLine{err: err}
	}
	if ratBits(one) > MaxCanonicalLineBits {
		return canonicalLine{err: ErrLineTooLarge}
	}
	zero, _, err := CanonicalRat(new(big.Rat), code)
	if err != nil {
		return canonicalLine{err: err}
	}
	two, _, err := CanonicalRat(big.NewRat(2, 1), code)
	if err != nil {
		return canonicalLine{err: err}
	}
	scale := new(big.Rat).Sub(one, zero)
	if want := new(big.Rat).Add(new(big.Rat).Add(scale, scale), zero); want.Cmp(two) != 0 {
		return canonicalLine{err: errNotALine}
	}
	if ratBits(scale)+ratBits(zero) > MaxCanonicalLineBits {
		return canonicalLine{err: ErrLineTooLarge}
	}
	return canonicalLine{scale: scale, offset: zero, unit: unit}
}

// NotRational reconoce el error que ConvertRat y CanonicalRat devuelven para una
// unidad cuya escala no tiene forma racional: un logaritmo. Un ángulo es
// racional para la biblioteca, por su pi de 64 cifras.
func NotRational(err error) bool {
	return errors.Is(err, ucumlib.ErrNotRational)
}

// factors holds what Factor has found, by unit pair: a factor, or that the
// pair has none. factorCount counts the pairs, so that units read from hostile
// input cannot grow it without bound.
var (
	factors     sync.Map
	factorCount atomic.Int64
)

// maxFactors bounds how many unit pairs Factor remembers.
const maxFactors = 4096

// pairKey es la clave de las tres cachés que comparten factors: el tipo de
// respuesta y las dos unidades como campos, de modo que ninguna unidad de la
// entrada, contenga lo que contenga, arme la clave de otra caché o de otro par.
type pairKey struct {
	kind     pairKind
	from, to string
}

// pairKind distingue lo que se guardó para un par de unidades.
type pairKind uint8

const (
	factorKind pairKind = iota
	undecidableKind
	stepKind
)

// foundFactor is what Factor found for a pair of units, and for a pair with no
// factor, the step Step measured.
type foundFactor struct {
	factor *big.Rat
	err    error
	step   decimal.Decimal
}

// Factor returns how much of one unit one of another is, exactly, when both
// stand on ratio scales: 1000 for 'L' to 'mL'. A unit on a scale with an
// offset, or worse, has no factor: Factor returns an error NotLinear reports,
// and the caller converts points instead. Either answer is found once per
// pair of units. The factor returned is shared and must not be modified.
func Factor(from, to string) (*big.Rat, error) {
	key := pairKey{kind: factorKind, from: from, to: to}
	if found, ok := factors.Load(key); ok {
		f := found.(foundFactor)
		return f.factor, f.err
	}
	svc, err := exact()
	if err != nil {
		return nil, err
	}
	factor, err := svc.ConversionFactor(from, to)
	if err != nil && !NotLinear(err) {
		return nil, err
	}
	// A place is taken before the pair is stored, so that callers at once
	// cannot overshoot the bound
	if factorCount.Add(1) <= maxFactors {
		if _, loaded := factors.LoadOrStore(key, foundFactor{factor: factor, err: err}); loaded {
			factorCount.Add(-1)
		}
	} else {
		factorCount.Add(-1)
	}
	return factor, err
}

// Undecidable reports a pair of units whose conversion the library gives no
// rational form, a logarithmic, tan or square-root scale against another unit
// of its dimension: two quantities in them have no exact order, and the
// engine leaves them undecided, as it does units of another dimension. The
// same scale written with one trailing annotation, [pH] and [pH]{x}, is one
// unit and is decidable. The answer is the library's own, found once per pair
// of units and held under the bound Factor keeps.
func Undecidable(from, to string) bool {
	if from == to || SameScale(from, to) {
		return false
	}
	key := pairKey{kind: undecidableKind, from: from, to: to}
	if found, ok := factors.Load(key); ok {
		return found.(foundFactor).err != nil
	}
	_, err := ConvertRat(big.NewRat(1, 1), from, to)
	var verdict error
	if NotRational(err) {
		verdict = err
	}
	if factorCount.Add(1) <= maxFactors {
		if _, loaded := factors.LoadOrStore(key, foundFactor{err: verdict}); loaded {
			factorCount.Add(-1)
		}
	} else {
		factorCount.Add(-1)
	}
	return verdict != nil
}

// SameScale reports two units equal once one trailing annotation is removed
// from each: a unit ending in one {...} whose text has no braces or brackets,
// after a unit that is not empty. An annotation carries no meaning in UCUM, so
// [pH] and [pH]{x} are the same scale; any other annotated form is not
// recognized.
func SameScale(a, b string) bool {
	return withoutAnnotation(a) == withoutAnnotation(b)
}

// withoutAnnotation removes a trailing annotation, see SameScale.
func withoutAnnotation(unit string) string {
	if !strings.HasSuffix(unit, "}") {
		return unit
	}
	open := strings.LastIndexByte(unit, '{')
	// Una llave sin cerrar antes de la última hace que la anotación empiece
	// antes, B{x{y} es {x{y}, con una llave dentro: no se quita
	if open <= 0 || strings.ContainsAny(unit[open+1:len(unit)-1], "{}[]") ||
		!bracesClosed(unit[:open]) {
		return unit
	}
	return unit[:open]
}

// errNotAffine reports a scale on which a step has no constant size, a
// logarithm or an angle, where no unit is more granular than another.
var errNotAffine = errors.New("ucum: the scale is not affine: a step has no size")

// Step returns how much of one unit a step of another is, for units with no
// factor, on a scale with an offset: the difference two points convert to,
// since a point is not a step — 1 '[degF]' is 255.9 'K', a degree of it 5/9
// of a kelvin. A scale on which steps differ, a logarithm or an angle, has no
// step, and Step returns an error. Either answer is found once per pair.
func Step(from, to string) (decimal.Decimal, error) {
	key := pairKey{kind: stepKind, from: from, to: to}
	if found, ok := factors.Load(key); ok {
		f := found.(foundFactor)
		return f.step, f.err
	}
	step, err := measureStep(from, to)
	if factorCount.Add(1) <= maxFactors {
		if _, loaded := factors.LoadOrStore(key, foundFactor{err: err, step: step}); loaded {
			factorCount.Add(-1)
		}
	} else {
		factorCount.Add(-1)
	}
	return step, err
}

// measureStep converts three points and returns the step between them where
// the two steps agree.
func measureStep(from, to string) (decimal.Decimal, error) {
	var points [3]decimal.Decimal
	for i := range points {
		point, err := Convert(decimal.NewFromInt(int64(i)), from, to)
		if err != nil {
			return decimal.Decimal{}, err
		}
		points[i] = point
	}
	// Conversions to a repeating fraction stop at exactDigits, so two steps of
	// an affine scale agree to well within that, and those of a logarithm
	// differ in their first digits
	step := points[1].Sub(points[0])
	tolerance := decimal.New(1, -(exactDigits - 6)).Mul(decimal.Max(decimal.NewFromInt(1), step.Abs()))
	if points[2].Sub(points[1]).Sub(step).Abs().GreaterThan(tolerance) {
		return decimal.Decimal{}, errNotAffine
	}
	return step, nil
}

// Special reports a unit on a scale with no single factor, one with an
// offset such as Cel or [degF], or a logarithmic one such as [pH]: FHIRPath's
// "special" units, which arithmetic does not combine.
func Special(code string) bool {
	_, err := Factor(code, code)
	return NotLinear(err)
}

// NotLinear reports the error Factor returns for a unit with no factor, on a
// scale with an offset such as Cel, or a logarithmic one.
func NotLinear(err error) bool {
	return errors.Is(err, ucumlib.ErrNotLinear)
}

// Scale multiplies a value by a factor, exactly.
func Scale(value decimal.Decimal, factor *big.Rat) (decimal.Decimal, error) {
	return fromRat(new(big.Rat).Mul(toRat(value), factor))
}

// Unscale divides a value by a factor, exactly.
func Unscale(value decimal.Decimal, factor *big.Rat) (decimal.Decimal, error) {
	if factor.Sign() == 0 {
		return decimal.Decimal{}, fmt.Errorf("division by a zero factor")
	}
	return fromRat(new(big.Rat).Quo(toRat(value), factor))
}

// Multiply combines two quantities, returning the value and the unit of the
// product in the operands' own units — 12 'cm' by 3 'cm' is 36 'cm2', and
// 2 'cm' by 2 'm' is 400 'cm2'.
func Multiply(leftValue decimal.Decimal, leftUnit string, rightValue decimal.Decimal, rightUnit string) (decimal.Decimal, string, error) {
	return combine(leftValue, leftUnit, rightValue, rightUnit, false)
}

// Divide divides one quantity by another, returning the value and the unit of
// the quotient — 4 'g' by 2 'm' is 2 'g.m-1'.
func Divide(leftValue decimal.Decimal, leftUnit string, rightValue decimal.Decimal, rightUnit string) (decimal.Decimal, string, error) {
	return combine(leftValue, leftUnit, rightValue, rightUnit, true)
}

// combine performs the unit algebra for multiplication and division. The
// library computes in float64 here, which is exact for the powers of ten that
// unit prefixes contribute.
func combine(leftValue decimal.Decimal, leftUnit string, rightValue decimal.Decimal, rightUnit string, divide bool) (decimal.Decimal, string, error) {
	svc, err := exact()
	if err != nil {
		return decimal.Decimal{}, "", err
	}

	// The library combines the two in float64, applying each unit's scale, an
	// offset or a logarithm included. A value past float64's range has no
	// answer there; one too small for it is zero, as it always was
	leftFloat, rightFloat := leftValue.InexactFloat64(), rightValue.InexactFloat64()
	if !finite(leftFloat) || !finite(rightFloat) {
		return decimal.Decimal{}, "", ErrNotFinite
	}
	left := ucumlib.Pair{Value: leftFloat, Code: leftUnit}
	right := ucumlib.Pair{Value: rightFloat, Code: rightUnit}

	var result ucumlib.Pair
	if divide {
		result, err = svc.Divide(left, right)
	} else {
		result, err = svc.Multiply(left, right)
	}
	if err != nil {
		return decimal.Decimal{}, "", err
	}
	if !finite(result.Value) {
		return decimal.Decimal{}, "", ErrNotFinite
	}

	return decimals.Computed(decimal.NewFromFloat(result.Value)), result.Code, nil
}

// finite reports a float64 that is a number.
func finite(f float64) bool {
	return !math.IsInf(f, 0) && !math.IsNaN(f)
}

// ErrNotFinite reports a result that has no finite value, which no decimal
// holds: 1E200 'm' by 1E200 'm' in float64, or zero on a logarithmic scale.
var ErrNotFinite = errors.New("ucum: the result has no finite value")

// Validate reports whether a code is a well-formed UCUM unit.
func Validate(code string) error {
	svc, err := exact()
	if err != nil {
		return err
	}
	return svc.Validate(code)
}

// toRat converts a decimal to an exact rational: a decimal is a coefficient
// times a power of ten, so no precision is lost.
func toRat(d decimal.Decimal) *big.Rat {
	return d.Rat()
}

// fromRat converts an exact rational back to a decimal, expanding a repeating
// fraction to exactDigits places.
func fromRat(r *big.Rat) (decimal.Decimal, error) {
	if r == nil {
		return decimal.Decimal{}, fmt.Errorf("nil conversion result")
	}

	if r.IsInt() {
		return decimal.NewFromBigInt(r.Num(), 0), nil
	}

	// Rounded half away from zero at exactDigits places, as big.Rat writes
	// it, and without the padding, so the value presents the precision it
	// actually carries
	return decimals.Natural(decimal.NewFromBigRat(r, exactDigits)), nil
}

// bracesClosed dice si cada llave de una unidad cierra una abierta antes y
// ninguna queda abierta: en B}{x el orden falla aunque las cuentas coincidan.
func bracesClosed(unit string) bool {
	depth := 0
	for i := 0; i < len(unit); i++ {
		switch unit[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

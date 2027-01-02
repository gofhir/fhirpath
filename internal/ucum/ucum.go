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

// ErrUnderflow dice de una conversión cuyo valor exacto no es cero y queda por
// debajo del menor decimal que guarda el motor, 10^-1000: no tiene decimal, y
// "Operations that cause arithmetic overflow or underflow will result in empty".
var ErrUnderflow = errors.New("ucum: the result is below the smallest decimal")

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
	converted, _, err := ConvertExact(value, from, to)
	return converted, err
}

// ConvertExact es Convert, y da también el racional exacto del que se escribió el
// decimal: nil donde el valor pasa sin tocar o la unidad no tiene forma racional
// y respondió el camino de float de la biblioteca. Quien redondea otra vez el
// valor, como ~, redondea ese racional y no el decimal, que ya lo fue una vez.
func ConvertExact(value decimal.Decimal, from, to string) (decimal.Decimal, *big.Rat, error) {
	if from == to {
		return value, nil, nil
	}

	svc, err := exact()
	if err != nil {
		return decimal.Decimal{}, nil, err
	}

	converted, err := svc.ConvertRat(toRat(value), from, to)
	if err != nil {
		// Logarithmic and trigonometric scales have no exact rational form; the
		// library's float path is the defined route for those.
		if errors.Is(err, ucumlib.ErrNotRational) {
			float := value.InexactFloat64()
			approximate, floatErr := svc.Convert(float, from, to)
			// Fuera de float64 por abajo puede caber en el decimal; por arriba no
			// tiene valor, y no es ErrUnderflow, que ~ lee como un valor pequeño
			if errors.Is(floatErr, ucumlib.ErrOutOfRange) {
				if lostBelow(svc, value, from, to) {
					return exponentialLoss(svc, value, from, to)
				}
				return decimal.Decimal{}, nil, fmt.Errorf("%w: %s in %s", ErrNotFinite, from, to)
			}
			if floatErr != nil {
				return decimal.Decimal{}, nil, floatErr
			}
			// Zero on a logarithmic scale is minus infinity, which no decimal holds
			if math.IsInf(approximate, 0) || math.IsNaN(approximate) {
				return decimal.Decimal{}, nil, fmt.Errorf("%w: %s in %s", ErrNotFinite, from, to)
			}
			// La biblioteca distingue el cero de un valor perdido, pero no si el que
			// recibe ya se perdió: 1e-400 es 0 para ella, y -1e400 menos infinito
			if approximate == 0 && !value.IsZero() && (float == 0 || math.IsInf(float, 0)) {
				return decimal.Decimal{}, nil, ErrUnderflow
			}
			return decimal.NewFromFloat(approximate), nil, nil
		}
		return decimal.Decimal{}, nil, err
	}

	return written(converted)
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

// maxFactorBits es lo más que mide un factor que guardan Factor y combined: el
// de [pi]1000 en % ocupa 50 KB, y la misma unidad con otras anotaciones
// llenaría la caché.
const maxFactorBits = 4096

// pairKey es la clave de las cachés que comparten factors: el tipo de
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
	productKind
	quotientKind
)

// foundFactor is what Factor found for a pair of units, and for a pair with no
// factor, the step Step measured. unit is that of the pair's product or quotient.
type foundFactor struct {
	factor *big.Rat
	err    error
	unit   string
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
	// A pair with no factor has none to measure: its error is kept
	if factor == nil || ratBits(factor) <= maxFactorBits {
		// A place is taken before the pair is stored, so that callers at once
		// cannot overshoot the bound
		if factorCount.Add(1) <= maxFactors {
			if _, loaded := factors.LoadOrStore(key, foundFactor{factor: factor, err: err}); loaded {
				factorCount.Add(-1)
			}
		} else {
			factorCount.Add(-1)
		}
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
func Step(from, to string) (*big.Rat, error) {
	key := pairKey{kind: stepKind, from: from, to: to}
	if found, ok := factors.Load(key); ok {
		f := found.(foundFactor)
		return f.factor, f.err
	}
	step, err := measureStep(from, to)
	if factorCount.Add(1) <= maxFactors {
		if _, loaded := factors.LoadOrStore(key, foundFactor{err: err, factor: step}); loaded {
			factorCount.Add(-1)
		}
	} else {
		factorCount.Add(-1)
	}
	return step, err
}

// measureStep converts three points exactly and returns the step between them
// where the two steps agree: exactly, as the points are rationals, so a step too
// small for a decimal is still a step (revisión de código 3, R4b).
func measureStep(from, to string) (*big.Rat, error) {
	var points [3]*big.Rat
	for i := range points {
		point, err := ConvertRat(big.NewRat(int64(i), 1), from, to)
		if err != nil {
			return nil, err
		}
		points[i] = point
	}
	step := new(big.Rat).Sub(points[1], points[0])
	if new(big.Rat).Sub(points[2], points[1]).Cmp(step) != 0 {
		return nil, errNotAffine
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

// Scale multiplica un valor por un factor, exacto: el decimal (decimals.FromRat) y
// el racional exacto del que se escribió.
func Scale(value decimal.Decimal, factor *big.Rat) (decimal.Decimal, *big.Rat, error) {
	return written(new(big.Rat).Mul(toRat(value), factor))
}

// Unscale divide un valor por un factor, exacto, como Scale.
func Unscale(value decimal.Decimal, factor *big.Rat) (decimal.Decimal, *big.Rat, error) {
	if factor.Sign() == 0 {
		return decimal.Decimal{}, nil, fmt.Errorf("division by a zero factor")
	}
	return written(new(big.Rat).Quo(toRat(value), factor))
}

// Multiply combines two quantities, returning the value and the unit of the
// product in the operands' own units — 12 'cm' by 3 'cm' is 36 'cm2', and
// 2 'cm' by 2 'm' is 400 'cm2'.
func Multiply(leftValue decimal.Decimal, leftUnit string, rightValue decimal.Decimal, rightUnit string) (decimal.Decimal, string, error) {
	unit, factor, err := combined(productKind, leftUnit, rightUnit)
	if err != nil {
		return decimal.Decimal{}, "", err
	}
	product := new(big.Rat).Mul(toRat(leftValue), toRat(rightValue))
	value, err := significant(product.Mul(product, factor), decimals.RepeatingPlaces)
	return value, unit, err
}

// Divide divides one quantity by another, returning the value and the unit of
// the quotient — 4 'g' by 2 'm' is 2 'g/m'. Un cociente que no termina va a
// places lugares, o a más si es pequeño (significant).
func Divide(leftValue decimal.Decimal, leftUnit string, rightValue decimal.Decimal, rightUnit string, places int32) (decimal.Decimal, string, error) {
	if rightValue.IsZero() {
		return decimal.Decimal{}, "", errors.New("ucum: division by zero")
	}
	unit, factor, err := combined(quotientKind, leftUnit, rightUnit)
	if err != nil {
		return decimal.Decimal{}, "", err
	}
	quotient := new(big.Rat).Quo(toRat(leftValue), toRat(rightValue))
	quotient.Mul(quotient, factor)
	value, err := significant(quotient, places)
	return value, unit, err
}

// significantDigits son las cifras que un valor que no termina guarda como
// mínimo, las que un cociente de decimales da a uno entre 0.1 y 1.
const significantDigits = 16

// significant escribe un racional exacto como written, salvo el que no termina,
// que va a places lugares, empates lejos del cero, o a los que hagan falta para
// que uno pequeño guarde significantDigits cifras: 1 '[IU]' entre 1 'mmol/L' es
// 1.66E-24, y a 16 lugares sería cero. Ninguno pasa de ExactPlaces lugares.
func significant(r *big.Rat, places int32) (decimal.Decimal, error) {
	value, _, err := written(r)
	if err != nil || value.Rat().Cmp(r) == 0 {
		return value, err
	}
	// Los largos dicen el lugar de la primera cifra salvo por uno, y la
	// comparación con 10^-zeros decide cuál
	numerator := new(big.Int).Abs(r.Num())
	zeros := len(r.Denom().String()) - len(numerator.String())
	if zeros > 0 {
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(zeros)), nil)
		if numerator.Mul(numerator, scale).Cmp(r.Denom()) >= 0 {
			zeros--
		}
		places = max(places, int32(min(zeros+significantDigits, decimals.ExactPlaces)))
	}
	return decimals.Natural(decimal.NewFromBigRat(r, places)), nil
}

// combined returns the unit of the product or quotient of two units and the
// exact factor by which the product or quotient of the values is multiplied
// (plan 053, FHIRPath "Quantity multiplication and division"): commensurable
// units are read in the finer of the two, the left one on a tie, and the atoms
// of the units are added or subtracted. The factor is shared and must not be
// modified.
func combined(kind pairKind, left, right string) (string, *big.Rat, error) {
	key := pairKey{kind: kind, from: left, to: right}
	if found, ok := factors.Load(key); ok {
		f := found.(foundFactor)
		return f.unit, f.factor, nil
	}
	svc, err := exact()
	if err != nil {
		return "", nil, err
	}
	composer, ok := svc.(ucumlib.UnitComposer)
	if !ok {
		return "", nil, errors.New("ucum: the service does not compose units")
	}
	// Divided by itself a unit is '1', unless it is invalid or has a special
	// atom, Cel/min too. Asked before converting, which could replace it
	for _, unit := range []string{left, right} {
		if _, invalid := composer.ComposeQuotient(unit, unit); invalid != nil {
			return "", nil, invalid
		}
	}
	from, to, factor, err := commensurate(svc, kind, left, right)
	if err != nil {
		return "", nil, err
	}
	compose := composer.ComposeProduct
	if kind == quotientKind {
		compose = composer.ComposeQuotient
	}
	unit, err := compose(from, to)
	if err != nil {
		return "", nil, err
	}
	// Where no atom is left a number of the units can be, '2' or '/100': it is
	// part of the value, and the unit is '1'
	if strings.Trim(unit, "0123456789./") == "" {
		number, _, err := CanonicalRat(big.NewRat(1, 1), unit)
		if err != nil {
			return "", nil, err
		}
		factor, unit = new(big.Rat).Mul(factor, number), one
	}
	keepCombined(key, foundFactor{factor: factor, unit: unit})
	return unit, factor, nil
}

// commensurate gives the units the two operands of a product or a quotient are
// read in and the factor that reading puts on their values: the finer of the
// two for both where they are commensurable, and each its own where not.
func commensurate(svc ucumlib.ExactService, kind pairKind, left, right string) (from, to string, factor *big.Rat, err error) {
	from, to, factor = left, right, big.NewRat(1, 1)
	// A unit '1' is a number that scales the other, and nothing is converted
	if left == one || right == one {
		return from, to, factor, nil
	}
	commensurable, err := svc.IsComparable(left, right)
	if err != nil || !commensurable {
		return from, to, factor, err
	}
	// How much of right one left is: above 1, right is the finer
	f, err := Factor(left, right)
	if err != nil {
		return from, to, nil, err
	}
	finer := f.Cmp(factor)
	if finer > 0 {
		from = right
	} else {
		to = left
	}
	// A product converts whichever is not the finer, by f or by 1/f
	if kind == productKind && finer < 0 {
		return from, to, new(big.Rat).Inv(f), nil
	}
	return from, to, f, nil
}

// one is UCUM's unit of a number.
const one = "1"

// keepCombined guarda lo que combined halló, si cabe en las dos cotas.
func keepCombined(key pairKey, found foundFactor) {
	if ratBits(found.factor) > maxFactorBits {
		return
	}
	if factorCount.Add(1) > maxFactors {
		factorCount.Add(-1)
		return
	}
	if _, loaded := factors.LoadOrStore(key, found); loaded {
		factorCount.Add(-1)
	}
}

// ErrNotFinite reports a result that has no finite value: zero on a
// logarithmic scale, or one beyond float64 on the path that computes in it.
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

// written lee un racional exacto como decimal: exacto si termina, a 34 lugares
// si se repite (decimals.FromRat), y ErrUnderflow por debajo del menor decimal.
// Devuelve con él el racional.
func written(r *big.Rat) (decimal.Decimal, *big.Rat, error) {
	if r == nil {
		return decimal.Decimal{}, nil, fmt.Errorf("nil conversion result")
	}
	d, ok := decimals.FromRat(r)
	if !ok {
		// Con el racional: quien redondea el valor exacto, como ~, no necesita el decimal
		return decimal.Decimal{}, r, ErrUnderflow
	}
	return d, r, nil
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

// lostBelow dice de un valor que float64 no guarda si se perdió por abajo. Lo
// mira en la unidad canónica, de la que la otra es un múltiplo exacto: to puede
// llevar fuera de float64 todo valor cercano, como -1 B en 10*-310. Hacia una
// escala especial, una raíz, decide el valor de partida. Desde una, el canónico,
// por el camino de float o por exponentialLoss; y si no hay ninguno, la escala es
// monótona: se acerca la magnitud a uno, por raíces, hasta que el resultado quepa
// junto con el de su mitad, y se mira hacia dónde va al volver al valor. Son unos
// diez pasos; acercarse a cero por mitades eran mil. Donde nada cabe, se perdió
// por abajo.
func lostBelow(svc ucumlib.ExactService, value decimal.Decimal, from, to string) bool {
	scale, unit, err := CanonicalRat(big.NewRat(1, 1), to)
	if err != nil {
		canonical, _, err := CanonicalRat(toRat(value.Abs()), from)
		return err == nil && canonical.Cmp(big.NewRat(1, 1)) < 0
	}
	float := value.InexactFloat64()
	if canonical, err := svc.Convert(float, from, unit); err == nil && canonical != 0 && !math.IsInf(canonical, 0) && !math.IsNaN(canonical) {
		return new(big.Rat).SetFloat64(math.Abs(canonical)).Cmp(scale) < 0
	}
	if canonical, _, err := exponentialLoss(svc, value, from, unit); err == nil {
		return toRat(canonical).Cmp(scale) < 0
	}
	small := math.Abs(float) < 1
	for point := float; point != 0 && !math.IsInf(point, 0); point = math.Copysign(math.Sqrt(math.Abs(point)), point) {
		whole, wholeErr := svc.Convert(point, from, unit)
		half, halfErr := svc.Convert(point/2, from, unit)
		if wholeErr == nil && halfErr == nil && whole != half {
			grows := math.Abs(whole) > math.Abs(half)
			return grows == small
		}
		if near := math.Abs(point); near > 0.5 && near < 2 {
			break
		}
	}
	return true
}

// exponentialLoss resuelve un valor que una escala logarítmica llevó por debajo
// de float64. Una escala de base 10 en esa dirección, 10^v, escala
// con el desplazamiento del valor: f(v+k) = f(v)·10^k, o 10^-k en sentido
// contrario. Se evalúa pues cerca de cero, donde float64 es exacto, y se corre
// la coma, exacta, por k: -1000 B es 1e-1000, que cabe, y -1001 B no (A3). Si el
// valor no escala así, la pérdida no se resuelve y es ErrUnderflow, no cero.
func exponentialLoss(svc ucumlib.ExactService, value decimal.Decimal, from, to string) (decimal.Decimal, *big.Rat, error) {
	shift := value.Truncate(0).Neg()
	if !shift.IsInteger() || !shift.Abs().LessThan(decimal.NewFromInt(1<<30)) {
		return decimal.Decimal{}, nil, ErrUnderflow
	}
	k := int32(shift.IntPart()) //nolint:gosec // acotado arriba
	base, err := svc.Convert(value.Add(shift).InexactFloat64(), from, to)
	next, nextErr := svc.Convert(value.Add(shift).Add(decimal.NewFromInt(1)).InexactFloat64(), from, to)
	if err != nil || nextErr != nil || base <= 0 || next <= 0 {
		return decimal.Decimal{}, nil, ErrUnderflow
	}
	var sign int32
	switch ratio := next / base; {
	case math.Abs(ratio-10) < 1e-9:
		sign = -1
	case math.Abs(ratio-0.1) < 1e-9:
		sign = 1
	default:
		return decimal.Decimal{}, nil, ErrUnderflow
	}
	moved := decimal.NewFromFloat(base).Shift(sign * k)
	// La magnitud decide antes de redondear a la escala, y por el exponente: comparar
	// el decimal de -1e9 B escribiría 10^1e9. Menos de 10^-1000 no cabe
	// (A3); lo demás se escribe a los 1000 lugares que el motor guarda, y los
	// dígitos que esos lugares dejan son los que hay
	if top := int64(moved.Exponent()) + int64(moved.NumDigits()); top <= -decimals.ExactPlaces || top > decimals.ExactPlaces {
		return decimal.Decimal{}, nil, ErrUnderflow
	}
	return decimals.Natural(moved.Round(decimals.ExactPlaces)), nil, nil
}

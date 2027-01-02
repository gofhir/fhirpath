package types

import (
	"errors"
	"fmt"
	"math/big"
	"math/bits"
	"regexp"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/gofhir/fhirpath/internal/decimals"
	"github.com/gofhir/fhirpath/internal/ucum"
)

// ErrIncompatibleUnits reports that two quantities are not commensurable, so no
// conversion between their units exists. Per the FHIRPath spec, "attempting to
// operate on quantities with invalid units will result in empty ({})", so
// callers translate this sentinel into an empty collection instead of failing
// the whole expression.
var ErrIncompatibleUnits = errors.New("incompatible units")

// ErrDivideByZero reports a division whose divisor is zero, which the
// specification answers with empty, not an error: "12 / 0 // empty ({ })".
// Callers translate it into an empty collection.
var ErrDivideByZero = errors.New("division by zero")

// Quantity represents a FHIRPath quantity value with a numeric value and unit.
type Quantity struct {
	value decimal.Decimal
	unit  string
}

// Quantity regex pattern: number followed by optional unit
var quantityPattern = regexp.MustCompile(`^([+-]?\d+\.?\d*)\s*(?:'([^']+)'|(\S+))?$`)

// DefaultQuantityUnit is the unit a quantity carries when its source gave none.
//
// The specification calls it "the UCUM default unit" and writes it as '1':
// 42.toQuantity() is 42 '1'. It matters that the unit is present rather than
// blank, because '1' is dimensionless and so not convertible to a meter — which
// is why 45.toQuantity('m') is empty rather than 45 'm'.
const DefaultQuantityUnit = "1"

// quantityStringPattern is the format toQuantity() accepts on a String,
// transcribed from the specification:
//
//	(?'value'(\+|-)?\d+(\.\d+)?)\s*('(?'unit'[^']+)'|(?'time'[a-zA-Z]+))?
//
// Anchored, because a partial match is not a conversion: '1.a' matches the
// pattern's value group alone and the remainder is not a unit, so the string
// does not convert at all.
var quantityStringPattern = regexp.MustCompile(`^([+-]?\d+(?:\.\d+)?)\s*(?:'([^']+)'|([a-zA-Z]+))?$`)

// ParseQuantityString converts a string to a Quantity under the rule
// toQuantity() states, and reports whether the string is convertible at all.
//
// The distinction the pattern draws is between a quoted unit and a bare word.
// A quoted unit is a UCUM code and is taken as written. A bare word is a
// calendar duration keyword, so it has to be one — '1 wk' does not convert,
// because wk is a UCUM code that was written without its quotes, while
// '4 days' does.
func ParseQuantityString(s string) (Quantity, bool) {
	matches := quantityStringPattern.FindStringSubmatch(strings.TrimSpace(s))
	if matches == nil {
		return Quantity{}, false
	}

	value, err := ParseDecimal(matches[1])
	if err != nil {
		return Quantity{}, false
	}

	switch {
	case matches[2] != "":
		return Quantity{value: value, unit: matches[2]}, true

	case matches[3] != "":
		if !calendarDurationUnits[matches[3]] {
			return Quantity{}, false
		}
		return Quantity{value: value, unit: matches[3]}, true
	}

	return Quantity{value: value, unit: DefaultQuantityUnit}, true
}

// ConvertTo restates a quantity in another unit, reporting false when the units
// are not commensurable — which the specification treats as an empty result
// rather than an error: "24 'm'.toQuantity('kg') // empty".
func (q Quantity) ConvertTo(unit string) (Quantity, bool) {
	// Un operando fuera de lo que el motor guarda no se convierte, ni a su misma
	// unidad: hacerlo racional cuesta sus dígitos, y por ninguno de los dos
	// caminos (plan 042, A2), como la ruta de la expresión. Tampoco se devuelve
	// un resultado fuera de la cota: desborda (revisión de código 1, hallazgo 3)
	if !InDecimalRange(q.value) {
		return Quantity{}, false
	}
	return q.convertTo(unit)
}

// convertTo es ConvertTo con el operando ya dentro de la cota.
func (q Quantity) convertTo(unit string) (Quantity, bool) {
	if q.unit == unit {
		return q, true
	}

	// Both sides on the calendar
	if converted, handled, err := convertCalendar(q.value, q.unit, unit); handled {
		if err != nil {
			return Quantity{}, false
		}
		// apply ya lo escribe a su escala natural
		return Quantity{value: converted, unit: unit}, true
	}

	// "When explicitly converting between UCUM definite durations and calendar
	// units of differing magnitudes, perform the conversion within the unit
	// system of the source, then change the unit to the corresponding target
	// unit." So 182.5 days is half a calendar year before it becomes 0.5 'a'.
	if isCalendarUnit(q.unit) && !isCalendarUnit(unit) {
		if keyword, ok := ucumCodeToCalendar[unit]; ok {
			if converted, handled, err := convertCalendar(q.value, q.unit, keyword); handled {
				if err != nil {
					return Quantity{}, false
				}
				return Quantity{value: dropTrailingZeros(converted), unit: unit}, true
			}
		}
	}

	// An explicit conversion may cross from a calendar keyword to its UCUM
	// counterpart, which comparison is not allowed to do on its own
	source := convertibleUnit(q.unit)
	if code, ok := explicitCalendarToUCUM[q.unit]; ok {
		source = code
	}
	target := convertibleUnit(unit)
	if code, ok := explicitCalendarToUCUM[unit]; ok {
		target = code
	}

	converted, err := ucum.Convert(q.value, source, target)
	if err != nil {
		return Quantity{}, false
	}
	// El resultado de la ruta de calendario lo guarda apply, donde la razón crece
	if converted = dropTrailingZeros(converted); !InDecimalRange(converted) {
		return Quantity{}, false
	}
	return Quantity{value: converted, unit: unit}, true
}

// NewQuantity creates a Quantity from a string.
func NewQuantity(s string) (Quantity, error) {
	matches := quantityPattern.FindStringSubmatch(strings.TrimSpace(s))
	if matches == nil {
		return Quantity{}, fmt.Errorf("invalid quantity format: %s", s)
	}

	val, err := ParseDecimal(matches[1])
	if err != nil {
		if errors.Is(err, ErrDecimalRange) {
			return Quantity{}, err
		}
		return Quantity{}, fmt.Errorf("invalid quantity value: %s", matches[1])
	}

	unit := ""
	if matches[2] != "" {
		unit = matches[2] // Quoted unit
	} else if matches[3] != "" {
		unit = matches[3] // Unquoted unit
	}

	return Quantity{value: val, unit: unit}, nil
}

// NewQuantityFromDecimal creates a Quantity from a decimal value and unit.
func NewQuantityFromDecimal(value decimal.Decimal, unit string) Quantity {
	return Quantity{value: value, unit: unit}
}

// Type returns the type name.
func (q Quantity) Type() string {
	return TypeNameQuantity
}

// Equal checks equality with another value.
// For quantities with different units, uses UCUM normalization per FHIRPath spec.
// UnitOne is an Integer or a Decimal as a Quantity of unit '1', which is how
// one compares with a quantity: 2.0.0 makes Integer and Decimal to Quantity
// implicit conversions, toQuantity() giving "the default unit ('1')", and
// 3.0.0 gives 23 = 23 '1' and 23 ~ 23 '1' as true.
func UnitOne(v Value) (Quantity, bool) {
	switch n := v.(type) {
	case Integer:
		return NewQuantityFromDecimal(n.ToDecimal().Value(), "1"), true
	case Decimal:
		return NewQuantityFromDecimal(n.Value(), "1"), true
	}
	return Quantity{}, false
}

// asQuantity is another value as a quantity to compare with: a quantity, a
// FHIR Quantity as = reads it, or a number as UnitOne has it.
func asQuantity(v Value) (Quantity, bool) {
	switch q := v.(type) {
	case Quantity:
		return q, true
	case *ObjectValue:
		converted, ok, err := q.AsQuantity()
		return converted, ok && err == nil
	}
	return UnitOne(v)
}

// inRange reports two quantities whose values are within the bound. A number
// beyond it, read from a resource and taken as a quantity of unit '1', has no
// answer against one in another unit: converting it writes out its digits, as
// a FHIR Quantity whose value overflows compares as nothing (#135, #232). In
// the same unit it compares exactly, as a decimal does.
func (q Quantity) inRange(other Quantity) bool {
	return InDecimalRange(q.value) && InDecimalRange(other.value)
}

// unitsAlike reports two quantities whose values compare as they are: in the
// same unit, or where one has no unit and takes the other's.
func (q Quantity) unitsAlike(other Quantity) bool {
	return q.unit == other.unit || q.unit == "" || other.unit == ""
}

// EqualityUndecided reports a pair that = has no answer for because of the
// bound: one value beyond it and units not alike, so that only converting one
// side to the other's unit decides them, and converting overflows.
// 1e1000 = 1e997 '10*3' is empty.
func (q Quantity) EqualityUndecided(other Quantity) bool {
	return !q.inRange(other) && !q.unitsAlike(other)
}

func (q Quantity) Equal(other Value) bool {
	o, ok := asQuantity(other)
	if !ok {
		return false
	}
	if !q.inRange(o) {
		// 1 written with 1001 zeros after the point is beyond the bound and is 1
		return q.unitsAlike(o) && CompareDecimals(q.value, o.value) == 0
	}
	// En la misma unidad, o donde una no tiene unidad, nada se convierte:
	// se comparan los decimales y no se arma ningún racional
	if q.unitsAlike(o) {
		return q.value.Equal(o.value)
	}
	// Un año o un mes, de calendario contra UCUM, no tienen unidad común: =
	// queda vacío (Comparable) y Compare no ordena; Equal tampoco los iguala,
	// para que in, distinct() y | decidan como = (1 'a' y 365.25 days)
	if crossesCalendarYear(q.unit, o.unit) {
		return false
	}

	// Unidades que se convierten son iguales cuando lo son los valores exactos,
	// sin redondear la conversión: la respuesta no depende de qué lado se
	// convierte
	order, err := q.compareExact(o)
	return err == nil && order == 0
}

// Equivalent checks equivalence with another value. As FHIRPath 3.0.0 has it,
// the two are expressed in the less granular of their units, then compared
// "on values rounded to the precision of the least precise operand", trailing
// zeroes carrying no precision: 4 'g' ~ 4040 'mg' (4 ~ 4.040, compared at
// whole grams) whichever side each stands on, and 1 year ~ 11 months.
//
// Across a year or a month, where the calendar and UCUM have no common unit,
// the calendar side is read in the UCUM unit that matches it — "convert the
// UCUM value to the UCUM unit that matches the calendar unit" — so 1 year ~
// 1 'a' and 1 year ~ 12 'mo', where = has no answer.
func (q Quantity) Equivalent(other Value) bool {
	o, ok := asQuantity(other)
	if !ok {
		return false
	}
	if !q.inRange(o) {
		return q.unitsAlike(o) && Decimal{value: q.value}.Equivalent(Decimal{value: o.value})
	}
	if crossesCalendarYear(q.unit, o.unit) {
		if isCalendarUnit(q.unit) {
			q.unit = matchingUCUMUnit(q.unit)
		} else {
			o.unit = matchingUCUMUnit(o.unit)
		}
	}
	// Una pareja sin forma racional (pH contra mol/L) no es equivalente: la
	// guarda va después de la traducción del calendario, que la deja en UCUM
	if q.noRationalForm(o) {
		return false
	}

	g, ok := inLessGranular(q, o)
	if !ok {
		return false
	}
	places := significantPlaces(g.coarse.value)
	if theirs := g.convertedPlaces(); theirs < places {
		places = theirs
	}
	return g.coarse.value.Round(places).Equal(g.convertedAt(places))
}

// granularity is two quantities expressed in the less granular unit: the
// coarse one as it is, and the fine one converted.
type granularity struct {
	coarse    Quantity
	converted decimal.Decimal
	// exact es el cociente del que se escribió converted, ninguno donde converted
	// es el valor mismo: ~ lo redondea una vez, y nunca un valor que la conversión
	// ya redondeó (plan 042, D3)
	exact exactQuotient
}

// convertedAt es el valor convertido redondeado a los lugares, una sola vez: la
// conversión exacta, con empates lejos del cero, donde se conoce, y no el
// decimal que ya la redondeó a 34 lugares, que puede empatar donde el exacto no
// (29.999999999999999999999999999999999999 seconds son
// 0.49999999999999999999999999999999999833… minute, no 0.5).
func (g granularity) convertedAt(places int32) decimal.Decimal {
	if g.exact.denominator.IsZero() {
		return g.converted.Round(places)
	}
	return g.exact.numerator.DivRound(g.exact.denominator, places)
}

// convertedPlaces son los lugares que el valor convertido tiene como Decimal,
// sin ceros finales (FHIRPath 3.0.0, Equivalence): los de su valor exacto, así
// que 200 'cm' es 2 'm', sin lugares, y 4040 'mg' es 4.04 'g', con dos. Un
// cociente que termina conserva todos sus lugares, sin tope; uno que no termina
// tiene 34, la política de una conversión que se repite (plan 042, D2). Plan 043,
// E1. Donde no hay cociente exacto el valor convertido es el valor mismo.
//
// La conversión escribe el valor exacto donde termina y cabe en un Decimal: si
// multiplicado por el divisor da el numerador, es el cociente y sus lugares son
// los suyos. Si no, el valor escrito no es el cociente (se repite, o termina más
// allá de lo que cabe, o por debajo del menor decimal) y la respuesta sale del
// divisor reducido, no del valor escrito.
func (g granularity) convertedPlaces() int32 {
	places := significantPlaces(g.converted)
	if g.exact.denominator.IsZero() || g.converted.Mul(g.exact.denominator).Equal(g.exact.numerator) {
		return places
	}
	return exactPlaces(g.exact)
}

// exactPlaces cuenta los lugares de un cociente por su fracción reducida: si el
// divisor solo se divide por 2 y por 5 termina, y tiene los lugares que big.Rat
// da sin recorrer el divisor de uno en uno (un divisor de miles de bits costaba
// cientos de MB); si no, se repite y tiene decimals.RepeatingPlaces. Un cociente
// que termina no tiene más lugares que los que cabe contar: DecimalDigits, que
// ninguna precisión de la otra cantidad iguala.
func exactPlaces(q exactQuotient) int32 {
	ratio := new(big.Rat).Quo(decimalAsRat(q.numerator), decimalAsRat(q.denominator))
	places, terminates := ratio.FloatPrec()
	if !terminates {
		return decimals.RepeatingPlaces
	}
	return int32(min(places, DecimalDigits)) //nolint:gosec // acotado por DecimalDigits
}

// decimalAsRat es un decimal como racional.
func decimalAsRat(d decimal.Decimal) *big.Rat {
	r := new(big.Rat).SetInt(d.Coefficient())
	exponent := int64(d.Exponent())
	power := new(big.Int).Exp(big.NewInt(10), big.NewInt(max(exponent, -exponent)), nil)
	if exponent >= 0 {
		return r.Mul(r, new(big.Rat).SetInt(power))
	}
	return r.Quo(r, new(big.Rat).SetInt(power))
}

// inLessGranular expresses two quantities in the less granular of their units.
// "If the conversion factor is greater than 1, then the other unit is more
// granular"; where it is 1, "choose the unit of the operator's left
// argument". Units on ratio scales convert by a factor, found once per pair
// of units; a scale with an offset, a temperature, has no factor, and a step
// of it is measured as the difference two points convert to, since a point is
// not a step: 1 '[degF]' is 255.9 'K', a degree of it 5/9 of a kelvin.
func inLessGranular(q, o Quantity) (granularity, bool) {
	if q.unit == o.unit {
		return granularity{coarse: q, converted: o.value}, true
	}
	if q.unit == "" || o.unit == "" ||
		isCalendarUnit(q.unit) && isCalendarUnit(o.unit) {
		// The calendar's own units, and a quantity without a unit, which takes
		// the other's: no offset, so one of the one unit measures a step
		step, err := unitStep(o.unit, q.unit)
		if err != nil {
			return granularity{}, false
		}
		return inUnitOfStep(q, o, step)
	}
	factor, err := ucum.Factor(convertibleUnit(o.unit), convertibleUnit(q.unit))
	if err != nil {
		if ucum.NotLinear(err) {
			return inLessGranularByPoints(q, o)
		}
		return granularity{}, false
	}
	if factor.Cmp(big.NewRat(1, 1)) > 0 {
		converted, rational, convertErr := ucum.Unscale(q.value, factor)
		return granularity{coarse: o, converted: converted, exact: quotientOf(rational)}, belowOnly(convertErr)
	}
	converted, rational, convertErr := ucum.Scale(o.value, factor)
	return granularity{coarse: q, converted: converted, exact: quotientOf(rational)}, belowOnly(convertErr)
}

// inLessGranularByPoints is inLessGranular for units on a scale with an
// offset, whose step ucum.Step measures. A scale with no step, a logarithm or
// an angle, has no unit more granular than another, and the left operand's
// unit is kept, as on a tie.
func inLessGranularByPoints(q, o Quantity) (granularity, bool) {
	// La misma escala con una anotación final es una unidad: sus valores se
	// comparan tal cual, sin la conversión, que en una raíz cuadrada pierde el
	// signo. Una pareja sin forma racional no llega aquí (Equivalent la descarta
	// antes)
	if ucum.SameScale(convertibleUnit(o.unit), convertibleUnit(q.unit)) {
		return granularity{coarse: q, converted: o.value}, true
	}
	stepRat, err := ucum.Step(convertibleUnit(o.unit), convertibleUnit(q.unit))
	if err != nil {
		return granularity{}, false
	}
	return inUnitOfStep(q, o, stepOf(new(big.Rat).Abs(stepRat)))
}

// inUnitOfStep converts into the less granular unit, given how much of q's
// unit a step of o's unit is; on a tie, q's, the left one.
func inUnitOfStep(q, o Quantity, step decimal.Decimal) (granularity, bool) {
	if step.GreaterThan(decimal.NewFromInt(1)) {
		converted, exact, err := q.convertIn(o)
		return granularity{coarse: o, converted: converted, exact: exact}, belowOnly(err)
	}
	converted, exact, err := o.convertIn(q)
	return granularity{coarse: q, converted: converted, exact: exact}, belowOnly(err)
}

// matchingUCUMUnit returns the UCUM unit a calendar duration matches: its
// exact equivalent from a week down, and the mean Julian year or month above,
// "1 year ~ 1 'a'", "1 month ~ 1 'mo'".
func matchingUCUMUnit(calendar string) string {
	switch yearsAndMonths[calendar] {
	case 12:
		return "a"
	case 1:
		return "mo"
	}
	return convertibleUnit(calendar)
}

// significantPlaces counts the digits after the decimal point that carry
// precision, which excludes trailing zeroes: 1.10 is given to one place.
func significantPlaces(d decimal.Decimal) int32 {
	exponent := d.Exponent()
	if exponent >= 0 || d.IsZero() {
		return 0
	}
	// Each trailing zero of the coefficient lifts the exponent by one, up to
	// zero, so the count stays within the exponent's range
	digits := d.Coefficient().Text(10)
	trailing := len(digits) - len(strings.TrimRight(digits, "0"))
	for ; trailing > 0 && exponent < 0; trailing-- {
		exponent++
	}
	return -exponent
}

// String returns the string representation.
// String returns the quantity in FHIRPath literal notation. A UCUM unit is
// quoted — 1 'wk' — while a calendar duration keyword is not — 1 week — which is
// how the grammar distinguishes the two.
func (q Quantity) String() string {
	value := q.valueText()
	if q.unit == "" {
		return value
	}
	if calendarDurationUnits[q.unit] {
		return value + " " + q.unit
	}
	return fmt.Sprintf("%s '%s'", value, q.unit)
}

// valueText renders the value keeping the scale it carries, so that a quantity
// computed to a given precision presents it: 1.58650000 'cm', not 1.5865 'cm'.
func (q Quantity) valueText() string {
	return plainDecimalText(q.value)
}

// plainDecimalText escribe un decimal sin exponente, con la escala que lleva:
// 15.0 para 150E-1, 150 para 15E1. Lo comparten el valor de un Quantity y el
// toString() de un Decimal escrito con exponente (FP-14), para que ambos
// escriban lo mismo.
func plainDecimalText(d decimal.Decimal) string {
	if exponent := d.Exponent(); exponent < 0 {
		return d.StringFixed(-exponent)
	}
	return decimals.Format(d)
}

// calendarDurationUnits are the time-valued keywords the grammar accepts as an
// unquoted unit (rules dateTimePrecision and pluralDateTimePrecision). Every
// other unit is a UCUM code and is quoted.
var calendarDurationUnits = func() map[string]bool {
	units := make(map[string]bool)
	for _, name := range withPlurals(calendarUnitNames) {
		units[name] = true
	}
	return units
}()

// Negate returns the quantity with its value's sign flipped, keeping the unit:
// a negative mass is still a mass.
func (q Quantity) Negate() Quantity {
	return Quantity{value: q.value.Neg(), unit: q.unit}
}

// Abs returns the quantity with a non-negative value, keeping the unit.
func (q Quantity) Abs() Quantity {
	return Quantity{value: q.value.Abs(), unit: q.unit}
}

// IsEmpty returns false for Quantity.
func (q Quantity) IsEmpty() bool {
	return false
}

// Value returns the numeric value.
func (q Quantity) Value() decimal.Decimal {
	return q.value
}

// Unit returns the unit string.
func (q Quantity) Unit() string {
	return q.unit
}

// Compare compares two quantities.
// Returns -1, 0, or 1 if units are compatible, or error if not.
// Uses UCUM normalization to compare quantities with different but compatible units.
// Implements the Comparable interface.
func (q Quantity) Compare(other Value) (int, error) {
	otherQ, ok := other.(Quantity)
	if !ok {
		return 0, fmt.Errorf("cannot compare Quantity with %s", other.Type())
	}
	// In the same unit nothing converts, nor where one has no unit and takes
	// the other's, and the values order exactly without writing out one beyond
	// the bound: a decimal read as a quantity of unit '1' orders against 1 '1'
	// as against 1 (#232)
	if q.unitsAlike(otherQ) {
		return CompareDecimals(q.value, otherQ.value), nil
	}
	if !q.inRange(otherQ) {
		return 0, ErrDecimalRange
	}

	// A calendar duration and a UCUM year or month have no common unit, as
	// Comparable says and = answers: no order either
	if q.unit != otherQ.unit && crossesCalendarYear(q.unit, otherQ.unit) {
		return 0, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, q.unit, otherQ.unit)
	}

	// Se compara sobre los valores exactos, sin redondear la conversión, para
	// que el orden concuerde con = y no dependa de qué lado se convierte
	return q.compareExact(otherQ)
}

// Comparable reports whether the two quantities can be compared, that is
// whether their units are commensurable. Quantities sharing a unit always are;
// otherwise both units must reduce to the same canonical unit.
func (q Quantity) Comparable(other Quantity) bool {
	if q.unit == other.unit || q.unit == "" || other.unit == "" {
		return true
	}

	// Calendar durations compare with each other on the calendar's own scale
	if isCalendarUnit(q.unit) && isCalendarUnit(other.unit) {
		return true
	}
	if crossesCalendarYear(q.unit, other.unit) {
		return false
	}

	return ucum.Comparable(convertibleUnit(q.unit), convertibleUnit(other.unit))
}

// Decidable reports whether the two quantities have an order: they are
// Comparable, and the library gives their conversion a rational form. A
// logarithmic, tan or square-root scale against another unit of its dimension
// has none ([pH] against mol/L, B against dB), and the pair is left undecided
// as units of another dimension are: = and the order are empty, ~ is false
// (plan 031, decision D2). The same scale with one trailing annotation is one
// unit, and decides.
func (q Quantity) Decidable(other Quantity) bool {
	return q.Comparable(other) && !q.noRationalForm(other)
}

// noRationalForm reports two different units the library gives no rational
// conversion, see Decidable. It asks nothing of dimension: units of another
// dimension are not in it, and are no pair to convert either.
func (q Quantity) noRationalForm(other Quantity) bool {
	// La misma unidad, una sin unidad y dos palabras de calendario no convierten
	// nada que la biblioteca pueda rechazar
	if q.unit == other.unit || q.unit == "" || other.unit == "" ||
		isCalendarUnit(q.unit) && isCalendarUnit(other.unit) {
		return false
	}
	return ucum.Undecidable(convertibleUnit(q.unit), convertibleUnit(other.unit))
}

// crossesCalendarYear reports a calendar duration against a UCUM unit where
// either is above a week. One of each system meets only at a week and below,
// where the two agree by definition. A year or a month differs between them —
// a calendar year is 365 days, a UCUM year 365.25 — so no common unit exists
// and the comparison has no answer: 1 'a' = 365 days is empty, as is
// 1 month = 30 'd'. A quantity without a unit takes the other's, and crosses nothing.
func crossesCalendarYear(left, right string) bool {
	return left != "" && right != "" &&
		isCalendarUnit(left) != isCalendarUnit(right) && (aboveWeek(left) || aboveWeek(right))
}

// calendarToUCUM maps the calendar duration keywords onto the UCUM codes they
// convert to exactly, so that 7 days and 1 'wk' compare.
//
// Years and months are deliberately absent: a calendar year lands on the same
// date a year later while a UCUM year is a fixed 365.25 days, and the
// specification requires an explicit conversion to cross between them.
var calendarToUCUM = map[string]string{
	"week": "wk", "weeks": "wk",
	"day": "d", "days": "d",
	"hour": "h", "hours": "h",
	"minute": "min", "minutes": "min",
	"second": "s", "seconds": "s",
	"millisecond": "ms", "milliseconds": "ms",
}

// convertibleUnit returns the unit to convert with, translating a calendar
// keyword to its exact UCUM equivalent where one exists.
func convertibleUnit(unit string) string {
	if code, ok := calendarToUCUM[unit]; ok {
		return code
	}
	return unit
}

// calendarUnitSeconds is the length the specification assigns each calendar
// duration, from its table of conversion factors:
//
//	1 year = 12 months or 365 days     1 day    = 24 hours
//	1 month = 30 days                  1 hour   = 60 minutes
//	1 week = 7 days                    1 minute = 60 seconds
//
// These are the calendar's own lengths, not UCUM's. A UCUM year is 365.25 days
// and a UCUM month 30.4375, which is why the two systems only meet at a week and
// below, where the specification says the factors "are the same as UCUM, so can
// be used interchangeably".
var calendarUnitSeconds = map[string]int64{
	unitNameYear:   365 * 24 * 60 * 60,
	unitNameMonth:  30 * 24 * 60 * 60,
	unitNameWeek:   7 * 24 * 60 * 60,
	unitNameDay:    24 * 60 * 60,
	unitNameHour:   60 * 60,
	unitNameMinute: 60,
	unitNameSecond: 1,
}

// calendarUnitMilliseconds indexes the same table in milliseconds, so that the
// millisecond keyword takes part without fractional arithmetic.
var calendarUnitMilliseconds = func() map[string]decimal.Decimal {
	lengths := map[string]decimal.Decimal{
		unitNameMillisecond: decimal.NewFromInt(1),
	}
	for unit, seconds := range calendarUnitSeconds {
		lengths[unit] = decimal.NewFromInt(seconds * 1000)
	}

	// The grammar accepts either spelling
	for unit, length := range lengths {
		lengths[unit+"s"] = length
	}
	return lengths
}()

// yearsAndMonths are the two units whose relationship to each other is fixed at
// twelve while their relationship to a day is not.
//
// This is the non-transitivity the specification warns about: "1 year ~ 12
// months and 1 month = 30 days, but 1 year != 360 days". Going through days
// would make a year 12.1666 months, so year and month convert directly.
var yearsAndMonths = map[string]int{
	unitNameYear: 12, unitNameYear + "s": 12,
	unitNameMonth: 1, unitNameMonth + "s": 1,
}

// aboveWeek reports whether a unit measures a year or a month, in either system.
// These are the durations whose length the calendar and UCUM disagree about, so
// they are the ones that cannot cross between the two.
func aboveWeek(unit string) bool {
	if _, ok := yearsAndMonths[unit]; ok {
		return true
	}
	return unit == "a" || unit == "mo"
}

// isCalendarUnit reports whether a unit is one of the calendar duration keywords.
func isCalendarUnit(unit string) bool {
	_, ok := calendarUnitMilliseconds[unit]
	return ok
}

// calendarRatio es cuántas de una unidad de calendario vale una de otra, como una
// fracción reducida de enteros: los largos, en milisegundos, y un año contra un
// mes es 12.
type calendarRatio struct {
	numerator, denominator decimal.Decimal
	// whole es un divisor de uno: la razón es un entero
	whole bool
	// grows es una razón mayor que 1: solo ella saca un valor de la cota
	grows bool
	// places son los lugares que a lo más suma un cociente por el divisor: el mayor
	// exponente de 2 y 5 en él, como 1/60 = 1/(2^2·3·5) suma dos
	places int
	// rest es lo que al divisor le queda de otros primos, 3 en 1/60: el cociente
	// termina solo donde divide al valor
	rest    int64
	restBig *big.Int
	// denInt es el divisor entero
	denInt int64
	// unit es lo que vale una unidad en la otra, hallado una vez: es lo que pide
	// el paso cada vez que ~ compara
	unit decimal.Decimal
}

// calendarRatios tiene la razón de cada pareja de palabras de calendario, hallada una vez.
var calendarRatios = func() map[[2]string]calendarRatio {
	ratios := make(map[[2]string]calendarRatio, len(calendarUnitMilliseconds)*len(calendarUnitMilliseconds))
	one := decimal.NewFromInt(1)
	for from := range calendarUnitMilliseconds {
		for to := range calendarUnitMilliseconds {
			lengthFrom, lengthTo, _ := calendarLengths(from, to)
			num, den := lengthFrom.IntPart(), lengthTo.IntPart()
			divisor := gcd(num, den)
			num, den = num/divisor, den/divisor
			twos, fives, rest := 0, 0, den
			for ; rest%2 == 0; rest /= 2 {
				twos++
			}
			for ; rest%5 == 0; rest /= 5 {
				fives++
			}
			ratio := calendarRatio{
				numerator:   decimal.NewFromInt(num),
				denominator: decimal.NewFromInt(den),
				whole:       den == 1,
				grows:       num > den,
				places:      max(twos, fives),
				rest:        rest,
				restBig:     big.NewInt(rest),
				denInt:      den,
			}
			if unit, _, err := ratio.apply(one); err == nil {
				ratio.unit = unit
			}
			ratios[[2]string{from, to}] = ratio
		}
	}
	return ratios
}()

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// apply convierte un valor por la razón: exacto donde termina en 1000 lugares, a
// 34 lugares si no (decimals.FromRat), y da el cociente del que se escribió donde
// no es el valor mismo. err es ucum.ErrUnderflow para un valor distinto de cero
// por debajo del menor decimal.
func (r calendarRatio) apply(value decimal.Decimal) (decimal.Decimal, exactQuotient, error) {
	written, exact, err := r.write(value)
	if err == nil && r.grows && !InDecimalRange(written) {
		return decimal.Decimal{}, exact, ErrDecimalRange
	}
	return written, exact, err
}

// write es apply sin la guarda de la cota.
func (r calendarRatio) write(value decimal.Decimal) (decimal.Decimal, exactQuotient, error) {
	if value.IsZero() {
		return decimal.New(0, 0), exactQuotient{}, nil
	}
	scaled := value.Mul(r.numerator)
	if r.whole {
		return decimals.Natural(scaled), exactQuotient{}, nil
	}
	exact := exactQuotient{scaled, r.denominator}
	if r.unit.Sign() != 0 && value.Equal(oneDecimal) {
		return r.unit, exact, nil
	}

	// El cociente termina donde lo que el divisor tiene además de 2 y 5 divide al
	// valor, en a lo más los lugares del valor y los de esos dos
	places := decimals.RepeatingPlaces
	if r.rest == 1 || divides(value, r) {
		places = max(0, -int(scaled.Exponent())) + r.places
	}
	if places <= decimals.ExactPlaces {
		if quotient, ok := longDivide(scaled, r.denInt, places); ok && !quotient.IsZero() {
			return decimals.Natural(quotient), exact, nil
		}
		if quotient := scaled.DivRound(r.denominator, int32(places)); !quotient.IsZero() {
			return decimals.Natural(quotient), exact, nil
		}
	}

	// Lo que ni 34 lugares escriben, o más de 1000 lugares exactos, lo decide el racional
	written, ok := decimals.FromRat(new(big.Rat).Quo(scaled.Rat(), r.denominator.Rat()))
	if !ok {
		return decimal.Decimal{}, exact, ucum.ErrUnderflow
	}
	return written, exact, nil
}

// longDivide divide un valor de coeficiente de 64 bits por un divisor entero
// chico a los lugares dados, con el empate lejos del cero, por división larga en
// palabras de 64 bits: el mismo resultado que DivRound, con una fracción de sus
// asignaciones (revisión de código 2, hallazgo 4). ok es falso donde no cabe en
// palabras y lo hace DivRound.
func longDivide(value decimal.Decimal, den int64, places int) (decimal.Decimal, bool) {
	small := value.CoefficientInt64()
	if !decimal.New(small, value.Exponent()).Equal(value) || den <= 0 || den >= 1<<35 {
		return decimal.Decimal{}, false
	}
	// lugares que la división larga debe sacar después del entero: 10^(exp+places)
	digits := int(value.Exponent()) + places
	if digits < 0 || digits > 200 {
		return decimal.Decimal{}, false
	}
	negative := small < 0
	magnitude := uint64(small) //nolint:gosec // se niega abajo si es negativo
	if negative {
		magnitude = -magnitude
	}
	divisor := uint64(den)
	remainder := magnitude % divisor
	result := new(big.Int).SetUint64(magnitude / divisor)
	chunk := new(big.Int)
	for left := digits; left > 0; {
		step := min(left, 17)
		power := pow10Words[step]
		hi, lo := bits.Mul64(remainder, power)
		quotient, next := bits.Div64(hi, lo, divisor)
		result.Mul(result, chunk.SetUint64(power)).Add(result, chunk.SetUint64(quotient))
		remainder = next
		left -= step
	}
	if remainder*2 >= divisor {
		result.Add(result, big.NewInt(1))
	}
	if negative {
		result.Neg(result)
	}
	return decimal.NewFromBigInt(result, -int32(places)), true //nolint:gosec // places <= ExactPlaces
}

// pow10Words son las potencias de diez que caben en una palabra de 64 bits y
// sirven de paso a la división larga.
var pow10Words = [18]uint64{1, 10, 100, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13, 1e14, 1e15, 1e16, 1e17}

// divides dice si el resto de la razón divide al coeficiente del valor.
func divides(value decimal.Decimal, r calendarRatio) bool {
	if small := value.CoefficientInt64(); decimal.New(small, value.Exponent()).Equal(value) {
		return small%r.rest == 0
	}
	coefficient := value.Coefficient()
	return coefficient.Mod(coefficient, r.restBig).Sign() == 0
}

var oneDecimal = decimal.NewFromInt(1)

// exactQuotient es un valor que la conversión no ha redondeado: numerador sobre
// divisor, enteros o decimales. El valor cero no es cociente: es un valor que es
// su propio decimal.
type exactQuotient struct{ numerator, denominator decimal.Decimal }

// quotientOf es el cociente que es un racional.
func quotientOf(r *big.Rat) exactQuotient {
	if r == nil {
		return exactQuotient{}
	}
	return exactQuotient{decimal.NewFromBigInt(r.Num(), 0), decimal.NewFromBigInt(r.Denom(), 0)}
}

// convertCalendar restates a calendar duration in another calendar unit,
// choosing the shortest conversion chain — which the specification requires:
// "If converting to/from years or months you shall use the shortest conversion
// chain possible" — y exacta (plan 042): los largos son enteros, así que el
// valor es una razón por un entero y se escribe como la de UCUM
// (decimals.FromRat), el mismo valor por uno u otro sistema.
//
// handled es falso salvo que ambas unidades sean palabras de calendario; err es
// ucum.ErrUnderflow para un valor distinto de cero por debajo del menor decimal.
// Quien llama ha dejado el valor dentro de DecimalDigits.
func convertCalendar(value decimal.Decimal, from, to string) (converted decimal.Decimal, handled bool, err error) {
	converted, _, handled, err = convertCalendarExact(value, from, to)
	return converted, handled, err
}

// convertCalendarExact es convertCalendar, y da también el cociente del que se
// escribió el decimal, ninguno donde el valor es exacto como está.
func convertCalendarExact(value decimal.Decimal, from, to string) (converted decimal.Decimal, exact exactQuotient, handled bool, err error) {
	if from == to {
		return value, exactQuotient{}, true, nil
	}
	ratio, ok := calendarRatios[[2]string{from, to}]
	if !ok {
		return decimal.Decimal{}, exactQuotient{}, false, nil
	}
	converted, exact, err = ratio.apply(value)
	return converted, exact, true, err
}

// explicitCalendarToUCUM extends calendarToUCUM with the two keywords that have
// no exact UCUM equivalent, for use by toQuantity() alone.
//
// The specification allows the crossing only when it is asked for: "Note that
// explicit conversion using toQuantity() will change code-systems to
// intentionally perform this equality", after stating that 1 year = 1 'a' is
// otherwise empty. So this table is not reachable from comparison.
var explicitCalendarToUCUM = map[string]string{
	unitNameYear: "a", unitNameYear + "s": "a",
	unitNameMonth: "mo", unitNameMonth + "s": "mo",
}

// ucumCodeToCalendar inverts the correspondence, naming the calendar keyword a
// UCUM duration code stands opposite. Used when an explicit conversion has to
// finish inside the calendar before changing systems.
var ucumCodeToCalendar = map[string]string{
	"a": unitNameYear, "mo": unitNameMonth, "wk": unitNameWeek,
	"d": unitNameDay, "h": unitNameHour, "min": unitNameMinute,
	"s": unitNameSecond, "ms": unitNameMillisecond,
}

// valueIn returns q's value expressed in target's unit.
// Returns ErrIncompatibleUnits when the two units are not commensurable.
func (q Quantity) valueIn(target Quantity) (decimal.Decimal, error) {
	converted, _, err := q.convertIn(target)
	return converted, err
}

// convertIn es valueIn, y da también el cociente exacto del que se escribió el
// valor: ninguno donde pasa sin tocar o no tiene forma racional.
func (q Quantity) convertIn(target Quantity) (decimal.Decimal, exactQuotient, error) {
	// Same unit, or a unitless operand: the value carries over untouched.
	if q.unit == target.unit || q.unit == "" || target.unit == "" {
		return q.value, exactQuotient{}, nil
	}

	// Un operando fuera de lo que el motor guarda no se convierte: hacerlo
	// racional cuesta sus dígitos (plan 042, A2)
	if !InDecimalRange(q.value) {
		return decimal.Decimal{}, exactQuotient{}, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, target.unit, q.unit)
	}

	// Two calendar durations convert within the calendar
	if converted, exact, handled, err := convertCalendarExact(q.value, q.unit, target.unit); handled {
		if err != nil {
			return decimal.Decimal{}, exact, fmt.Errorf("%w (%w): %s and %s", ErrIncompatibleUnits, err, target.unit, q.unit)
		}
		return converted, exact, nil
	}

	converted, rational, err := ucum.ConvertExact(q.value, convertibleUnit(q.unit), convertibleUnit(target.unit))
	if err != nil {
		return decimal.Decimal{}, quotientOf(rational), fmt.Errorf("%w (%w): %s and %s", ErrIncompatibleUnits, err, target.unit, q.unit)
	}
	return converted, quotientOf(rational), nil
}

// compareExact ordena dos cantidades de unidades distintas por sus valores
// exactos, nunca por una conversión redondeada. Dos duraciones de calendario se
// comparan por los largos del propio calendario, como decimales; una unidad UCUM
// se convierte con los racionales de la biblioteca. Una unidad sin forma
// racional, un logaritmo, no se compara con otra unidad: da ErrIncompatibleUnits,
// como una de otra dimensión.
// Devuelve ErrIncompatibleUnits si las unidades no son conmensurables.
func (q Quantity) compareExact(o Quantity) (int, error) {
	// Dos duraciones de calendario se convierten dentro del calendario: los
	// valores se comparan multiplicados cada uno por su largo, sin dividir
	if lq, lo, ok := calendarLengths(q.unit, o.unit); ok {
		return q.value.Mul(lq).Cmp(o.value.Mul(lo)), nil
	}

	from, to := convertibleUnit(o.unit), convertibleUnit(q.unit)
	if from == to {
		return q.value.Cmp(o.value), nil
	}

	// En una escala de razón, o por el factor es q cuando q por el divisor del
	// factor es o por su dividendo: el factor se halla una vez por par de
	// unidades, y lo que se multiplica son decimales exactos
	factor, err := ucum.Factor(from, to)
	if err == nil {
		return q.value.Mul(decimal.NewFromBigInt(factor.Denom(), 0)).Cmp(o.value.Mul(decimal.NewFromBigInt(factor.Num(), 0))), nil
	}
	if !ucum.NotLinear(err) {
		return 0, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, q.unit, o.unit)
	}

	// La misma escala con una anotación final (pH y [pH]{x}) es una unidad: sus
	// valores se comparan tal cual
	if ucum.SameScale(from, to) {
		return q.value.Cmp(o.value), nil
	}

	// Una escala con desplazamiento se convierte con los racionales de la
	// biblioteca
	converted, err := ucum.ConvertRat(o.value.Rat(), from, to)
	if err == nil {
		return q.value.Mul(decimal.NewFromBigInt(converted.Denom(), 0)).Cmp(decimal.NewFromBigInt(converted.Num(), 0)), nil
	}
	// Una escala sin forma racional, un logaritmo, no se ordena contra otra
	// unidad: la pareja queda sin decidir (plan 031, D2)
	return 0, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, q.unit, o.unit)
}

// calendarLengths da los largos de dos palabras de calendario en una escala
// común: un valor de una es un valor de la otra cuando coinciden los valores
// por sus largos. ok es falso salvo que ambas sean palabras de calendario.
func calendarLengths(left, right string) (l, r decimal.Decimal, ok bool) {
	if !isCalendarUnit(left) || !isCalendarUnit(right) {
		return l, r, false
	}

	// Year against month is the one pair that does not go through a duration
	if leftFactor, ok := yearsAndMonths[left]; ok {
		if rightFactor, ok := yearsAndMonths[right]; ok {
			return decimal.NewFromInt(int64(leftFactor)), decimal.NewFromInt(int64(rightFactor)), true
		}
	}
	return calendarUnitMilliseconds[left], calendarUnitMilliseconds[right], true
}

// dropTrailingZeros returns the value at its natural scale. Division runs at a
// fixed scale, so 3 'g' converted to 'mg' comes back as 3000.0000000000000000;
// the zeros are an artifact of how the quotient was computed, not precision the
// value carries, and they would otherwise be presented as significant.
func dropTrailingZeros(d decimal.Decimal) decimal.Decimal {
	return decimals.Natural(d)
}

// Add adds two quantities in the more granular of their units: "The unit of
// the result will be the most granular unit of either input" (2.0.0), 3 'm' +
// 3 'cm' is 303 'cm', and where neither is, the left operand's, as 3.0.0
// chooses. A special unit, Cel or [degF], does not combine with another unit:
// "Attempting to operate on quantities with invalid or "special" units will
// result in empty", ErrIncompatibleUnits. Two in the same unit add, 1 'Cel' +
// 1 'Cel' being 2 'Cel', which the text leaves open.
func (q Quantity) Add(other Quantity) (Quantity, error) {
	if err := q.operandsInRange(other); err != nil {
		return Quantity{}, err
	}
	unit, lhs, rhs, err := q.inFinerUnit(other)
	if err != nil {
		return Quantity{}, err
	}
	sum := decimals.Computed(lhs.Add(rhs))
	if !InDecimalRange(sum) {
		return Quantity{}, fmt.Errorf("%w: a sum beyond the bound", ErrDecimalRange)
	}
	return Quantity{value: sum, unit: q.acrossTimeSystems(other, unit, sum)}, nil
}

// Subtract subtracts two quantities.
// Units are handled as in [Quantity.Add].
func (q Quantity) Subtract(other Quantity) (Quantity, error) {
	if err := q.operandsInRange(other); err != nil {
		return Quantity{}, err
	}
	unit, lhs, rhs, err := q.inFinerUnit(other)
	if err != nil {
		return Quantity{}, err
	}
	difference := decimals.Computed(lhs.Sub(rhs))
	if !InDecimalRange(difference) {
		return Quantity{}, fmt.Errorf("%w: a difference beyond the bound", ErrDecimalRange)
	}
	return Quantity{value: difference, unit: q.acrossTimeSystems(other, unit, difference)}, nil
}

// acrossTimeSystems names the unit of a sum of a calendar duration and a UCUM
// one in the calendar: "When the operands come from different time-valued
// unit systems, the result is expressed in calendar units" (3.0.0), so
// 60 's' + 2 minutes is 180 seconds. Any other sum keeps unit.
func (q Quantity) acrossTimeSystems(other Quantity, unit string, value decimal.Decimal) string {
	if isCalendarUnit(q.unit) == isCalendarUnit(other.unit) || isCalendarUnit(unit) {
		return unit
	}
	keyword, ok := ucumCodeToCalendar[unit]
	if !ok {
		return unit
	}
	if value.Abs().Equal(decimal.NewFromInt(1)) {
		return keyword
	}
	return keyword + "s"
}

// inFinerUnit returns the unit addition takes, and both values in it. A
// quantity without a unit takes the other's.
func (q Quantity) inFinerUnit(other Quantity) (unit string, lhs, rhs decimal.Decimal, err error) {
	switch {
	case q.unit == other.unit || other.unit == "":
		return q.unit, q.value, other.value, nil
	case q.unit == "":
		return other.unit, q.value, other.value, nil
	case isSpecialUnit(q.unit) || isSpecialUnit(other.unit):
		return "", decimal.Decimal{}, decimal.Decimal{}, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, q.unit, other.unit)
	}
	// One of other's unit, in q's: below one, other's unit is the finer
	step, err := unitStep(other.unit, q.unit)
	if err != nil {
		return "", decimal.Decimal{}, decimal.Decimal{}, err
	}
	// Only the operand converted loses the zeros conversion leaves; the other
	// keeps the precision it was written with: 2.00 'mg' + 1 'g' is 1002.00 'mg'
	if step.LessThan(decimal.NewFromInt(1)) {
		lhs, err = q.valueIn(other)
		return other.unit, dropTrailingZeros(lhs), other.value, err
	}
	rhs, err = other.valueIn(q)
	return q.unit, q.value, dropTrailingZeros(rhs), err
}

// isSpecialUnit reports a unit on a scale with no single factor, Cel or
// [degF], one of UCUM's "special" units on non-ratio scales. A calendar
// keyword is none.
func isSpecialUnit(unit string) bool {
	return unit != "" && !isCalendarUnit(unit) && ucum.Special(convertibleUnit(unit))
}

// MultiplyQuantity multiplies two quantities, combining their units:
// 2 'cm' by 2 'm' is 400 'cm2'. Commensurable units are read in the finer of
// the two; the others are composed as written, 10 'mg/mL' by 5 'L' being
// 50 'mg.L/mL'.
func (q Quantity) MultiplyQuantity(other Quantity) (Quantity, error) {
	// A quantity of the default unit '1' scales the other, as a number does,
	// a calendar duration or a special unit among them: "Multiplication
	// involving calendar units (apart from the UCUM default unit '1') will
	// return empty"
	if other.unit == DefaultQuantityUnit {
		return q.Multiply(other.value), nil
	}
	if q.unit == DefaultQuantityUnit {
		return other.Multiply(q.value), nil
	}
	// Computing with an operand out of range costs its digits (#232)
	if !InDecimalRange(q.value) || !InDecimalRange(other.value) {
		return Quantity{}, ErrDecimalRange
	}
	value, unit, err := ucum.Multiply(q.value, q.unit, other.value, other.unit)
	return combinedQuantity(value, unit, err, q.unit, other.unit)
}

// DivideQuantity divides two quantities, combining their units:
// 4 'g' by 2 'm' is 2 'g/m'.
func (q Quantity) DivideQuantity(other Quantity) (Quantity, error) {
	if other.value.IsZero() {
		return Quantity{}, ErrDivideByZero
	}
	// Divided by the default unit '1', a quantity is divided by a number
	if other.unit == DefaultQuantityUnit {
		return q.Divide(other.value)
	}
	if !InDecimalRange(q.value) || !InDecimalRange(other.value) {
		return Quantity{}, ErrDecimalRange
	}
	value, unit, err := ucum.Divide(q.value, q.unit, other.value, other.unit, DivisionPlaces)
	return combinedQuantity(value, unit, err, q.unit, other.unit)
}

// combinedQuantity is what two quantities combined give: a value outside the
// decimals the engine holds overflows; any other error is units that do not
// combine, a special one among them.
func combinedQuantity(value decimal.Decimal, unit string, err error, left, right string) (Quantity, error) {
	switch {
	case errors.Is(err, ucum.ErrUnderflow) || err == nil && !InDecimalRange(value):
		return Quantity{}, ErrDecimalRange
	case err != nil:
		return Quantity{}, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, left, right)
	}
	return Quantity{value: value, unit: unit}, nil
}

// Multiply multiplies the quantity by a number.
func (q Quantity) Multiply(factor decimal.Decimal) Quantity {
	return Quantity{value: decimals.Computed(q.value.Mul(factor)), unit: q.unit}
}

// Divide divide el Quantity entre un número: su valor, como el cociente de un
// Decimal (plan 041, H2 y H3): exacto si termina, a la escala que prefiere, y a
// 16 lugares si no.
func (q Quantity) Divide(divisor decimal.Decimal) (Quantity, error) {
	if divisor.IsZero() {
		return Quantity{}, ErrDivideByZero
	}
	quotient, ok := divideDecimals(q.value, divisor, true)
	if !ok {
		return Quantity{}, ErrDecimalRange
	}
	return Quantity{value: quotient, unit: q.unit}, nil
}

// SumQuantities suma una colección de cantidades sin depender del orden de sus
// ítems (plan 041, H4 y revisión de código 2, hallazgo 1). Se decide sobre toda
// la colección y no pareja por pareja, porque + no es asociativo entre
// unidades: 1 year + 1 's' es vacío y 1 year + 1 day + 1 's' no.
//
// La unidad final es la más fina de las que aparecen, como en +: una unidad a
// la que se convierten todas las demás, directamente, y en la que el valor de
// una de las demás es al menos uno. Si hay empate entre unidades que valen lo
// mismo, la de menor texto. Si ninguna unidad da, o dos unidades no se
// combinan, la suma es vacía (false): es lo que dice + de cada ítem con la
// unidad final, y no depende de por dónde se empiece.
//
// Cada ítem se convierte a la unidad final con el factor exacto de valueIn y
// pierde los ceros de la conversión, como el operando convertido de +; el que
// ya está en ella conserva su escala. El total lleva la mayor escala. Entre un
// sistema de calendario y uno UCUM, el resultado se nombra en el calendario
// (acrossTimeSystems).
func SumQuantities(quantities []Quantity) (Quantity, bool) {
	// un operando fuera de lo que el motor guarda no se suma: escribir su suma
	// cuesta sus dígitos (revisión de código 3, hallazgo R6). El total sí puede
	// salirse del rango, para que el promedio lo acote
	for _, q := range quantities {
		if !InDecimalRange(q.value) {
			return Quantity{}, false
		}
	}
	units, calendar, other := distinctUnits(quantities)
	unit, ok := finestUnit(units, unitStep)
	if !ok {
		return Quantity{}, false
	}
	target := Quantity{unit: unit}
	var total decimal.Decimal
	for _, q := range quantities {
		value := q.value
		if q.unit != unit && q.unit != "" && unit != "" {
			converted, err := q.valueIn(target)
			if err != nil {
				return Quantity{}, false
			}
			value = dropTrailingZeros(converted)
		}
		total = total.Add(value)
	}
	total = decimals.Computed(total)
	if calendar && other && unit != "" && !isCalendarUnit(unit) {
		if keyword, found := ucumCodeToCalendar[unit]; found {
			unit = keyword
			if !total.Abs().Equal(decimal.NewFromInt(1)) {
				unit += "s"
			}
		}
	}
	return Quantity{value: total, unit: unit}, true
}

// unitStep es lo que vale una unidad en otra: 1 'g' en 'mg' es 1000. Es la
// razón entre las dos unidades, y no la conversión de un valor: una unidad
// mucho menor que otra, 1 '10*-1000.mm' en 'm', vale menos que lo que el motor
// guarda y es cero aquí, que solo la ordena (plan 042, revisión de código 1,
// hallazgo 1). El desborde por abajo es de un operando, que se convierte con
// valueIn.
func unitStep(from, to string) (decimal.Decimal, error) {
	if from == to || from == "" || to == "" {
		return decimal.NewFromInt(1), nil
	}
	if ratio, ok := calendarRatios[[2]string{from, to}]; ok {
		return ratio.unit, nil
	}
	factor, err := ucum.Factor(convertibleUnit(from), convertibleUnit(to))
	if err == nil {
		return decimals.FromRatStep(factor), nil
	}
	if !ucum.NotLinear(err) {
		return decimal.Decimal{}, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, to, from)
	}
	return Quantity{value: decimal.NewFromInt(1), unit: from}.valueIn(Quantity{unit: to})
}

// stepOf es lo que vale una unidad fina en la gruesa, para ordenar las dos
// unidades. Un paso que el decimal no escribe, por debajo de 10^-1000 o redondeado a cero en 34 lugares, no es un
// paso desconocido: su orden sale del racional (revisión de código 2, hallazgo 2).
func stepOf(r *big.Rat) decimal.Decimal {
	if step := decimals.FromRatStep(r); !step.IsZero() || r.Sign() == 0 {
		return step
	}
	// 10^d con d = lugares del numerador menos los del divisor, o uno menos
	d := len(r.Num().String()) - len(r.Denom().String())
	scaledNum, scaledDen := new(big.Int).Set(r.Num()), new(big.Int).Set(r.Denom())
	ten := big.NewInt(10)
	if d >= 0 {
		scaledDen.Mul(scaledDen, new(big.Int).Exp(ten, big.NewInt(int64(d)), nil))
	} else {
		scaledNum.Mul(scaledNum, new(big.Int).Exp(ten, big.NewInt(int64(-d)), nil))
	}
	if scaledNum.Cmp(scaledDen) < 0 {
		d--
	}
	return decimal.New(1, int32(d)) //nolint:gosec // d lo acota el tamaño de un racional
}

// belowOnly dice si una conversión no falló, o solo desbordó por abajo: ~ redondea
// el cociente exacto y no necesita el decimal que no cabe.
func belowOnly(err error) bool {
	return err == nil || errors.Is(err, ucum.ErrUnderflow)
}

// operandsInRange pide a los dos operandos de una suma o resta estar dentro de la
// cota antes de cualquier aritmética: el que no se convierte también se suma
// (revisión de código 1, hallazgo 2).
func (q Quantity) operandsInRange(other Quantity) error {
	if !InDecimalRange(q.value) || !InDecimalRange(other.value) {
		return fmt.Errorf("%w: a quantity beyond the bound", ErrDecimalRange)
	}
	return nil
}

// finestUnit elige la unidad final de una suma entre las distintas, ordenadas:
// la que recibe a todas las demás, directamente, y en la que cada otra vale al
// menos uno. Con una sola es ella, y con ninguna no hay unidad. Con una unidad
// especial, Cel o [degF], y otra, no se combinan.
//
// Se busca en dos pasos y no probando cada unidad contra cada una (n² cambios,
// revisión de código 3, hallazgo R4): un torneo deja la más fina que se pudo
// comparar, en n cambios de unidad, y las que valen lo mismo que ella son las únicas
// elegibles, en orden de texto; cada una se verifica contra todas. Una unidad
// que sí recibe a todas no pierde el torneo contra ninguna, porque ninguna vale
// menos que ella. Las que valen lo mismo pueden diferir en lo que reciben: 's' y
// second valen lo mismo, y year llega a second y no a 's' (hallazgo R3).
// step es unitStep, salvo en la prueba que cuenta sus llamadas.
func finestUnit(units []string, step func(from, to string) (decimal.Decimal, error)) (string, bool) {
	switch len(units) {
	case 0:
		return "", true
	case 1:
		return units[0], true
	}
	for _, unit := range units {
		if isSpecialUnit(unit) {
			return "", false
		}
	}
	one := decimal.NewFromInt(1)
	best := units[0]
	for _, unit := range units[1:] {
		if value, err := step(best, unit); err == nil && value.GreaterThan(one) {
			best = unit
		}
	}
	for _, candidate := range units {
		if candidate != best {
			if value, err := step(candidate, best); err != nil || !value.Equal(one) {
				continue
			}
		}
		if receivesAll(candidate, units, step) {
			return candidate, true
		}
	}
	return "", false
}

// receivesAll dice si todas las unidades convierten a candidate, y si cada una
// vale en ella al menos uno.
func receivesAll(candidate string, units []string, step func(from, to string) (decimal.Decimal, error)) bool {
	for _, unit := range units {
		if unit == candidate {
			continue
		}
		if value, err := step(unit, candidate); err != nil || value.LessThan(decimal.NewFromInt(1)) {
			return false
		}
	}
	return true
}

// distinctUnits da las unidades distintas de una colección, ordenadas, sin la
// vacía, y si hay entre ellas de calendario y de otro sistema.
func distinctUnits(quantities []Quantity) (units []string, calendar, other bool) {
	seen := map[string]bool{}
	for _, q := range quantities {
		if q.unit == "" {
			continue
		}
		if !seen[q.unit] {
			seen[q.unit] = true
			units = append(units, q.unit)
		}
		if isCalendarUnit(q.unit) {
			calendar = true
		} else {
			other = true
		}
	}
	slices.Sort(units)
	return units, calendar, other
}

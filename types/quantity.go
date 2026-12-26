package types

import (
	"errors"
	"fmt"
	"math"
	"math/big"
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
	if q.unit == unit {
		return q, true
	}

	// Both sides on the calendar
	if converted, ok := convertCalendar(q.value, q.unit, unit); ok {
		return Quantity{value: dropTrailingZeros(converted), unit: unit}, true
	}

	// "When explicitly converting between UCUM definite durations and calendar
	// units of differing magnitudes, perform the conversion within the unit
	// system of the source, then change the unit to the corresponding target
	// unit." So 182.5 days is half a calendar year before it becomes 0.5 'a'.
	if isCalendarUnit(q.unit) && !isCalendarUnit(unit) {
		if keyword, ok := ucumCodeToCalendar[unit]; ok {
			if converted, ok := convertCalendar(q.value, q.unit, keyword); ok {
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
	return Quantity{value: dropTrailingZeros(converted), unit: unit}, true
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
	if theirs := g.finePlaces(); theirs < places {
		places = theirs
	}
	return g.coarse.value.Round(places).Equal(g.converted.Round(places))
}

// granularity is two quantities expressed in the less granular unit: the
// coarse one as it is, the fine one converted, and how much of the coarse unit
// one of the fine unit is.
type granularity struct {
	coarse, fine Quantity
	converted    decimal.Decimal
	// fineStep is how much of the coarse unit one of the fine unit is, or zero
	// on a scale with no step
	fineStep decimal.Decimal
}

// finePlaces returns how many places the fine value carries once converted.
// Its precision is what it was written with, in its own unit: 200 'cm' is
// given to the centimeter, so in meters to two places, though it converts to
// 2 'm'. Where no step is known, the converted value's own places stand in.
func (g granularity) finePlaces() int32 {
	if g.fineStep.IsZero() {
		return significantPlaces(g.converted)
	}
	// One unit of the fine value's last place, 10^-p, is 10^-p * step in the
	// coarse unit; its first significant digit is the last place there
	step := g.fineStep.Abs()
	digits := step.NumDigits()
	if digits > math.MaxInt32 {
		return significantPlaces(g.converted)
	}
	return significantPlaces(g.fine.value) - int32(digits) - step.Exponent() + 1 //nolint:gosec // digits is bounded just above
}

// inLessGranular expresses two quantities in the less granular of their units.
// "If the conversion factor is greater than 1, then the other unit is more
// granular"; where it is 1, "choose the unit of the operator's left
// argument". Units on ratio scales convert by a factor, found once per pair
// of units; a scale with an offset, a temperature, has no factor, and a step
// of it is measured as the difference two points convert to, since a point is
// not a step: 1 '[degF]' is 255.9 'K', a degree of it 5/9 of a kelvin.
func inLessGranular(q, o Quantity) (granularity, bool) {
	one := decimal.NewFromInt(1)
	if q.unit == o.unit {
		return granularity{coarse: q, fine: o, converted: o.value, fineStep: one}, true
	}
	if q.unit == "" || o.unit == "" ||
		isCalendarUnit(q.unit) && isCalendarUnit(o.unit) {
		// The calendar's own units, and a quantity without a unit, which takes
		// the other's: no offset, so one of the one unit measures a step
		step, err := Quantity{value: one, unit: o.unit}.valueIn(q)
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
		converted, convertErr := ucum.Unscale(q.value, factor)
		step, stepErr := ucum.Unscale(one, factor)
		return granularity{coarse: o, fine: q, converted: converted, fineStep: step}, convertErr == nil && stepErr == nil
	}
	converted, convertErr := ucum.Scale(o.value, factor)
	step, stepErr := ucum.Scale(one, factor)
	return granularity{coarse: q, fine: o, converted: converted, fineStep: step}, convertErr == nil && stepErr == nil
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
		return granularity{coarse: q, fine: o, converted: o.value}, true
	}
	step, err := ucum.Step(convertibleUnit(o.unit), convertibleUnit(q.unit))
	if err != nil {
		return granularity{}, false
	}
	return inUnitOfStep(q, o, step)
}

// inUnitOfStep converts into the less granular unit, given how much of q's
// unit a step of o's unit is; on a tie, q's, the left one.
func inUnitOfStep(q, o Quantity, step decimal.Decimal) (granularity, bool) {
	if step.GreaterThan(decimal.NewFromInt(1)) {
		converted, err := q.valueIn(o)
		inverse := decimal.NewFromInt(1).DivRound(step, 34)
		return granularity{coarse: o, fine: q, converted: converted, fineStep: inverse}, err == nil
	}
	converted, err := o.valueIn(q)
	return granularity{coarse: q, fine: o, converted: converted, fineStep: step}, err == nil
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

// convertCalendar restates a calendar duration in another calendar unit,
// choosing the shortest conversion chain — which the specification requires:
// "If converting to/from years or months you shall use the shortest conversion
// chain possible".
func convertCalendar(value decimal.Decimal, from, to string) (decimal.Decimal, bool) {
	if from == to {
		return value, true
	}
	if !isCalendarUnit(from) || !isCalendarUnit(to) {
		return decimal.Decimal{}, false
	}

	// Year against month is the one pair that does not go through a duration
	if fromFactor, ok := yearsAndMonths[from]; ok {
		if toFactor, ok := yearsAndMonths[to]; ok {
			return value.Mul(decimal.NewFromInt(int64(fromFactor))).
				DivRound(decimal.NewFromInt(int64(toFactor)), DivisionPlaces), true
		}
	}

	return value.Mul(calendarUnitMilliseconds[from]).DivRound(calendarUnitMilliseconds[to], DivisionPlaces), true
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
	// Same unit, or a unitless operand: the value carries over untouched.
	if q.unit == target.unit || q.unit == "" || target.unit == "" {
		return q.value, nil
	}

	// Two calendar durations convert within the calendar
	if converted, ok := convertCalendar(q.value, q.unit, target.unit); ok {
		return converted, nil
	}

	converted, err := ucum.Convert(q.value, convertibleUnit(q.unit), convertibleUnit(target.unit))
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, target.unit, q.unit)
	}
	return converted, nil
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
	unit, lhs, rhs, err := q.inFinerUnit(other)
	if err != nil {
		return Quantity{}, err
	}
	sum := decimals.Computed(lhs.Add(rhs))
	return Quantity{value: sum, unit: q.acrossTimeSystems(other, unit, sum)}, nil
}

// Subtract subtracts two quantities.
// Units are handled as in [Quantity.Add].
func (q Quantity) Subtract(other Quantity) (Quantity, error) {
	unit, lhs, rhs, err := q.inFinerUnit(other)
	if err != nil {
		return Quantity{}, err
	}
	difference := decimals.Computed(lhs.Sub(rhs))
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
	step, err := Quantity{value: decimal.NewFromInt(1), unit: other.unit}.valueIn(q)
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
// 2 'cm' by 2 'm' is 400 'cm2', in the operands' own units, the finer prefix
// where an atom carries two.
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
	if isSpecialUnit(q.unit) || isSpecialUnit(other.unit) {
		return Quantity{}, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, q.unit, other.unit)
	}
	value, unit, err := ucum.Multiply(q.value, q.unit, other.value, other.unit)
	if err != nil {
		return Quantity{}, combineError(err, q.unit, other.unit)
	}
	return Quantity{value: value, unit: unit}, nil
}

// DivideQuantity divides two quantities, combining their units:
// 4 'g' by 2 'm' is 2 'g.m-1'.
func (q Quantity) DivideQuantity(other Quantity) (Quantity, error) {
	if other.value.IsZero() {
		return Quantity{}, ErrDivideByZero
	}
	// Divided by the default unit '1', a quantity is divided by a number
	if other.unit == DefaultQuantityUnit {
		return q.Divide(other.value)
	}
	if isSpecialUnit(q.unit) || isSpecialUnit(other.unit) {
		return Quantity{}, fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, q.unit, other.unit)
	}
	value, unit, err := ucum.Divide(q.value, q.unit, other.value, other.unit)
	if err != nil {
		return Quantity{}, combineError(err, q.unit, other.unit)
	}
	return Quantity{value: value, unit: unit}, nil
}

// combineError reports why two quantities did not combine: a result with no
// finite value overflows; anything else is units that do not combine.
func combineError(err error, left, right string) error {
	if errors.Is(err, ucum.ErrNotFinite) {
		return ErrDecimalRange
	}
	return fmt.Errorf("%w: %s and %s", ErrIncompatibleUnits, left, right)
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

// unitStep es lo que vale una unidad en otra: 1 'g' en 'mg' es 1000.
func unitStep(from, to string) (decimal.Decimal, error) {
	return Quantity{value: decimal.NewFromInt(1), unit: from}.valueIn(Quantity{unit: to})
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

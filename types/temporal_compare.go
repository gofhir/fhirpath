package types

import (
	"errors"
	"time"
)

// ErrPrecisionMismatch reports that two temporal values agree on every precision
// they have in common, but one is specified more precisely than the other, so
// the outcome cannot be determined.
//
// The FHIRPath specification requires the operation to yield empty in this case:
// "If one value is specified to a different level of precision than the other,
// the result is empty ({ }) to indicate that the result of the comparison is
// unknown." Callers translate this sentinel into an empty collection.
//
// Order matters: the comparison walks precisions from the most significant down
// and stops at the first difference, so this is only reached when everything
// shared matches. now() > today() is empty, while now() > @1974-12-25 is true,
// decided at the year.
var ErrPrecisionMismatch = errors.New("temporal values are specified to different precisions")

// ErrOffsetMismatch reports that one of two temporal values carries a timezone
// offset and the other does not, so there is nothing to convert the bare value
// into and the outcome cannot be determined.
//
// The specification leaves this to the implementation: "For DateTime values
// that do not have a timezone offsets, whether or not to provide a default
// timezone offset is a policy decision", and "To support comparison of DateTime
// values, either both values have no timezone offset specified, or both values
// are converted to a common timezone offset." This engine provides no default,
// which is the reading the specification calls the simplest case, so the
// comparison has no answer rather than a wrong one — @2012-04-15T15:00:00Z and
// @2012-04-15T10:00:00 are the same instant at UTC-5 and different ones
// anywhere else.
//
// It is its own sentinel rather than ErrPrecisionMismatch because the two say
// different things about the values: this one is reached when the precisions
// agree exactly, and reporting it as a precision mismatch sent anyone reading
// the message looking in the wrong place.
var ErrOffsetMismatch = errors.New("one temporal value specifies a timezone offset and the other does not")

// ErrSpansOverlap reported that two temporal values written at different
// offsets named spans of time that overlap without being the same.
//
// Deprecated: no comparison returns it. Spans that overlap at one precision
// are ordered by their starts, or reported as ErrOffsetMismatch where coarser
// than the hour; at two precisions the finer value is read at the coarser
// one's offset. See compareTemporal. It is kept so that code naming it still compiles.
var ErrSpansOverlap = errors.New("temporal values at different offsets name overlapping spans of time")

// IsUnknownTemporalComparison reports whether err means a comparison of two
// temporal values has no answer, rather than that it went wrong. The
// specification expresses both as an empty result, so callers translate them
// alike; asking through this predicate is what keeps a new one from being
// handled in one place and forgotten in another.
func IsUnknownTemporalComparison(err error) bool {
	return errors.Is(err, ErrPrecisionMismatch) || errors.Is(err, ErrOffsetMismatch) || errors.Is(err, ErrSpansOverlap)
}

var errNotTemporal = errors.New("value is not a temporal that can be compared")

// temporalUnit identifies how precisely a temporal value is specified, on a
// single scale shared by Date, DateTime and Time so the three compare against
// one another.
type temporalUnit int

const (
	unitYear temporalUnit = iota
	unitMonth
	unitDay
	unitHour
	unitMinute
	// unitSecond covers milliseconds too: the specification treats seconds and
	// milliseconds as a single precision compared as a decimal, so
	// @T10:30:00 = @T10:30:00.0 is true rather than unknown.
	unitSecond

	unitCount = int(unitSecond) + 1
)

// temporalValue is a temporal broken into its calendar components, which is how
// the specification compares them — not as instants. Comparing instants would
// answer a different question: @1974-12-25 and @1974-12-25T12:34:00-10:00 fall on
// the same calendar day, and their order is unknown, but as instants they differ.
type temporalValue struct {
	parts [unitCount]int
	unit  temporalUnit

	// Set when the value carries an explicit offset, which lets two values that
	// both have one be compared on the same footing.
	hasOffset bool
	offset    int // minutes east of UTC

	// A DateTime held past a leap second keeps the components it was written
	// with, 23:59:60 of its day, which a comparison at a coarser precision
	// reads: the second falls within its day and its minute.
	leap    bool
	written [unitCount]int
}

// compareTemporal orders two temporal values component by component, from the
// most significant down, stopping at the first difference.
//
// Returns ErrPrecisionMismatch when every shared component matches but the
// values are specified to different precisions.
func compareTemporal(left, right temporalValue) (int, error) {
	// A value coarser than the hour has an offset only when a caller supplied a
	// default, which CQL does at every precision; FHIRPath cannot write one, so
	// no FHIRPath expression reaches this and the rules below it stay as they
	// were. The value names a span, not an instant, and the comparison is the
	// one CQL gives: unknown wherever the span does not settle it.
	var (
		order   int
		settled bool
		err     error
	)
	if left, right, order, settled, err = compareCoarsePlaced(left, right); settled {
		return order, err
	}

	// "Both values are converted to a common timezone offset. The timezone offset
	// to use is an implementation decision." A la misma precisión, dos husos
	// distintos se comparan como los instantes en que empiezan, igual que
	// fhirpath.js y el validador HL7: @2020-01-01T10+05:30 > @2020-01-01T04Z.
	// A distinta precisión, el más preciso se lleva al huso del otro y se
	// recorren juntos: 04:45Z es 10:15 a +05:30, dentro de la hora
	// @2020-01-01T10+05:30, así que no hay respuesta.
	if left.hasOffset && right.hasOffset && left.offset != right.offset {
		switch {
		case left.unit == right.unit:
			return left.start().Compare(right.start()), nil
		case left.unit < right.unit:
			right = right.at(left.offset)
		default:
			left = left.at(right.offset)
		}
	}

	// "To support comparison of DateTime values, either both values have no
	// timezone offset specified, or both values are converted to a common
	// timezone offset."
	//
	// Neither holds when one side carries an offset and the other does not:
	// there is nothing to convert the bare value into. See ErrOffsetMismatch,
	// which is what this reports — the precisions may well agree, and often do.
	if left.hasOffset != right.hasOffset && left.unit >= unitHour && right.unit >= unitHour {
		return 0, ErrOffsetMismatch
	}

	shared := left.unit
	if right.unit < shared {
		shared = right.unit
	}

	leftParts, rightParts := left.partsAt(shared), right.partsAt(shared)
	for unit := unitYear; unit <= shared; unit++ {
		switch {
		case leftParts[unit] < rightParts[unit]:
			return -1, nil
		case leftParts[unit] > rightParts[unit]:
			return 1, nil
		}
	}

	// Equal as far as both are specified
	if left.unit != right.unit {
		return 0, ErrPrecisionMismatch
	}
	return 0, nil
}

// compareCoarsePlaced handles two values of which one is coarser than the hour
// and has an offset, and leaves any other pair as it is. It reports settled
// when it has the answer; otherwise it returns the values to compare component
// by component, the finer one re-expressed at the coarser one's offset.
func compareCoarsePlaced(left, right temporalValue) (l, r temporalValue, order int, settled bool, err error) {
	if (!left.hasOffset || left.unit >= unitHour) && (!right.hasOffset || right.unit >= unitHour) {
		return left, right, 0, false, nil
	}

	// A value with no offset has nothing to be placed against: this is the one
	// rule that keeps a bare day from equalling two placed days that differ
	// from each other, which would make equality intransitive. Hour and finer
	// values reach the same answer below for the same reason.
	if left.hasOffset != right.hasOffset {
		return left, right, 0, true, ErrOffsetMismatch
	}
	if left.offset == right.offset {
		return left, right, 0, false, nil
	}

	// The same coarse unit at two offsets: each names a span from its start to
	// the start of the next unit at its own offset. One that ends before the
	// other starts orders them; overlapping spans are neither the same nor
	// apart. It is reported as an offset mismatch, since the units agree and
	// the offsets are what leave the order open.
	if left.unit == right.unit {
		leftStart, rightStart := left.start(), right.start()
		switch {
		case !left.spanEnd().After(rightStart):
			return left, right, -1, true, nil
		case !right.spanEnd().After(leftStart):
			return left, right, 1, true, nil
		}
		return left, right, 0, true, ErrOffsetMismatch
	}

	// Different units: the finer value is re-expressed at the coarser one's
	// offset, and the two are compared precision by precision up to the coarser
	// unit, as the CQL references do. @2012-01-01T at -03:00 is the day
	// 2012-01-01 there, and 05:00Z, which is 02:00 there, falls within it.
	if left.unit < right.unit {
		return left, right.at(left.offset), 0, false, nil
	}
	return left.at(right.offset), right, 0, false, nil
}

// at re-expresses the value's start instant at another offset. A value held
// past a leap second is converted as the second before it, the one it was
// written as, so that it stays in the minute, day and year it was written in:
// 2016-12-31T23:59:60-03:00 is held as 2017-01-01T00:00:00-03:00, and
// converting that would move it a year.
func (v temporalValue) at(offset int) temporalValue {
	instant := v.start()
	if v.leap {
		instant = instant.Add(-time.Second)
	}
	instant = instant.In(time.FixedZone("", offset*60))

	converted := v
	converted.parts = partsOf(instant)
	converted.offset = offset
	// The written components belonged to the old offset and the leap is spent.
	converted.leap = false
	converted.written = [unitCount]int{}
	return converted
}

// spanEnd returns where the span a value coarser than the hour names ends: the
// start of the next year, month or day at its offset.
func (v temporalValue) spanEnd() time.Time {
	start := v.start()
	switch v.unit {
	case unitYear:
		return start.AddDate(1, 0, 0)
	case unitMonth:
		return start.AddDate(0, 1, 0)
	}
	return start.AddDate(0, 0, 1)
}

// partsAt returns the components a comparison to the given precision reads:
// a value held past a leap second is read as written, within its day and its
// minute, unless the comparison reaches its second.
func (v temporalValue) partsAt(precision temporalUnit) [unitCount]int {
	if v.leap && precision < unitSecond {
		return v.written
	}
	return v.parts
}

// start returns the instant a value names the start of, at its offset.
func (v temporalValue) start() time.Time {
	return time.Date(
		v.parts[unitYear], time.Month(v.parts[unitMonth]), v.parts[unitDay],
		v.parts[unitHour], v.parts[unitMinute], v.parts[unitSecond]/1000,
		(v.parts[unitSecond]%1000)*1e6,
		time.FixedZone("", v.offset*60),
	)
}

// inUTC re-expresses the value's components at UTC, so that difference() and
// duration() count between two values written against different offsets on
// the same footing.
func (v temporalValue) inUTC() temporalValue {
	instant := v.start().UTC()

	shifted := v
	shifted.parts = partsOf(instant)
	shifted.offset = 0
	return shifted
}

// partsOf breaks an instant into the component layout used for comparison.
func partsOf(t time.Time) [unitCount]int {
	var parts [unitCount]int
	parts[unitYear] = t.Year()
	parts[unitMonth] = int(t.Month())
	parts[unitDay] = t.Day()
	parts[unitHour] = t.Hour()
	parts[unitMinute] = t.Minute()
	parts[unitSecond] = t.Second()*1000 + t.Nanosecond()/1e6
	return parts
}

// temporalValue converts a Date for comparison. Absent components take their
// lowest value; comparison never reads past the date's own precision.
func (d Date) temporalValue() temporalValue {
	month, day := d.month, d.day
	if month == 0 {
		month = 1
	}
	if day == 0 {
		day = 1
	}

	unit := unitDay
	switch d.precision {
	case YearPrecision:
		unit = unitYear
	case MonthPrecision:
		unit = unitMonth
	}

	v := temporalValue{unit: unit}
	v.parts[unitYear] = d.year
	v.parts[unitMonth] = month
	v.parts[unitDay] = day
	return v
}

// temporalValue converts a DateTime for comparison, keeping its offset.
func (dt DateTime) temporalValue() temporalValue {
	unit := unitSecond
	switch dt.precision {
	case DTYearPrecision:
		unit = unitYear
	case DTMonthPrecision:
		unit = unitMonth
	case DTDayPrecision:
		unit = unitDay
	case DTHourPrecision:
		unit = unitHour
	case DTMinutePrecision:
		unit = unitMinute
	}

	month, day := dt.month, dt.day
	if month == 0 {
		month = 1
	}
	if day == 0 {
		day = 1
	}

	// The offset a caller supplied for a value that states none counts here,
	// which is what lets ordering and duration agree once one is given.
	offset, hasOffset := dt.EffectiveOffset()
	v := temporalValue{unit: unit, hasOffset: hasOffset, offset: offset}
	v.parts[unitYear] = dt.year
	v.parts[unitMonth] = month
	v.parts[unitDay] = day
	v.parts[unitHour] = dt.hour
	v.parts[unitMinute] = dt.minute
	// Seconds and milliseconds form one precision, held as thousandths
	v.parts[unitSecond] = dt.second*1000 + dt.millis
	if dt.leap {
		w := dt.written()
		v.leap = true
		v.written = [unitCount]int{w.year, w.month, w.day, w.hour, w.minute, w.second*1000 + w.millis}
	}
	return v
}

// temporalValue converts a Time for comparison. A time carries no date, so all
// of them share one and only the clock takes part.
func (t Time) temporalValue() temporalValue {
	unit := unitSecond
	switch t.precision {
	case HourPrecision:
		unit = unitHour
	case MinutePrecision:
		unit = unitMinute
	}

	v := temporalValue{unit: unit}
	v.parts[unitYear], v.parts[unitMonth], v.parts[unitDay] = 2000, 1, 1
	v.parts[unitHour] = t.hour
	v.parts[unitMinute] = t.minute
	v.parts[unitSecond] = t.second*1000 + t.millis
	return v
}

// compareTemporalValues orders any two temporal values, which also covers a Date
// against a DateTime: the specification makes Date implicitly convertible to
// DateTime, and the shared-precision rule then either decides or reports that it
// cannot.
func compareTemporalValues(left, right Value) (int, error) {
	leftValue, ok := asTemporalValue(left)
	if !ok {
		return 0, errNotTemporal
	}
	rightValue, ok := asTemporalValue(right)
	if !ok {
		return 0, errNotTemporal
	}

	// A Time has no date, so it cannot be ordered against a Date or DateTime
	if isTimeValue(left) != isTimeValue(right) {
		return 0, errNotTemporal
	}

	return compareTemporal(leftValue, rightValue)
}

func asTemporalValue(v Value) (temporalValue, bool) {
	switch t := v.(type) {
	case Date:
		return t.temporalValue(), true
	case DateTime:
		return t.temporalValue(), true
	case Time:
		return t.temporalValue(), true
	}
	return temporalValue{}, false
}

func isTimeValue(v Value) bool {
	_, ok := v.(Time)
	return ok
}

// EqualTemporal reports whether two temporal values are equal, under the same
// precision rule as ordering: the comparison proceeds precision by precision and
// stops at the first difference, so equality is unknown — and the operator
// yields empty — only when the values match on everything they share while one
// is specified more precisely.
//
//	@2012-01 = @2012           // empty, different precision
//	@2012-01 = @2012-02        // false, decided at the month
//	@T10:30:00 = @T10:30:00.0  // true, seconds and milliseconds are one precision
//
// Returns ErrPrecisionMismatch for the unknown case, and an error when the
// values are not comparable temporals at all.
func EqualTemporal(left, right Value) (bool, error) {
	cmp, err := compareTemporalValues(left, right)
	if err != nil {
		return false, err
	}
	return cmp == 0, nil
}

// equalTemporal is EqualTemporal, an answer it has none for being false: what
// the temporals' Equal falls back to past their own fast paths.
func equalTemporal(left, right Value) bool {
	equal, err := EqualTemporal(left, right)
	return err == nil && equal
}

// ErrInvalidTemporal reports a date off the calendar, February 30 or month 13,
// a time off the clock, hour 25, or an offset no timezone has. FHIRPath's
// Date runs from @0001-01-01 to @9999-12-31 and its Time from @T00:00:00.000
// to @T23:59:59.999; reading such a value as written and comparing it
// normalized, as time.Date does, made equality intransitive.
var ErrInvalidTemporal = errors.New("not a date or time on the calendar and the clock")

// validCalendar reports a year, month and day that name a day of the
// proleptic Gregorian calendar, years 1 to 9999.
func validCalendar(year, month, day int) error {
	if year < 1 || year > 9999 || month < 1 || month > 12 || day < 1 ||
		day > daysIn(year, month) {
		return ErrInvalidTemporal
	}
	return nil
}

// daysIn returns the number of days in a month.
func daysIn(year, month int) int {
	switch month {
	case 2:
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// validClock reports an hour, minute and second on the clock, a leap second,
// 60, among them: FHIR's dateTime, instant and time allow it, and fhirpath.js
// and the HL7 validator read it. A DateTime holds it as the second after it;
// a Time as written, after 23:59:59 and before nothing that day.
func validClock(hour, minute, second int) error {
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 || second < 0 || second > 60 {
		return ErrInvalidTemporal
	}
	return nil
}

// IsTemporal reports whether a value is a Date, DateTime or Time.
func IsTemporal(v Value) bool {
	switch v.(type) {
	case Date, DateTime, Time:
		return true
	}
	return false
}

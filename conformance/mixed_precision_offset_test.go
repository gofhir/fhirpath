package conformance

import (
	"fmt"
	"strings"
	"testing"
)

// Plan 047 (FP-19). Los valores esperados salen del texto y del plan, escritos a
// mano: a distinta precisión y distinto huso, el valor más preciso se lleva al
// huso del menos preciso y se comparan precisión por precisión.

const (
	citeMpEquals  = `FHIRPath equals: "If one input has a value for the precision and the other does not, the comparison stops and the result is empty"; plan 047 D1`
	citeMpCompare = `FHIRPath comparison: "If one value is specified to a different level of precision than the other, the result is empty"; plan 047 D1`
	citeMpEquiv   = `FHIRPath equivalence: "if the input values have different levels of precision, the result is false"; plan 047 D3`
	citeMpLeap    = `plan 047 D4: a leap second stays in the minute it was written in, as at one offset`
	citeMpKnown   = `known behavior, FP-20: a leap second equals the second after it; plan 047 D4`
)

// mpPair son las preguntas de un par en los dos sentidos. order es el signo de a
// contra b, y 0 que el par no tiene respuesta: a distinta precisión nada es
// igual.
func mpPair(a, b string, order int) []luCase {
	cs := make([]luCase, 0, 16)
	for _, dir := range []struct {
		x, y  string
		order int
	}{{a, b, order}, {b, a, -order}} {
		answer := func(v bool) string {
			if dir.order == 0 {
				return "[]"
			}
			return boolWant(v)
		}
		add := func(op, want, note string) {
			cs = append(cs, luCase{expr: fmt.Sprintf("%s %s %s", dir.x, op, dir.y), want: want, note: note})
		}
		add("=", answer(false), citeMpEquals)
		add("!=", answer(true), citeMpEquals)
		add("<", answer(dir.order < 0), citeMpCompare)
		add("<=", answer(dir.order < 0), citeMpCompare)
		add(">", answer(dir.order > 0), citeMpCompare)
		add(">=", answer(dir.order > 0), citeMpCompare)
		add("~", "[false]", citeMpEquiv)
		add("!~", "[true]", citeMpEquiv)
	}
	return cs
}

type mpRow struct {
	a, b  string
	order int
}

func runMpRows(t *testing.T, rows []mpRow) {
	t.Helper()
	cs := make([]luCase, 0, 16*len(rows))
	for _, r := range rows {
		cs = append(cs, mpPair(r.a, r.b, r.order)...)
	}
	runLuCases(t, luObsFixture, cs)
}

// La tabla del plan §1.
func TestMixedPrecisionOffsetsTable(t *testing.T) {
	runMpRows(t, []mpRow{
		{"@2020-01-01T10+02:00", "@2020-01-01T08:59:59Z", 0},
		{"@2020-01-01T10+05:30", "@2020-01-01T04:45Z", 0},
		{"@2020-01-01T10+05:30", "@2020-01-01T04:29Z", 1},
		{"@2020-01-01T10+05:30", "@2020-01-01T05:15Z", 0},
		{"@2020-01-01T10+05:30", "@2020-01-01T05:30Z", -1},
	})
}

// El primer y el último instante de la hora y del minuto, y los de fuera.
func TestMixedPrecisionOffsetsEdges(t *testing.T) {
	runMpRows(t, []mpRow{
		{"@2020-01-01T10+05:30", "@2020-01-01T04:30Z", 0},
		{"@2020-01-01T10+05:30", "@2020-01-01T05:29Z", 0},
		{"@2020-01-01T10+02:00", "@2020-01-01T07:59Z", 1},
		{"@2020-01-01T10+02:00", "@2020-01-01T08:00Z", 0},
		{"@2020-01-01T10+02:00", "@2020-01-01T08:59Z", 0},
		{"@2020-01-01T10+02:00", "@2020-01-01T09:00Z", -1},
		// Minuto contra segundo
		{"@2020-01-01T10:30+05:30", "@2020-01-01T04:59:59.999Z", 1},
		{"@2020-01-01T10:30+05:30", "@2020-01-01T05:00:00Z", 0},
		{"@2020-01-01T10:30+05:30", "@2020-01-01T05:00:59.999Z", 0},
		{"@2020-01-01T10:30+05:30", "@2020-01-01T05:01:00Z", -1},
	})
}

// La conversión cruza el día, el mes y el año; +14:00 contra -14:00, con
// lecturas locales a más de 24 horas; y los años 0001 y 9999.
func TestMixedPrecisionOffsetsAcrossDates(t *testing.T) {
	runMpRows(t, []mpRow{
		{"@2020-01-02T00+02:00", "@2020-01-01T21:59Z", 1},
		{"@2020-01-02T00+02:00", "@2020-01-01T22:30Z", 0},
		{"@2020-02-01T00+02:00", "@2020-01-31T21:59Z", 1},
		{"@2020-02-01T00+02:00", "@2020-01-31T22:30Z", 0},
		{"@2020-01-01T00+02:00", "@2019-12-31T21:59Z", 1},
		{"@2020-01-01T00+02:00", "@2019-12-31T22:30Z", 0},
		{"@2019-12-31T23-02:00", "@2020-01-01T01:30Z", 0},
		{"@2019-12-31T23-02:00", "@2020-01-01T02:00Z", -1},

		{"@2020-01-02T04+14:00", "@2019-12-31T23:59-14:00", 1},
		{"@2020-01-02T04+14:00", "@2020-01-01T00:00-14:00", 0},
		{"@2020-01-02T04+14:00", "@2020-01-01T00:59-14:00", 0},
		{"@2020-01-02T04+14:00", "@2020-01-01T01:00-14:00", -1},
		{"@2020-01-01T00-14:00", "@2020-01-02T04:30+14:00", 0},
		{"@2020-01-01T00-14:00", "@2020-01-02T05:00+14:00", -1},

		{"@0001-01-01T00+13:00", "@0001-01-01T01:30+14:00", 0},
		{"@0001-01-01T00+14:00", "@0001-01-01T00:30+13:00", -1},
		{"@0001-01-01T00-14:00", "@0001-01-01T00:00+14:00", 1},
		{"@9999-12-31T23-13:00", "@9999-12-31T22:30-14:00", 0},
		{"@9999-12-31T23-14:00", "@9999-12-31T23:30-13:00", 1},
		{"@9999-12-31T23+14:00", "@9999-12-31T23:30-14:00", -1},
	})
}

// Un año sin mes ni día se lee como el 1 de enero: la garantía de D1 pide una
// fecha completa.
func TestMixedPrecisionOffsetsOfATimeWithoutMonthOrDay(t *testing.T) {
	// El texto se detiene en la primera precisión que falta, aquí el mes: leerlo
	// como enero es de este motor, y el plan 047 lo deja como estaba
	const note = "this engine's reading, not the text's: a missing month and day are January 1; plan 047 D1"
	var cs []luCase
	for _, r := range []mpRow{
		{"@2020T10+02:00", "@2020-01-01T07:59Z", 1},
		{"@2020T10+02:00", "@2020-01-01T08:30Z", 0},
		{"@2020T10+02:00", "@2020-06-15T08:30Z", -1},
	} {
		for _, c := range mpPair(r.a, r.b, r.order) {
			c.note = note
			cs = append(cs, c)
		}
	}
	runLuCases(t, luObsFixture, cs)
}

// D2 y lo que no cambia.
func TestMixedPrecisionOffsetsUnchanged(t *testing.T) {
	const (
		hour   = "@2020-01-01T10+05:30"
		finer  = "@2020-01-01T05:15Z"
		noteD2 = "plan 047 D2: at one precision two offsets compare as start instants"
		note   = "plan 047 §2, Reach: unchanged"
	)
	runLuCases(t, luObsFixture, []luCase{
		{expr: hour + " = @2020-01-01T11+06:30", want: "[true]", note: noteD2},
		{expr: hour + " > @2020-01-01T04Z", want: "[true]", note: noteD2},
		{expr: hour + " < @2020-01-01T05Z", want: "[true]", note: noteD2},

		{expr: hour + " ~ " + finer, want: "[false]", note: citeMpEquiv},
		{expr: hour + " in " + finer, want: "[false]", note: note},
		{expr: finer + " contains " + hour, want: "[false]", note: note},
		{expr: "(" + hour + " | " + finer + ").count()", want: "[2]", note: note},
		{expr: hour + ".combine(" + finer + ").distinct().count()", want: "[2]", note: note},
		{expr: "(" + hour + ").difference(" + finer + ", 'hour')", want: "[1]", note: note},
		{expr: "(" + hour + ").duration(" + finer + ", 'hour')", want: "[0]", note: note},
	})
}

// Sobre 32 ítems distinct() usa el índice de igualdad: el alias a una misma
// precisión y otro huso se quita, el valor más preciso dentro de la hora queda.
func TestMixedPrecisionOffsetsDistinctOverTheIndex(t *testing.T) {
	items := "@2020-01-01T10+02:00"
	for i := 0; i < 35; i++ {
		items += fmt.Sprintf(".combine(@2019-03-01T00:%02dZ)", i)
	}
	items += ".combine(@2020-01-01T11+03:00).combine(@2020-01-01T08:30Z)"
	runLuCases(t, luObsFixture, []luCase{
		{expr: items + ".count()", want: "[38]", note: "plan 047 test 3"},
		{expr: items + ".distinct().count()", want: "[37]", note: "plan 047 test 3"},
		{expr: items + ".distinct().first()", want: "[2020-01-01T10+02:00]", note: "the first of the two aliases stays"},
		{expr: items + ".distinct().last()", want: "[2020-01-01T08:30Z]", note: "the finer value stays"},
	})
}

// min(), max(), sort(), = entre colecciones y where() sobre un par sin orden.
func TestMixedPrecisionOffsetsAggregates(t *testing.T) {
	const (
		hour  = "@2020-01-01T10+02:00"
		finer = "@2020-01-01T08:59:59Z"
		later = "@2020-01-01T09:00:00Z"
		note  = "plan 047 §2, Reach"
	)
	cs := make([]luCase, 0, 11)
	for _, p := range [][2]string{{hour, finer}, {finer, hour}} {
		both := p[0] + ".combine(" + p[1] + ")"
		cs = append(cs,
			luCase{expr: both + ".min()", want: "[]", note: citeMpCompare},
			luCase{expr: both + ".max()", want: "[]", note: citeMpCompare},
			luCase{expr: both + ".sort()", err: true, note: "as at one offset; " + citeMpCompare},
		)
	}
	three := hour + ".combine(" + finer + ").combine(" + later + ")"
	cs = append(cs,
		luCase{expr: three + ".min()", want: "[]", note: note},
		luCase{expr: three + ".max()", want: "[2020-01-01T09:00:00Z]", note: note},
		luCase{expr: "(" + hour + " | @2019-01-01T00Z) = (" + finer + " | @2019-01-01T00Z)", want: "[]", note: citeMpEquals},
		luCase{expr: "(" + finer + ").where($this > " + hour + ").count()", want: "[0]", note: "plan 047 §2, Migration"},
	)
	runLuCases(t, luObsFixture, cs)
}

// Un valor calculado llega a la regla: lowBoundary(10) es una hora.
func TestMixedPrecisionOffsetsOfALowBoundary(t *testing.T) {
	const (
		obs = `{"resourceType":"Observation","status":"final","code":{"text":"c"},` +
			`"effectiveDateTime":"2020-01-01T10:01:00+05:30","issued":"2020-01-01T05:15:00Z"}`
		low = "Observation.effective.lowBoundary(10)"
	)
	runLuCases(t, obs, []luCase{
		{expr: low + ".toString()", want: "[2020-01-01T10+05:30]", note: "the boundary is an hour, so the empties below are of the comparison"},
		{expr: low + " < Observation.issued", want: "[]", note: citeMpCompare},
		{expr: low + " > Observation.issued", want: "[]", note: citeMpCompare},
		{expr: low + " = Observation.issued", want: "[]", note: citeMpEquals},
		{expr: "Observation.effective < Observation.issued", want: "[true]", note: "05:15Z is 10:45 at +05:30, after 10:01"},
	})
}

// D4: el segundo intercalar, entero y con fracción, en los dos sentidos.
func TestMixedPrecisionOffsetsLeapSecond(t *testing.T) {
	cs := make([]luCase, 0, 72)
	for _, leap := range []string{"@2017-01-01T02:59:60Z", "@2017-01-01T02:59:60.500Z"} {
		cs = append(cs, mpPair("@2016-12-31T23:59-03:00", leap, 0)...)
		cs = append(cs, mpPair("@2017-01-01T00:00-03:00", leap, 1)...)
		// A una precisión el segundo intercalar es el segundo siguiente (FP-20)
		cs = append(cs,
			luCase{expr: "@2017-01-01T00:00-03:00.lowBoundary() > " + leap, want: "[false]", note: citeMpKnown},
			luCase{expr: leap + " < @2017-01-01T00:00-03:00.lowBoundary()", want: "[false]", note: citeMpKnown},
		)
	}
	for _, leap := range []string{"@2016-12-31T23:59:60Z", "@2016-12-31T23:59:60.500Z"} {
		cs = append(cs,
			luCase{expr: "@2017-01-01T00:00Z > " + leap, want: "[true]", note: citeMpLeap},
			luCase{expr: "@2017-01-01T00:00Z.lowBoundary() > " + leap, want: "[false]", note: citeMpKnown},
		)
	}
	runLuCases(t, luObsFixture, cs)
}

// Pérdida conocida (FP-20): | se queda con el primero de dos ítems iguales, y
// min() y sort() dependen de cuál. Con combine() llegan los tres.
func TestKnownLossAggregatesOverALeapSecondDependOnTheOrder(t *testing.T) {
	const (
		minute = "@2016-12-31T23:59-03:00"
		leap   = "@2017-01-01T02:59:60Z"
		next   = "@2017-01-01T03:00:00Z"
	)
	cs := make([]luCase, 0, 36)
	for _, p := range [][]string{
		{minute, leap, next}, {minute, next, leap}, {leap, minute, next},
		{leap, next, minute}, {next, minute, leap}, {next, leap, minute},
	} {
		union := "(" + strings.Join(p, " | ") + ")"
		// El que aparece primero de los dos iguales es el que queda
		list := strings.Join(p, " ")
		if strings.Index(list, leap) < strings.Index(list, next) {
			cs = append(cs,
				luCase{expr: union + ".min()", want: "[]", note: citeMpKnown},
				luCase{expr: union + ".max()", want: "[]", note: citeMpKnown},
				luCase{expr: union + ".sort()", err: true, note: citeMpKnown},
			)
		} else {
			cs = append(cs,
				luCase{expr: union + ".min()", want: "[2016-12-31T23:59-03:00]", note: citeMpKnown},
				luCase{expr: union + ".max()", want: "[2017-01-01T03:00:00Z]", note: citeMpKnown},
				luCase{expr: union + ".sort()", want: "[2016-12-31T23:59-03:00, 2017-01-01T03:00:00Z]", note: citeMpKnown},
			)
		}
		combined := p[0] + ".combine(" + p[1] + ").combine(" + p[2] + ")"
		cs = append(cs,
			luCase{expr: combined + ".min()", want: "[]", note: citeMpKnown},
			luCase{expr: combined + ".max()", want: "[2017-01-01T03:00:00Z]", note: citeMpKnown},
			luCase{expr: combined + ".sort()", err: true, note: citeMpKnown},
		)
	}
	runLuCases(t, luObsFixture, cs)
}

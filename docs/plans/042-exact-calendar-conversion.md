# 042 — Convert calendar durations as exactly as UCUM units (FP-42)

## 1. Problem and prior review

`convertCalendar` (`types/quantity.go:666`) restates a calendar duration in
another calendar unit by multiplying by the source's length in milliseconds and
dividing by the target's with `DivRound(…, DivisionPlaces)`: 16 places. A
conversion from a longer unit to a shorter one is a multiplication by a whole
ratio (a minute is 60 seconds), yet the division by the target's milliseconds
rounds it: `0.000000000000000001 minute` in seconds becomes `1e-16`, not
`6e-17`. Its callers are `ConvertTo` (`toQuantity()`), `valueIn` (`+`, `-`,
comparison, `sum()`, `avg()`, plan 041's `SumQuantities`).

The UCUM path converts the same durations differently: `ucum.Convert`
(`internal/ucum`) works on `big.Rat` and expands a repeating fraction to 34
places (`exactDigits`, `fromRat`, rounded half away from zero, trailing zeros
dropped). So `0.000000000000000001 'min'` in `'s'` is exact while
`0.000000000000000001 minute` in `second` is not.
Measured on main: `(1 's').toQuantity('min')` is
`0.0166666666666666666666666666666667 'min'`, `(1 second).toQuantity('minute')`
`0.0166666666666667 minute`; `(0.000000000000000001 'min').toQuantity('s')` is
`0.00000000000000006 's'`, `(0.000000000000000001 minute).toQuantity('second')`
`0.0000000000000001 second`.

Measured on main (34f4212), probe battery `probe042` (14 rows, R5, three
engines, 39 s; scratchpad):

| Expression | here | fhirpath.js | Java |
|---|---|---|---|
| `(0.000000000000000001 minute + 1 second)` | `1.0000000000000001 second` | `1 second` | error |
| `(0.000000000000000001 hour + 1 second)` | `1.0000000000000036 second` | same | error |
| `(0.0000000000000000001 day + 1 millisecond)` | `1.00000000000864 millisecond` | same | error |
| `(1 second + 1 minute)`, `(1.5 minute + 1 second)` | `61 second`, `91 second` | same | error |
| `(1 year + 1 month)`, `(1 week + 1 day)` | `13 month`, `8 day` | same | error |
| `(0.000000000000000001 minute = 0.00000000000000006 second)` | `true` | `true` | `true` |
| `(1 second ~ 0.0166666666666667 minute)` | `true` | `true` | `true` |

Only conversions whose exact value needs more than 16 places differ. `=` and
ordering between calendar durations compare exactly (`compareExact`
cross-multiplies the unit lengths), so the `=` row is exact.
The validator refuses calendar arithmetic outright; fhirpath.js computes in
doubles (`1 second`, JS-16).

**Specification.** 3.0.0 asks implementations to "use fixed-precision decimal
formats to ensure that decimal values are accurately represented" (Decimal)
and fixes calendar conversions by chain ("If converting to/from years or months
you shall use the shortest conversion chain possible"), not by places. The
text is silent on the places of a converted value; a conversion that the
engine performs exactly through one unit system and rounds through the other
for the same duration is the engine's own inconsistency, not a reading of the
text.

**gofhir/server (frozen):** converts durations through floats for its search
indexes; nothing to take.

## 2. Plan

### Decisions

- **D1 (exact when it terminates).** Both conversion paths, calendar
  (`convertCalendar`) and UCUM (`ucum.Convert`, `Scale`, `Unscale` through
  `fromRat`), give the exact value when it terminates within `DecimalDigits`
  places, at its natural scale (trailing zeros dropped, 041 H4). 3.0.0
  (Conversion, toQuantity): "There is no expectation to perform rounding on the
  result of applying the UCUM conversion factor ... Applying rounding too early
  can result in un-intended inaccuracies". So `1e-36 minute` and `1e-36 'min'`
  in seconds are both `6e-35` (today `0` and `1e-34`).
- **D2 (a repeating conversion).** Expanded to 34 places, rounded half away
  from zero, in both paths: UCUM's places today, which the calendar path
  adopts. A policy: the text is silent on places and asks for no early
  rounding, so the path with more places is kept. One function serves both
  (`decimals.FromRat`, moved from `internal/ucum`). `(1 second)
  .toQuantity('minute')` → `0.0166666666666666666666666666666667 minute`
  (today 16 places), the same text as `(1 's').toQuantity('min')`.
- **D3 (equivalence rounds once).** `~` between Quantities in different units
  rounds the exact converted value once, never a value already rounded by the
  conversion; the precision it rounds to is the one the engine already
  defines (CONFORMANCE.md, "`~` between two quantities": a converted value
  keeps the precision it was written with in its own unit, `finePlaces`), not
  redefined here: `29.999999999999999999 seconds ~
  1 minute` is false in both orders (today true; `'s'` and `'min'` already
  false), and so past 34 places. `=` and ordering already compare exactly
  (`compareExact`).
- **D4 (unchanged).** The chains (12 months a year, a year 365 days, a month
  30 days as the texts state, the year–month pair by `× 12`/`÷ 12`), the
  crossing to UCUM, the granularity step's 34-place inverse (`inUnitOfStep`),
  the timezone hours in `funcs/temporal_components.go` (a 16-place division,
  `+00:20` is `0.3333333333333333`, pinned in `datetime_test.go:88`; out of
  scope).
- **D4b (UCUM answers D1 changes, listed).** `Scale`/`Unscale` convert both
  the operand and the granularity step: `0.4 'm' ~ 1 '10*-40.m'` is true in
  both orders today (step and value round to zero) and false under D1/D3;
  `180 'deg'` in `'rad'` gains the library's full factor, 64 places. Both
  pinned with their new literal. `EqualityIndex` keys stay on exact
  `Canonical` rationals (`types/equality_index.go:499`). Log units keep
  `1 'B' = 10 '1'` empty, `~` false, same-scale annotated `~` true. The range
  checks before `Rat()` stay first (a resource exponent of `-2000000000` is
  empty before any conversion), and the termination test is bounded as the
  index's is (`equality_index.go:510–556`).
- **D5 (records).** FP-42 fixed; a new FP for the UCUM path's terminating
  loss (`1e-36 'min'` → `1e-34 's'`, fixed here) and for `~` (fixed here);
  CONFORMANCE.md (D1–D3). Release `fix:` with migration notes: repeating
  calendar conversions write 34 places; tiny conversions keep their value.

### Tests (expected values from exact arithmetic, never from a run)

- **T1** (`conformance/`, R4, R4B, R5): the probe rows; every pair of
  calendar units in both directions, singular and plural, and crossings to
  UCUM through `toQuantity()`, for `0`, `1`, `1.5`, `-2.25`,
  `0.000000000000000001`, `1e-36` (from a resource), a value whose
  conversion overflows (empty), through `toQuantity()`, `+`, `-`, `=`, `~`
  (both orders), `<`, `sum()`, `avg()` (an overflowing sum with an in-range
  average). Expected values come from pair-specific literals written from the
  text's lengths (12 months/year, 365 days/year, 30 days/month, the definite
  durations), signed midpoints written out, not from a shared table.
- **T2 (one value by either path):** for each calendar unit with an exact
  UCUM equivalent, the converted value through either system is equal as a
  number and as text apart from the unit spelling.
- **T3 (migrations):** `decimal_settings_test.go:90`, 10 months in years:
  `0.8333333333333333333333333333333333`, and `:130`, 10 seconds in minutes:
  `0.1666666666666666666666666666666667` (34 places, D2); D4b's two pins; each pin changed
  is listed in the plan with its old and new value and rule before the
  implementation; the official suite passes unchanged.
- **T4 (battery):** the probe rows plus T1's `~` rows, committed as
  `calendar-conversion`, R4 and R5, raw comparison, classified.
- **T5 (cost):** benchmarks on main and the branch for one conversion,
  calendar `~`, `+`, `sum()` and `avg()` over 10,000 Quantities; the branch
  within 1.5× of main in time and allocations, or the excess justified in the
  plan. Also: 1000-place operands accepted, and extreme exponents rejected,
  on both paths.

### Mutations

M1 the calendar path at 16 places. M2 `FromRat` rounding before the
termination check (`1e-36` → `0`). M3 D2 truncating instead of rounding,
shared by both paths: caught by signed `1/60` literals (a repeating value
cannot tie, so a half-even mutant needs D3's final rounding: M3b, half-even
there, caught by a signed midpoint at `~`). M4 the
year–month pair through days. M5 a dropped sign. M6 `~` on the rounded
conversion (D3). M7 the plural spellings unmapped.

### Exit criterion

In R4, R4B and R5, calendar and UCUM conversions are exact when they
terminate within `DecimalDigits` places and have 34 places otherwise, the same
value by either path; `~` rounds once; FP-42's rows give the exact sums;
`make check` green; T1–T5 green; M1–M7 killed.

### Out of scope

FP-39 (Quantity by Quantity in float64), FP-40, FP-41; the 16 places of a
recurring Decimal quotient (041 H3).

## 3. Adversarial round 1 (Codex)

| # | Finding | Resolution |
|---|---|---|
| 1 | D1 at 34 places still loses `1e-36 minute` in seconds (calendar `0`, UCUM `1e-34`; exact `6e-35`), and T2 would pass with both wrong; 3.0.0 discourages early UCUM rounding | Accepted, verified. D1: exact when terminating, both paths; D2 keeps 34 places only for repeating values |
| 2 | Comparisons: `=`/ordering are already exact; `29.999999999999999999 seconds ~ 1 minute` is true in both orders (rounded conversion, then rounded again) | Accepted, verified (`'s'`/`'min'` already false). D3 |
| 3 | Concrete pins: `decimal_settings_test.go:90,130`; `datetime_test.go:88` contradicts D3's timezone reason | Accepted: T3, D4 corrected |
| 4 | Measure the affected paths (one conversion 10 → ~22 allocs by proxy) | Accepted: T5 |
| 5 | Oracle and mutations: pair-specific literals from the texts' lengths, numeric and textual T2, a shared wrong-rounding mutant, zero, huge exponents, overflow | Accepted: T1, T2, M2, M3 |

Codex preferred plan 041's quotient rule (16 places when repeating) for D2.
Not taken: the text asks for no early rounding, the UCUM path already keeps
34, and lowering it to 16 would change UCUM answers this increment does not
need to touch.

## 3b. Adversarial round 2 (Codex)

| # | Finding | Resolution |
|---|---|---|
| 1 | D3 still keeps the written precision of the converted value: `2.4 'm' ~ 200 'cm'` is false, where 3.0.0 compares the converted values as decimals, trailing zeros ignored | Rejected for this increment: it is a recorded decision (CONFORMANCE.md, "`~` between two quantities", read from 3.0.0's "ensures that the precision of the converted value is not artificially increased"), not something D1–D3 change. D3 now says so. Reopening it is its own increment; recorded as a follow-up. §1's claim that `=` rounds corrected (accepted) |
| 2 | UCUM answers D1 changes: `0.4 'm' ~ 1 '10*-40.m'`, `180 'deg'` in radians (64 places); keep the index on exact rationals; log units | Accepted: D4b |
| 3 | Bounds before `Rat()`, bounded termination, benchmarks of extremes | Accepted: D4b, T5 |
| 4 | M3 cannot work: a repeating value never ties at 34 places | Accepted: M3 truncation, M3b half-even at D3 |
| 5 | T3 literals | Accepted: T3 |

## 3c. Adversarial round 3 (Codex): did not converge

Open, waiting for the user (no fourth round):

| # | Severity | Finding | Proposed change |
|---|---|---|---|
| A1 | high | Round-2 #1 again: 3.0.0 orders conversion first, then Decimal equivalence with trailing zeros ignored ("value comparison based on decimal as described above, after conversion to the least granular unit"), so `2.4 'm' ~ 200 'cm'` is true; CONFORMANCE.md records false. Probe `probe042b` (R5): here false, fhirpath.js false, the validator true (both orders); `1.1 'g' ~ 1000 'mg'` here and fhirpath.js false, validator true; `4 'g' ~ 4040 'mg'` here and validator true, fhirpath.js false | The user decides: a separate increment under "the text decides", in this one, or keep the recorded decision |
| A2 | high | D4b's guard misses public callers: `ConvertTo` (`types/quantity.go:93`) with an exponent of `-1001` succeeds on both paths, and `Rat()` would expand an unchecked exponent | Guard the operand before rationalizing in `ConvertTo`/`valueIn`; T5 through the public API |
| A3 | medium | Result underflow: `1e-1000` milliseconds in seconds is `0` (exact `1e-1003`), against CONFORMANCE.md's conversion range rule | Empty, on both paths, pinned |
| A4 | medium | T3 misses `internal/ucum/rat_test.go:36–39, :77` (34-place references for terminating values; a fuzz oracle); the radians literal | Migrate to exact; fuzz oracle independent; pin `3.1415926535897932384626433832795028841971693993751058209749445923` (UCUM 4.3.0 essence) |
| A5 | medium | D3's example does not kill M6 after D2 (18 nines stay below half at 34 places) | Pin `29.999999999999999999999999999999999999 seconds ~ 1 minute` false in both orders |

## 4. User decision (2026-12-26)

A1 goes to its own increment (043: the precision of `~` between Quantities,
under "the text decides"); A2–A5 applied below without a fourth round; plan
approved.

- **A2.** `ConvertTo` and `valueIn` check the operand's range (`InDecimalRange`)
  before any `Rat()`, as the expression path does (`funcs/conversion.go:636`);
  T5 exercises the public API with exponents `-1001` and past int32.
- **A3.** A conversion whose exact value is nonzero but below the engine's
  smallest positive Decimal (10^-1000) is empty, on both paths:
  `1e-1000 millisecond` in seconds, and its UCUM twin. Pinned.
- **A4.** T3 adds `internal/ucum/rat_test.go:36–39, :77`: the terminating
  values `1e-36`, `±5e-35` move to their exact expectations; the fuzz oracle
  computes its expectation independently (`big.Rat`, its own expansion).
  `180 'deg'` in `'rad'` is pinned as
  `3.1415926535897932384626433832795028841971693993751058209749445923 'rad'`
  (UCUM 4.3.0 essence, the library's factor).
- **A5.** T1 pins `29.999999999999999999999999999999999999 seconds ~ 1 minute`
  false in both orders (M6).

## 5. Implementation

Written tests first, then the code; every expected value comes from exact
arithmetic and the texts' unit lengths (12 months a year, 365 days a year, 30
days a month, the definite durations), as a pair-specific literal, never from a
run of the engine or from `calendarUnitMilliseconds`. The table of
`conformance/calendar_conversion_rows_test.go` was computed once with Python
fractions (`fractions.Fraction`; exact when the value ends within 1000 places,
34 places half away from zero otherwise), 315 literals (56 ordered pairs, six
values: `0`, `1`, `1.5`, `-2.25`, `0.000000000000000001`, a 36-place `1e-36`),
each run singular and plural at both ends in R4, R4B and R5.

### Code

| File | Change |
|---|---|
| `internal/decimals/decimals.go` | `FromRat` (moved from `internal/ucum`, `fromRat`): exact when the rational ends within `ExactPlaces` (1000), 34 places (`RepeatingPlaces`) half away from zero otherwise, `ok` false below 10^-1000 (A3). The termination test is bounded as the index's is (a denominator longer than 10^1000 divides no power of ten within the bound) |
| `internal/ucum/ucum.go` | `Convert` writes through `FromRat`; `ConvertExact` (new) gives the rational too; `Scale` and `Unscale` return it too; `ErrUnderflow` (A3). `exactDigits` is `decimals.RepeatingPlaces` (the step's tolerance keeps its 28 places) |
| `types/quantity.go` | `ConvertTo` and `convertIn` (`valueIn`) check `InDecimalRange` before any `Rat()` (A2); the calendar conversion is `calendarRatio.apply` over a ratio found once per pair of units, an integer product when the ratio is whole, else a quotient by the denominator, exact at its places when what the denominator has besides 2 and 5 divides the value, 34 places otherwise, the rational (`decimals.FromRat`) only for what neither writes (a quotient ending beyond 34 places, or a zero that 34 places write); `granularity.exact` keeps the quotient and `~` rounds that once (D3, `convertedAt`) |

`types/equality_index.go`, `funcs/conversion.go` and `granularity`'s 34-place
inverse (`inUnitOfStep`) are unchanged (D4). The plan's "`DivRound(…, 34)`
through `decimals.FromRat` for both paths" became, for the calendar, a fast path
in front of `FromRat` (cost, T5); the property test
`TestTheCalendarConversionIsTheExactRational` pins the two to the same value
over every pair, 40 value shapes included a 1000-place one.

### Changed assertions

| Where | Old | New | Rule |
|---|---|---|---|
| `decimal_settings_test.go`, `(10 months).toQuantity('year')` | `[0.8333333333333333 year]` | `[0.8333333333333333333333333333333333 year]` | D2: 10/12 repeats, 34 places (T3) |
| `decimal_settings_test.go`, `(10 seconds).toQuantity('minutes')` | `[0.1666666666666667 minutes]` | `[0.1666666666666666666666666666666667 minutes]` | D2: 10/60 repeats, 34 places, the last 6 rounded up (T3) |
| `internal/ucum/rat_test.go`, `TestFromRatReadsAsBefore`, the case `1/2e36` | `0` | `5e-37` (now `Scale`, `TestScaleAndUnscaleAreExactWhereTheValueEnds`) | D1: it ends, in 37 places (A4) |
| the same, the cases `±5/1e35` | `±1e-34` | `±5e-35` | D1 (A4) |
| the same, the case `-1/3e36` | `0` | `0`, now in `internal/decimals` | D2: a repeating value that 34 places write as zero (FromRat, "as a repeating value always was") |
| `internal/ucum/rat_test.go`, `FuzzFromRat` (a 34-place reference for every value) | the old reference at 34 places | `internal/decimals/fromrat_test.go`, `FuzzFromRat` and `TestFromRatAgainstTheIndependentExpansion`: an expansion by long division on `big.Int`, its own | D1/D2; A4 (independent oracle). The old test `TestFromRatReadsAsBefore` goes with `fromRat` |
| `internal/ucum/ucum_test.go`, `TestScaleAndUnscale` | `got, err := Scale(…)` | `got, _, err := Scale(…)`; values unchanged | `Scale` and `Unscale` now return the rational |

No other assertion changed: the whole suite, the official one included, passes
unchanged (`go test ./...`, `conformance`, then `make check`). No rule is
missing for any change.

### Tests

| T | Where | What |
|---|---|---|
| T1 | `conformance/calendar_conversion_test.go`, `calendar_conversion_rows_test.go` | the probe rows and their neighbours (`+`, `-`, `=`, `<`, `>`), the 315 literals of every pair, crossings to UCUM through `toQuantity()`, `~` in both orders (A5: `29.999999999999999999999999999999999999 seconds ~ 1 minute` false, and the UCUM and the keyword-against-UCUM forms; signed midpoints), `sum()` and `avg()` (year, month and second in the six orders; an overflowing sum with an in-range average), an overflow (`10^998 years`), A3's three bounds on both paths, 1000-place operands, `180 'deg'` in `'rad'` at 64 places (A4), the log units |
| T2 | the same, `TestTheCalendarAndUCUMConversionsGiveOneValue` | six calendar units with an exact UCUM equivalent, 30 ordered pairs, six values, by either path equal as number and text |
| T3 | `decimal_settings_test.go`, `internal/ucum/rat_test.go`, `internal/decimals/fromrat_test.go` | the changed assertions above; D4b's `0.4 'm' ~ 1 '10*-40.m'` false in both orders, `180 'deg'` pinned |
| T4 | `difftest/batteries/calendar-conversion`, `difftest/calendar_conversion_test.go` | 41 expressions, 82 rows (R4 and R5), expected answers written before any run, byte for byte |
| T5 | `types/calendar_conversion_test.go`, `types/calendar_conversion_bench_test.go` | A2 through the public API (`ConvertTo`, `Add`, `Subtract`, `SumQuantities`, `Equivalent`) with exponents ±1001, ±2^20, `math.MinInt32`/`MaxInt32` and ±2·10^9 on six conversions of both paths, each with a 10 s guard (a missing guard expands 10^exponent); the bound itself accepted; 1000-place operands accepted; the bounds of A3; benchmarks |

### T5, cost

`types/calendar_conversion_bench_test.go`, the same file on main (exported with
`git archive HEAD` into the scratchpad) and on the branch, `benchstat`, 8 runs
of 200 ms, Apple M4 Pro:

| Benchmark | main | branch | main allocs | branch allocs |
|---|---|---|---|---|
| one conversion to a shorter unit (1.5 minute → second) | 205.9 ns | 125.1 ns (−39%) | 11 | 8 |
| one conversion to a longer unit (1 second → minute) | 147.7 ns | 89.0 ns (−40%) | 10 | 5 |
| a year against a month (18 months → year) | 135.0 ns | 137.9 ns (~) | 9 | 10 |
| a UCUM conversion (1 's' → min) | 978 ns | 1002 ns (~) | 78 | 80 |
| `~`, hour and minutes | 447.7 ns | 401.0 ns | 24 | 22 |
| `~`, seconds and a minute | 507.0 ns | 518.0 ns (~) | 28 | 32 |
| `~`, a year and days | 464.9 ns | 425.3 ns | 24 | 22 |
| `+` | 443.1 ns | 293.1 ns (−34%) | 26 | 16 |
| `sum()`, 10,000 quantities | 1.380 ms | 1.140 ms | 72.97k | 57.95k |
| `avg()`, 10,000 quantities | 1.407 ms | 1.072 ms | 72.97k | 57.96k |

Within 1.5× of main in time and allocations on every row. The first version
of the code (a `big.Rat` for every conversion, the rational and its rounding
through `FromRat`) measured a short-to-long conversion at 517 ns and 42 allocs
(+250%, +320%), `~` of an hour and minutes at 1045 ns and 81 allocs, and `+` at
749 ns: over the budget, which is why the calendar has its fast path. Raw
outputs: `bench_main.txt`, `bench_branch.txt`, `bench_cmp.txt` in the
session scratchpad.

### Mutations

Run in a scratch copy of the repo (`rsync`, no `.git`), each mutant against the
affected tests only (`./types -run …`, `./internal/decimals`, `./internal/ucum`,
`conformance -run …`); every mutant makes the hand-written literals fail:

| # | Mutant | Killed by |
|---|---|---|
| M1 | the calendar path at 16 places | `TestEveryCalendarConversionIsExact`, `TestCalendarConversionsCrossingToUCUM`, `TestTheCalendarAndUCUMConversionsGiveOneValue` |
| M2 | `FromRat` rounds before the termination check (`1e-36` → `0`) | `TestFromRatWritesWhatTerminatesExactly`, `TestFromRatBoundsTheExactExpansionAt1000Places`, `TestScaleAndUnscaleAreExactWhereTheValueEnds`, `TestConvertIsExactWhereTheValueEnds`, `TestAConversionBelowTheSmallestDecimalIsEmpty` |
| M3 | D2 truncates: (a) in the calendar path, (b) in `FromRat` (the UCUM path) | (a) `TestEveryCalendarConversionIsExact`, `TestCalendarConversionsCrossingToUCUM` (signed `1/60`); (b) `TestFromRatRoundsARepeatingValueAt34PlacesAwayFromZero`, `TestScaleAndUnscaleRoundARepeatingValueAt34PlacesAwayFromZero`, `TestConvertIsExactWhereTheValueEnds` |
| M3b | half-even at D3's final rounding (a repeating value never ties) | `TestEquivalenceRoundsTheExactConversionOnce` (`30 seconds ~ 1 minute`, `150 seconds ~ 2 minutes`, `150 's' ~ 2 'min'`, the negatives) |
| M4 | the year–month pair through days | `TestEveryCalendarConversionIsExact`, `TestCalendarArithmeticAndOrderAreExact`, `TestSumAndAverageOfCalendarDurationsAreExact` |
| M5 | a dropped sign: (a) in the calendar path, (b) in `FromRat` | (a) `TestEveryCalendarConversionIsExact` (`-2.25`), `TestCalendarConversionsCrossingToUCUM`; (b) `TestFromRatWritesWhatTerminatesExactly`, `TestScaleAndUnscaleAreExactWhereTheValueEnds`, `TestConvertIsExactWhereTheValueEnds` |
| M6 | `~` on the rounded conversion (D3) | `TestEquivalenceRoundsTheExactConversionOnce` (A5: 36 nines false, in both orders and in `'s'`/`'min'`) |
| M7 | the plural spellings unmapped | `TestEveryCalendarConversionIsExact` (the plural rows), `TestEquivalenceRoundsTheExactConversionOnce` |

The plan's M3 ("shared by both paths") became two mutants: the calendar's fast
path no longer goes through `FromRat` for what it writes in 34 places. M1–M7 and
M3b are killed by tests whose expectations are literals; the property test
against the exact rational (`TestTheCalendarConversionIsTheExactRational`) kills
them too, as a second net, not the attribution.

### T4, three-engine run

`cd difftest && HL7_VALIDATOR_JAR=../build/validator/validator_cli-6.10.2.jar go
run . -battery batteries/calendar-conversion/battery.tsv -jobs 2 -raw -v`
(validator 6.10.2, fhirpath.js 5.2.0; 82 rows, about five minutes; output in the
scratchpad, `battery042.txt`). R4 and R5 answered alike on every row. This
engine equals the expected answers on all 41 expressions (the Go test, byte for
byte). Against the other engines, per expression (here / fhirpath.js / validator):

| Class | Expressions | Answers | Record |
|---|---|---|---|
| The three agree (13) | `=` of `1e-18 minute` and `6e-17 second`, `1 minute = 60 seconds`; `~` of `1 second` and `0.0166666666666667 minute`, the 18 and 36 nines forms in both orders, in `'s'`/`'min'`, `150 seconds ~ 2 minutes`, `1e-18 minute ~ 6e-17 second` | `true`, `true`, `true`; `false`; `false`; `true` | D3 holds in both references: they never double-round |
| fhirpath.js alone differs, the validator ends the evaluation (10) | `(1e-18 minute + 1 second)`, `(1e-18 minute).combine(1 second).sum()`, `(1 second).toQuantity('minute')`, `(10 months).toQuantity('year')`, `(1 's').toQuantity('min')`, `(1e-18 minute).toQuantity('second')`, `(1e-36 'min').toQuantity('s')`, `(180 'deg').toQuantity('rad')`; `1 year ~ 11 months` in both orders | `1.00000000000000006 second`, the same, `0.0166666666666666666666666666666667 minute`, `0.8333333333333333333333333333333333 year`, `0.0166666666666666666666666666666667 'min'`, `0.00000000000000006 second`, `0.00000000000000000000000000000000006 's'`, the library's 64 places, `true` here; `1 second`, `1 second`, `0.016666666666666666 minute`, `0.8333333333333334 year`, `0.016666666666666666 'min'`, `6e-17 second`, `6e-35 's'`, `3.141592653589793 'rad'`, `false` in fhirpath.js | JS-17 (doubles; `~` on 2.0.0's most granular unit, the rule `~` already differs on, CONFORMANCE.md), JAVA-29 |
| this engine and fhirpath.js agree, the validator ends the evaluation (12) | the calendar `+` rows with a value both represent (`1 second + 1 minute`, `1.5 minute + 1 second`, `1.0 minute + 1 second`, `1 day + 0.0000001 second`, `1 year + 1 month`, `1.5 year + 1 month`, `1 week + 1 day`, `1 second + 1 millisecond`, `1e-18 hour + 1 second`, `1e-19 day + 1 millisecond`); `1 year ~ 12 months` in both orders | `61 second`, `91 second`, `61 second`, `86400.0000001 second`, `13 month`, `19 month`, `8 day`, `1001 millisecond`, `1.0000000000000036 second`, `1.00000000000864 millisecond`, `true` | JAVA-29 |
| this engine alone differs (6) | `~` on a tie: `30 seconds ~ 1 minute`, `-30 seconds ~ -1 minute`, `150 seconds ~ 3 minutes`, in both orders | `true` here; `false` in fhirpath.js and in the validator | not a rounding of the conversion (the exact value is the tie, 0.5 and 2.5): the rule of increment 043 (A1, "the text decides"): the engine rounds a tie away from zero, as `Decimal.Round` does everywhere here; recorded in FP-45 |

The 18-nines and 36-nines rows, which main answers true, are false in both
references: D3 moves this engine to them. The probe rows of §1 (`probe042`) are
the first 14 expressions of the battery, with `=` and the sums the same as then.

### Observations, not changes

- A repeating conversion of a value so small that 34 places write it as zero
  (`1e-36 millisecond` in years is `3.17…e-47`) is `0`, as D2 says and as the UCUM
  path always did; only a value below 10^-1000 is empty (A3). The table of T1
  does not pin those rows.
- A conversion whose operand is out of range, or which underflows, is empty
  because `valueIn` wraps `ErrIncompatibleUnits` (the operators' existing
  empty); `ConvertTo` returns false.
- The 34-place `exactDigits` tolerance in `ucum.measureStep` (28 places) keeps
  working for the affine scales, whose steps are now exact where they end.

### Records

`docs/upstream-findings.md`: FP-42 fixed; FP-43 (the UCUM terminating loss,
fixed), FP-44 (`~` double rounding, fixed), FP-45 (the precision of `~`, A1,
goes to increment 043); JS-17, JAVA-29. `CONFORMANCE.md`: "A conversion is exact
where it ends" (D1–D3, A2, A3, the cost) and the pointer in the `~` row.
`CHANGELOG.md` untouched. Release `fix:` with migration notes (D5): a repeating
calendar conversion writes 34 places, not 16; a tiny conversion keeps its value;
`~` rounds once.

## 6. Code review round 1

Codex found 2 high and 4 medium findings. Every expected value below is derived
from the rules (the text's unit lengths, A3, D1–D3), not from the engine; each
test failed against the pre-fix code or its mutant died (table at the end).

| # | Finding | Resolution |
|---|---|---|
| 1 (high) | The one-unit step (`fineStep`, `unitStep`) went through a decimal, so `1 '10*-1000.mm'` (10^-1003 m) underflowed: `0 'm' + 0 '10*-1000.mm'` was empty in one order, `~` false. | The step comes from the rational factor: `decimals.FromRatStep` (no lower bound; the step orders units and is nobody's value), `unitStep` reads the calendar ratio or `ucum.Factor`. A3 now applies only to the operand converted: `ucum.ErrUnderflow` carries the exact rational, and `belowOnly` lets `~` round it. Both orders of `+`, `-`, `=`, `~`, `sum()` pinned (`TestAUnitFarBelowAnotherStillOrdersThem`). |
| 2 (high) | `Add`/`Subtract` guarded only the converted operand. | `operandsInRange` checks both before any arithmetic, in either order and unit (`TestAnOperandBeyondTheBoundFailsInEitherOrderAndUnit`). |
| 3 (medium) | `ConvertTo` took `1e-1001 'min'` to its own unit, and returned `1e998 year → second`, `1e998 'a' → 's'` out of range. | Guard before the identity path; `InDecimalRange` on the result on every path (`TestConvertToHoldsTheBoundOnEveryPath`). |
| 4 (medium) | `(-1001 'B').toQuantity('1')` gave `0 '1'`: the float64 log path lost a value of 10^-1001. | `ConvertExact` returns `ErrUnderflow` where float64 gives 0 for a nonzero value; empty and `convertsToQuantity` false (`TestALogarithmicConversionThatLosesTheValueIsEmpty`). |
| 5 (medium) | The property test took its expectation from production `FromRat`; 28 tiny conversions were not pinned; two mutants survived. | Own oracle `longDivision` (plain long division over `big.Int`) replaces `FromRat` in the property test; the generator now pins the 84 tiny values 34 places write as `0` (D2) instead of skipping them; `(1 + 2×10^-36) s → min` (10^36+2 = 3 × 333…334, so it ends at 37 places) and `(32.9 − 10^-36) '[degF]' ~ 1 'Cel'` false (0.5 − 5.6×10^-37 °C rounds to 0) in both orders. |
| 6 (medium) | The repeating benchmark used the cached value 1: `2 seconds → minute` was 9 → 15 allocs, 187 → 268 ns. | Benchmark uses `2 seconds`. Cost cut: `InDecimalRange` counts the digits of a 64-bit coefficient without copying it (the first cut, counting every coefficient's digits, failed the repo's no-copy test for a huge one and was replaced), and the redundant second `Natural` in `convertTo` is gone. Median, main → branch: 189 → 228 ns (1.2×, budget 1.5×), 9 → 13 allocs; `LongToShort` 272 → 145 ns, `YearToMonth` 187 → 188 ns. |

Mutants added (scratch copy, only the affected tests): N1 step through the
underflowing decimal; N2a/N2b `Add`/`Subtract` unguarded; N3 identity before the
guard and no result check (alone each is equivalent, the other catches it); N4
no result check; N5 float zero accepted; N6 divisibility disabled; N7a/N7b
affine exact dropped; N8 step underflow ends the comparison. All killed, as are
M1–M7 and M3b rerun.

## 7. Code review round 2

Codex found 2 high and 2 medium issues; expected values from the rules, not the
engine.

| # | Finding | Resolution |
|---|---|---|
| 1 (high) | The round-1 float-zero guard rejected valid logarithmic conversions: `(1 '1').toQuantity('B')` and `(-1000 'B').toQuantity('1')` were empty. | `exponentialLoss`: a float64 zero with a nonzero value is evaluated near zero, where float64 is exact, and the power of ten is shifted exactly (10^k scaling, in either direction, as `[pH]` goes); if the unit does not scale so, the zero is the value (log10 1 = 0 `'B'`). Pinned in R4, R4B and R5: `0 'B'`, `convertsToQuantity` true, −3 B = 0.001, −1000 B = 10^-1000, −1001 B empty, pH 1000 and 1001; at the `ucum` level −1000 gives 10^-1000 and −1001 `ErrUnderflow`. |
| 2 (high) | `~` lost the step when its decimal underflowed: `0.4 'm' ~ 0 '10*-1000.mm'` was true. | `stepOf` derives the step's decimal order from the rational factor (also where 34 places write it as zero), and `inverseOrder` replaces the 34-place inverse (zero for a huge step). The unknown-step fallback stays only for scales with no step. A1 untouched. Both orders and the `'m'`/`'mm'` controls pinned; `stepOf`/`inverseOrder` literals in `types`. |
| 3 (medium) | Public `Add`/`Subtract` returned an out-of-range result with a nil error (`9e999 m + 9e999 m`). | Each final result is checked: `ErrDecimalRange`. `sum()`/`avg()` keep their wider intermediate total (they do not call these methods). Operand guards stay (a cancelling pair is rejected only by them; test pairs added). |
| 4 (medium) | CONFORMANCE.md described the cached benchmark; uncached `2 seconds → minute` measured 235 → 420 ns (1.79×, 9 → 13 allocs). | Optimised: `apply` checks the range only for a growing ratio (`grows`), `divides` and `InDecimalRange` read a 64-bit coefficient without copying it, and a repeating quotient is written by `longDivide` (64-bit words) instead of `DivRound`. Alternating runs, medians: 170 → 216 ns (1.27×), 9 → 9 allocs; every other row ≤ 1.07× (CONFORMANCE.md updated with the full table). |

Mutants added: O1 float zero always underflow; O2 power of ten shifted the wrong
way; O3 no floor on the exponential result (killed at the `ucum` level; the
engine's range check hid it); O4 unwritten step is unknown; O5 inverse order
off by one; O6/O7 `Add`/`Subtract` result unchecked; O8 growing ratio
unchecked; O9 UCUM result unchecked; N2 and N3 reworked after the result
checks (a cancelling pair kills N2). O10 (`longDivide` ties toward zero) is
equivalent: a tie needs a terminating value, which the exact-places path takes.
All killed; M1–M7, M3b and N1–N8 rerun and killed.

## 8. Code review round 3 (Codex): did not converge

Each finding was checked against main with a probe by the orchestrator.
Open, waiting for the user (no fourth round):

| # | Severity | Finding | Against main | Proposed | Resolution |
|---|---|---|---|---|---|
| R1 | high | Log units lose in-range values through float64: `-4000 'dB'`, `-1000 'Np'` → `0 '1'` (exact `1e-400`, `exp(-1000)`); `-10010 dB` reported convertible below the floor | Same on main (`0 '1'`): it predates 042 | FP entry: log-unit conversions through float64; out of scope | Recorded as FP-46 (out of scope, predates 042) |
| R2 | medium | `-999.5 'B'` → `1` is empty (exact ≈ `3.16e-1000`, in range); `999.5 '[pH]'` likewise; `1e12 'pV'` in `'B[V]'` empty | Main gives `0 '1'` for `-999.5 'B'`: wrong too, differently | Check magnitude before rounding to the decimal scale; recognize the reference value | **Fixed.** The reference value is recognized (a log scale's zero is its value when the double is not zero too), and the magnitude decides before the rounding: 10^-999.5 is written at the engine's 1000 places, `3e-1000`, since a decimal here cannot hold more digits at that magnitude (the relative 1e-15 the review asked for is not reachable inside the bound); below 10^-1000 by magnitude is empty. `1e12 'pV'` is `0 'B[V]'` |
| R3 | medium | `309 'B'` → `1` and `1e-400 '1'` → `'B'` are empty instead of `1e309` and `-400` | Same on main: it predates 042 | In the FP entry of R1 | Recorded in FP-46 |
| R4 | medium | `4e-35 'm' ~ 0 '10*-33.m/11'` is true (the rounded step moves its order from -35 to -34) | Same on main | Step order from the rational for every unit | Recorded in FP-46 (the rational order is used for linear and affine steps now; this case needs a step the rounded rational moves, left as recorded) |
| R4b | medium | `-273.149 'Cel' ~ 0 '10*-1000.mK'` is true, the reverse false | Regression: main answers true in both orders | Exact point differences for affine units in the step | **Fixed.** `ucum.Step` measures exact rational points and returns the rational step; `~` takes its order from it (`stepOf`). `-273.149 'Cel'` against `0 '10*-1000.mK'` is false in both orders (3 places against the step 10^-1003 K, as the `'mK'` control); precision rule A1 untouched |

User decision (2026-12-26, no fourth round): fix R2 and R4b, which 042 introduced
or made worse; record R1, R3 and R4, which predate it, as FP-46. Mutants P1 (no
reference check), P2 (floor by exponent) and P3 (affine step through the decimal)
are killed; M1–M7, M3b, N1–N8 and O1–O9 rerun and killed (N4 was a placeholder
and O10 is equivalent).

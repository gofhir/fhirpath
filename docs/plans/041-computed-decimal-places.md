# 041 — The places of a computed decimal (FP-12, FP-15)

## 1. Problem and prior review

A computed Decimal is rendered and bounded by three different rules, and a
quotient by a fourth. Measured on main (68e419a) with a probe battery run
through `make three-engine` (`-raw -jobs 2`, 108 rows, R4 and R5 identical,
11 min; scratchpad `probe041/`), this engine / fhirpath.js 5.2.0 / validator
6.10.2:

| Expression | `toString()` here / js / Java | `precision()` here / Java | `lowBoundary()` here / Java |
|---|---|---|---|
| `(1.50 * 2)` | `3` / `3` / `3.00` | 2 / 2 | `2.99500000` / `2.99500000` |
| `(1.0 + 2.00)` | `3` / `3` / `3.00` | 2 / 2 | `2.99500000` / same |
| `(0.00 - 0.00)` | `0` / `0` / `0.00` | 2 / 2 | `-0.00500000` / `-0.50000000` |
| `(1.50 'mg' * 2)` | `3.00 'mg'` / `3 'mg'` / error | — | `2.99500000 'mg'` / error |
| `(1.0 / 4)` | `0.25` / `0.25` / `0.25` | **16** / 2 | `0.24999999` / `0.24500000` |
| `(2.0 / 2)` | `1` / `1` / `1.0` | **16** / 1 | `0.99999999` / `0.95000000` |
| `(4 / 2)` | `2` / `2` / `2` | **16** / 0 | `1.99999999` / `1.50000000` |
| `(2 / 4)`, `(10 / 4)` | `0.5`, `2.5` / same / same | **16** / 1 | `…99999` / `0.45`, `2.45` |
| `(1.50 / 2)` | `0.75` / same / same | **16** / 2 | `0.74999999` / `0.74500000` |
| `(1 / 3)` | `0.3333333333333333` / same / **`0.3`** | 16 / 1 | `0.33333333` / `0.25000000` |
| `(1.0 / 3)` | `0.3333333333333333` / same / **`0.33`** | 16 / 2 | `0.33333333` / `0.32500000` |
| `(2.0 'mg' / 2)` | `1 'mg'` / `1 'mg'` / error | — | `0.50000000 'mg'` / error |

So, here:

- **Sum, difference, product** keep their scale (`precision()` 2, the
  boundaries right) but `toString()` drops it (`3`), while a Quantity product
  writes it (`3.00 'mg'`). The dropped zeros come from `decimals.Format`,
  which copies shopspring's default `String()` (#245); no FHIRPath decision
  set it.
- **A Decimal quotient** is held at 16 places (`types.DivisionPlaces`), so even
  one that ends exactly (`4 / 2`) has `precision()` 16 and boundaries one
  step either side (FP-15).
- **A Quantity quotient** is taken to its natural scale (`dropTrailingZeros`,
  `types/quantity.go:793`), so `(2.0 'mg' / 2)` loses the place the dividend
  had and is bounded as `1 'mg'` (FP-12).

**Specification.** Neither text states the scale of a computed value; the
examples conflict with any single rule: `4 / 2 // 2` and `2 / 4 // 0.5` (no
places beyond the value), but `12 'cm2' / 3 'cm' // 4.0 'cm'` (a place no
operand has). Decimal equality and equivalence ignore trailing zeros
(3.0.0, "Trailing zeroes after the decimal are ignored in determining
precision"), so those examples are satisfied by either rendering. The type
must hold "at least ... a step size of 10^-8" (3.0.0, Decimal), so a
non-terminating quotient must be kept to at least 8 places. The text is
ambiguous on the rest; the references decide where they agree.

**References.**

- Sum, difference, product: the validator renders at the retained scale
  (`3.00`, `0.00`); fhirpath.js writes JavaScript numbers (no places, JS-16).
  Where they split, the engine's recorded rule decides: 039 writes a value at
  the scale it carries (the Quantity's value text), so a computed Decimal
  follows it — the validator's answer.
- A terminating quotient: the validator's `precision()` is the larger of the
  quotient's own places and the operands' (`1.0 / 4` → 2, `2.0 / 2` → 1,
  `4 / 2` → 0, `10 / 4` → 1, `1.50 / 2` → 2), rendered so (`1.0`). fhirpath.js
  has no `precision()`; its boundaries read the number's digits.
- A non-terminating quotient: the validator shortens it to a few places
  (`1 / 3` = `0.3`, `1.0 / 3` = `0.33`, `2 / 3` = `0.7`, rounded), and so
  answers `1.2 / 1.8 = 0.67` true, where 3.0.0 (Equals) states it false:
  "division results in a decimal with recurring digits, these are not equal
  to 0.67". The text decides against a short recurring quotient (a JAVA
  entry). fhirpath.js keeps a double's 16 or 17 digits; this engine 16
  places.
- A terminating quotient past 16 places: both references write it exactly,
  `1 / 131072` = `0.00000762939453125` (17 places); this engine rounds it to
  16 (`0.0000076293945313`, and `(1 / 131072) * 131072` is
  `1.0000000000065536`).
- The validator's terminating quotients fit no rule of operand scales:
  `2 / 2.00` is `1.0`, `100 / 8.00` is `12.5`, `2.0 / 2` is `1.0` (probe
  `probe041b`, R5, round 1). Its `(1.0).round(2)` is `1.00`; here `1`, with
  `precision()` 0 (`funcs/math.go` re-reads a formatted result).
- The validator's `(0.00 - 0.00).lowBoundary()` is `-0.50000000`, not
  `-0.00500000`: inconsistent with its own `precision()` 2 (a JAVA entry).
- Quantities: the validator errs on `(2.0 'mg' / 2)` and `(1.50 'mg' * 2)` in
  this harness; fhirpath.js writes numbers. No reference answers the Quantity
  quotient's scale; the Decimal rule is applied to the Quantity's value, as
  039 made Decimal and Quantity write alike.

**gofhir/server (frozen)** reads decimals as floats for its indexes and never
renders them (039 §1). Nothing to take.

## 2. Plan

### Decisions

- **H1 (rendering).** A computed Decimal renders at the scale it carries, with
  the function a Quantity's value already uses (`plainDecimalText`, 039):
  `(1.50 * 2)` → `3.00`, `(1.0 + 2.00)` → `3.00`, `(0.00 - 0.00)` → `0.00`,
  `(-(0.00 - 0.00))` → `0.00` (040's pin migrates). `Decimal.String()`
  changes for computed values only (written values keep their text). Every
  reader of `String()` changes with it, listed in T6.
- **H2 (a quotient that terminates).** An engine policy, stated as such: the
  text is silent and the validator follows no rule of operand scales. The
  quotient is exact, at the scale General Decimal Arithmetic (IEEE 754-2008
  decimal; Java `BigDecimal.divide(BigDecimal)`) prefers: `scale(a) -
  scale(b)`, raised to the fewest places that hold the exact value. The same
  family as `+` (larger scale) and `*` (sum of scales), which the engine
  already keeps. `1.0 / 4` → `0.25`, `2.0 / 2` → `1.0`, `4 / 2` → `2`,
  `2 / 2.00` → `1` (the validator `1.0`), `100 / 8.00` → `12.5`, `1.50 / 2`
  → `0.75`, `1 / 131072` → `0.00000762939453125`, `(2.0 'mg' / 2)` →
  `1.0 'mg'` (FP-12). A quotient terminates when the reduced denominator has
  no prime but 2 and 5. The test is bounded: the operand guards that make
  `1 / 1e5000000` empty stay first; the quotient's places come from
  `big.Rat.FloatPrec()` on the reduced rational of the quotient itself, the
  coefficients' ratio with the stored exponent difference folded in (C1:
  `1e1 / 2^1001` from resources is exact at 1000 places), and are checked
  against `DecimalDigits` before any quotient is expanded. Past that bound it
  is handled as a non-terminating one. An adaptation of GDA, named as such:
  an operand's scale is its stored scale floored at 0 (an Integer 0;
  `1.50e-1` 3; `1.5e2` 0), and so is the result's, so `1.00 / 1e1` is `0.10`
  (GDA `0.100`) and `20 / 2.00` is `10` (GDA scale -1). `1 / 0.50` is `2`
  (the validator `2.0`), recorded with `2 / 2.00`.
- **H3 (a quotient that does not terminate).** A policy: rounded to
  `DivisionPlaces` (16) places, ties away from zero (`DivRound`), as today;
  `precision()` 16, even for operands with more places. The text fixes one
  comparison and the validator contradicts it: the 3.0.0 Equals example
  `1.2 / 1.8 = 0.67 // false`, pinned in T1 with its companion
  `1.2 / 1.8 ~ 0.67`. The 10^-8 step is a capacity floor, not a rendering.
- **H4 (functions and conversions).** Each result is a computed value; its
  scale is stated here and pinned in T5 from this list, not from a run:
  `avg()` divides the unrounded Decimal total by the count under H2/H3, then
  checks the average's range (C2: two `9e999` resource Decimals have no
  `sum()` but an average equal to `9e999`; two maximum Integers average to
  that Integer as a Decimal, as 3.0.0 converts them "to Decimal before
  evaluation"); `sum()` keeps the larger
  scale (`(1.0 | 2.00).sum()` → `3.00`), Quantities after converting to the
  common unit, the conversion dropping its zeros (`(1.00 'g' | 1 'mg').sum()`
  → `1001 'mg'`); `round(n)` has scale `n`
  (`(1.0).round(2)` → `1.00`, precision 2, the validator's answer); `abs()` keeps its operand's scale
  (`(2.00).abs()` → `2.00`, the validator `2.0`) and `mod` the larger of its
  operands' scales (`4.00 mod 2.0` → `0.00`, the validator `-0.00`); `sqrt`,
  `ln`, `log`, `exp`, `power`,
  `truncate`, `ceiling`, `floor` are out of scope: T5 pins each with a
  concrete expected value written in the plan before the implementation. A unit conversion keeps `dropTrailingZeros` (its zeros are the
  conversion's, not the operands'): `(18 months).toQuantity('a')` → `1.5 'a'`.
- **H5 (Quantity by Quantity).** `ucum.Divide`/`Multiply` with units other
  than `'1'` go through the UCUM library in float64 (`internal/ucum`):
  `9007199254740993 'm' / 1 's'` loses a unit. Out of scope, recorded as an
  FP entry; H2 applies to a Quantity divided by a number or by `'1'`, where
  the engine divides in decimals.
- **H5b (found in round 2, before this change, out of scope).** Each an FP
  entry with a test documenting today's answer: an underflowing quotient is
  `0`, not empty (`1e-1000 / 10`; REQ-MATH-049); `15.round(-1)` is `20`,
  where both texts make a negative precision an error; `avg()` of Integers
  whose sum overflows answers a value while `sum()` is empty: struck in
  round 3 (C2), that answer is right. H2 does not change the other two.
  The underflow is asserted numerically (`= 0`, `precision()`), so H1 cannot
  change its test (C4).
- **H6 (records).** FP-12 and FP-15 fixed; new FP entries: Quantity-by-
  Quantity float64 (H5); JAVA entries: the short recurring quotient
  (`1.2 / 1.8 = 0.67` true against 3.0.0), the quotient scales (`2 / 2.00`
  `1.0`), `(0.00 - 0.00).lowBoundary()` `-0.50000000`; JS-16 extended;
  CONFORMANCE.md (H1–H4, the policy named as such). Release `fix:` with
  migration notes.

### Tests (expected values from H1–H4 and the operands' written places, never from a run)

- **T1** (`conformance/`, R4, R4B, R5): §1's rows and `probe041b`'s, plus
  denominator-dominant (`2 / 2.00`, `100 / 8.00`, `1 / 0.50`), past 16 places
  (`1 / 131072`, `1 / 1099511627776`), operands with exponents only from
  JSON resources (`1e1 / 2^1001`, C1, precision 1000 and `q * b = 10`),
  negative and zero operands, through
  `toString()`, `precision()`, `lowBoundary()`, `highBoundary()`, as
  literals, over resource values (`1.50e-1`, `1.5e2`, oversized zeros that
  `ReadDecimal` clamps) and API roots and variables. Quantity versions of
  each, with `precision()` of a Quantity empty in every model.
- **T2 (property):** for generated pairs (scales 0–4, signs, zeros,
  denominators with and without primes other than 2 and 5), a test-only
  `big.Rat` routine gives the exact quotient and the preferred scale; a
  terminating quotient matches it exactly and `q * b = a`; a non-terminating
  one has 16 places and lies within half a unit of the 16th of the exact
  value.
- **T3 (corpusdiff):** decimals drawn from the pinned examples:
  `(a * 1)`, `(a + 0)` write `a`'s places, `(a / 1)` too; exact evaluated
  set per release, every mode.
- **T4 (battery):** the probe rows committed as `computed-places`, raw
  comparison, expected answers written before the run; differences
  classified. The 11-minute run is for reference verification only, not
  `make check`.
- **T5 (functions):** H4's list, each with its expected scale and rendering,
  and `(18 months).toQuantity('a')` → `1.5 'a'`.
- **T6 (readers of `String()`):** a computed `3.00` through `StringForm`,
  `join`, `EvaluateToString`, `EvaluateToStrings`, `Collection.String`, text
  and JSON trace, corpusdiff output, `difftest/main.go`'s `value.String()`,
  and the growth measure of roots and
  variables (`measureValue`); `=`/`~`/`distinct()` over `3.00` and `3` keep
  answering as before (the equality index reads values, not text).
- **Migrations:** every existing pin of a computed rendering is listed in the
  plan before the implementation (`types/types_test.go`,
  `decimal_settings_test.go`, `math_test.go:347` (`1.5 'mg'` → `1.50 'mg'`),
  conformance's exponent and negative-zero tests,
  difftest's negative-zero expectations, CONFORMANCE.md), each with its new
  expected value from H1–H4.

### Mutations

M1 status-quo rendering (`Format`). M2 a terminating quotient at 16 places.
M3 at its natural scale only (`2.0 / 2` → `1`). M4 at the larger operand
scale (H2 before round 1: `2 / 2.00` → `1.00`). M5 a recurring quotient at
the operands' places (the validator's). M6 a terminating quotient past 16
places rounded. M7 a Quantity quotient keeps `dropTrailingZeros`. M8 a
conversion loses it (`18 months` → `1.50000…`). M9 `round(n)` re-read
through `Format`. M10 written values rendered from their value. M11 the
corpus loop skipped.

### Exit criterion

In R4, R4B and R5, a computed Decimal or Quantity value renders at the scale
it carries; a terminating quotient is exact at H2's preferred scale, a
recurring one at 16 places; H4's functions give the scales listed;
`precision()` and the boundaries follow; written values unchanged.
`make check` green, T1–T6 green, M1–M11 killed, battery differences
classified.

### Out of scope

The scale of `sqrt()`, `ln()`, `exp()`, `power()`, `truncate()`,
`ceiling()`, `floor()` (pinned); Quantity by Quantity in float64 (H5);
FP-36, FP-37, FP-38.

## 3. Adversarial round 1 (Codex)

| # | Finding | Resolution |
|---|---|---|
| 1 | H2 does not match the validator: `2 / 2.00` is `1.0`, `100 / 8.00` `12.5` | Accepted, verified (`probe041b`). H2 becomes a stated engine policy: General Decimal Arithmetic's preferred quotient scale, which matches the validator on every row but `2 / 2.00` |
| 2 | The 10^-8 step is a capacity, not a rendering; the validator rounds (`2 / 3` = `0.7`); the 3.0.0 example `1.2 / 1.8 = 0.67 // false` is decisive | Accepted, verified (Java answers true). H3 rests on the example; JAVA entry |
| 3 | A terminating quotient past 16 places (`1 / 131072`) is rounded; operand scale undefined for exponents | Accepted, verified. H2: exact when it terminates within the range; scale floored at 0 |
| 4 | Quantity by Quantity goes through float64; `avg()` divides a Quantity | Accepted, verified (`(2.00 'mg').avg()` → `2 'mg'`). H5 records it out of scope; H4 decides `avg()` |
| 5 | H1 changes every reader of `String()`; many pins to migrate | Accepted: T6 and the migration list |
| 6 | T5 needs independent expectations; `(1.0).round(2).precision()` is 0; M7 survives grams | Accepted, verified. H4 lists each function's scale; M8 uses `18 months`; M9 added |

## 3b. Adversarial round 2 (Codex)

| # | Finding | Resolution |
|---|---|---|
| 1 | `1e-1000 / 10` gives `0`, not empty (underflow) | Verified on main: it predates the change. H5b records it as an FP with a test; H2 does not change it |
| 2 | The termination test must be bounded (`1 / 2^3000`; `Decimal.Rat()` expands `10^|exp|`) | Accepted: guards first, `FloatPrec()`, bound checked before expanding |
| 3 | Flooring scales departs from GDA (`1.00 / 1e1`, `20 / 2.00`); `1 / 0.50` validator `2.0` | Accepted: named an adaptation; the rows recorded |
| 4 | H3 overreads the example; rounding is ties away from zero | Accepted: H3 a policy, wording corrected, `~ 0.67` pinned |
| 5 | `round(-1)`, Quantity `sum()` scale, `avg()` overflow | Verified on main. `sum()` decided in H4; the other two predate the change: H5b |
| 6 | `abs`/`mod` renderings, `log`, concrete pins, two more readers and a migration | Accepted, verified (`(2.00).abs()` → `2`, `4.00 mod 2.0` → `0` on main) |

## 3c. Adversarial round 3 (Codex): did not converge

Rounds 2-1, 2-3 and 2-4 closed. Open, each with a proposed change (not yet
applied, waiting for the user):

| # | Severity | Finding | Proposed change |
|---|---|---|---|
| C1 | high | H2 checks the places of the coefficients' ratio, not the quotient's: `1e1 / 2^1001` (resource operands) is exact at 1000 places, but the coefficient ratio needs 1001, so it is rounded to 16 places, giving 0 | Fold the stored exponent difference into the reduced rational before `FloatPrec()`; pin the case at precision 1000 and `q * b = 10` |
| C2 | high | `avg()` as `sum() / count()` would empty a valid average: two `9e999` resource Decimals have no `sum()` but an average in range. And H5b misreads the Integer case: 3.0.0 `avg()` says "When used with Integer or Long, the arguments will be implicitly converted to Decimal before evaluation" (verified), so averaging two maximum Integers is right, not a bug | `avg()` divides the unrounded Decimal total, then checks the average's range; pin both overflow cases; drop the `avg()` item from H5b |
| C3 | medium | T5 and the migrations still name functions without concrete expectations (`decimal_settings_test.go:60` `1.1` → `1.10` among them) | Write a table before the implementation: expression, type, text and `precision()` for each function, and each migrated pin |
| C4 | medium | Some proposed tests do not parse: `1 / 2^40`, `1e-1000 / 10` | `1 / 1099511627776`; exponent operands from JSON resources; H5b's underflow asserted numerically |

## 4. User decision (2026-12-25)

Round 3 closed by the user without a fourth round: C1–C4 applied (§2, and
the tables below), plan approved.

### 4a. Expected values of the functions (C3), from H1–H4 and the text

| Expression | Type | `toString()` | `precision()` | Source |
|---|---|---|---|---|
| `(5.5 \| 4.7 \| 4.8).avg()` | Decimal | `5.0` | 1 | 3.0.0 example `// 5.0`; H2 (15.0 / 3) |
| `(5.5 'cm' \| 4.7 'cm' \| 4.8 'cm').avg()` | Quantity | `5.0 'cm'` | empty | 3.0.0 example `// 5.0 'cm'` |
| `(1.0 \| 2.0).avg()` | Decimal | `1.5` | 1 | H2 |
| `(1 \| 2).avg()` | Decimal | `1.5` | 1 | H2 |
| `1.combine(2).combine(2).avg()` | Decimal | `1.6666666666666667` | 16 | H3, ties away from zero |
| `(2.00 'mg').avg()` | Quantity | `2.00 'mg'` | empty | H2 |
| `2147483647.combine(2147483647).avg()` | Decimal | `2147483647` | 0 | C2, 3.0.0 avg() (`\|` would keep one item) |
| two `9e999` resource Decimals `.avg() = value.value` | Boolean | `true` | — | C2 |
| `(1.0 \| 2.00).sum()` | Decimal | `3.00` | 2 | H4 |
| `(1 \| 2).sum()` | Integer | `3` | — | unchanged |
| `(1.00 'g' \| 1 'mg').sum()` | Quantity | `1001 'mg'` | empty | H4 |
| `(1.0).round(2)` | Decimal | `1.00` | 2 | H4; the validator `1.00` |
| `3.14159.round(3)` | Decimal | `3.142` | 3 | 3.0.0 example |
| `1.round()` | Decimal | `1` | 0 | 3.0.0 example |
| `(2.00).abs()` | Decimal | `2.00` | 2 | H4 |
| `(-5.5).abs()` | Decimal | `5.5` | 1 | 3.0.0 example |
| `4.00 mod 2.0` | Decimal | `0.00` | 2 | H4 |
| `5.5 mod 0.7` | Decimal | `0.6` | 1 | 3.0.0 example |
| `1.2 / 1.8 = 0.67`, `1.2 / 1.8 ~ 0.67` | Boolean | `false`, `true` | — | 3.0.0 examples |

Out of scope (`sqrt`, `ln`, `log`, `exp`, `power`, `truncate`, `ceiling`,
`floor`): asserted by value only (`=`), from the 3.0.0 examples
(`81.sqrt() = 9.0`, `1.ln() = 0.0`, `16.log(2) = 4.0`, `0.exp() = 1.0`,
`2.5.power(2) = 6.25`, `2.power(-1) = 0.5`, `1.00000001.truncate() = 1`,
`1.1.ceiling() = 2`, `(-2.1).floor() = -3`); their renderings are not
asserted and are left to a follow-up FP.

### 4b. Pins H1 changes (C3)

Measured with an H1-only mutant on main (which tests fail, not what they
should say): root `TestArithmetic`,
`TestResultsDoNotDependOnTheDecimalLibrarysSettings`; `types` `TestDecimal`;
conformance `TestTheSuitesAnswerAlikeUnderTheDecimalLibrarysSettings`,
`TestToStringKeepsTheTextOfADecimalWithoutAnExponent`,
`TestANumberOutsideAnIntegerFormIsReadAsWritten`,
`TestToStringOfANegativeZeroByRoute`,
`TestToStringOfClampedAndComputedZerosIsPinned`, `TestOfficialSuite`
(`testComment6`, `2 / 2` expected `1`, which H2 gives back); difftest
`TestTheNegativeZeroBatteryToStringRowsAreTheRouteAnswers`; plus
`math_test.go:347` (H2). corpusdiff passes. The implementer records, before
changing each assertion, its old and new value and the rule (H1–H4) that
gives the new one, in §5; I check each against the rules. The official
suite is an independent oracle for H2: every computed decimal it pins must
pass unchanged.

## 5. Implementation (Sonnet, 2026-12-25)

**Engine.**

- `types/decimal.go`: `Decimal.String()` of a value with no written text is
  `plainDecimalText(value)`, the function a Quantity's value uses (H1); a written
  value still returns its text. New `divideDecimals(a, b)` (H2, H3): the quotient
  is the reduced rational of the coefficients taken to the stored exponents'
  difference (`10^shift`, `|shift| <= 4·DecimalDigits`), its places are
  `big.Rat.FloatPrec()` of that rational (C1: the quotient itself, not the
  coefficients' ratio, so `1e1 / 2^1001` is exact at 1000 places, and
  `1.0 / 1e1` is `0.1`), raised to the preferred scale
  `scaleOf(a) - scaleOf(b)` (a scale is the stored one floored at 0); one past
  `DecimalDigits` places, or not ending, falls back to `DivRound(b, 16)`. The
  places are measured before anything is expanded. `Decimal.Divide` and
  `Quantity.Divide` use it (`dropTrailingZeros` stays for unit conversions, M8).
- `funcs/math.go`: `sum()` returns the Decimal sum at its scale (checked with
  `InDecimalRange`), `avg()` divides the unrounded total through
  `Decimal.Divide` and bounds the average (C2), `round(n)` is
  `decimals.Computed(value.Round(n))` for a Decimal and, through
  `quantityResult`, for a Quantity (scale `n`, H4). `abs()` and `mod` needed no
  change: `abs()` keeps the operand's exponent and `mod` takes the larger scale
  from `QuoRem` already; H1 alone writes them.

**Not changed**, measured (the H1-only list of §4b, run against the final code):
root `TestArithmetic` and `TestOfficialSuite` (`testComment6`, `2 / 2` is `2`
again, as H2 says) pass without a change.

**Migrated assertions** (each value from the rule and the written places, none
from a run; H1 scales add or take the larger, H2 the quotient, H4 the function):

| Test | Old | New | Rule |
|---|---|---|---|
| `decimal_settings_test.go` `(1.0 + 1.00).toString()` | `[2]` | `[2.00]` | H1 sum: larger scale 2 |
| same, `(0.0010 * 1000000).toString()` | `[1000]` | `[1000.0000]` | H1 product: scales 4 + 0 |
| same, `(100000000000.0 * 100000000000.0).toString()` | `[10000000000000000000000]` | `[10000000000000000000000.00]` | H1 product: scales 1 + 1 |
| same, `(1.0 * 10000000000000000000000).toString()` | `[10000000000000000000000]` | `[10000000000000000000000.0]` | H1 product: scales 1 + 0 |
| same, `(1.10 + 0).toString()` | `[1.1]` | `[1.10]` | H1 sum: larger scale 2 |
| same, `(10.0 * 10).toString()` | `[100]` | `[100.0]` | H1 product: 1 + 0 |
| same, `(1.0 * 1000).toString()` | `[1000]` | `[1000.0]` | H1 product: 1 + 0 |
| same, `(1.0 \| 2.00 \| 3.000).sum().toString()` | `[6]` | `[6.000]` | H4 sum keeps the larger scale (3) |
| same, `component.value.ofType(decimal).sum().toString()` | `[152.5]` | `[152.500]` | H4: items `2.500`, `1e2`, `5e1`, `0e2000`; larger scale 3 |
| `math_test.go` `TestDecimalRange`, `value.round(2)` of `2.5` | `2.5` | `2.50` | H4 `round(n)` has scale n |
| same, `value.round(1000)` of `2.5` | `2.5` | `2.5` and 999 zeros | H4: scale 1000 |
| `math_test.go:350`, `(1.5 'mg').round(2)` | `1.5 'mg'` | `1.50 'mg'` | H4: the Quantity's `round(n)` too (the plan's `math_test.go:347`) |
| `types/types_test.go` `TestDecimal/arithmetic`, `10.5 + 3.5` | `14` | `14.0` | H1 sum: scale 1 |
| same, `10.5 - 3.5` | `7` | `7.0` | H1 difference: scale 1 |
| `conformance/decimal_tostring_exponent_test.go`, `(1.50 * 2).toString()` | `[String 3]` | `[String 3.00]` | H1 product: 2 + 0 |
| `conformance/declared_integer_test.go`, `1.5`: `X * 2` | `3` | `3.0` | H1 product: 1 + 0 |
| same, `1.0`: `X + 1` | `2` | `2.0` | H1 sum: larger scale 1 |
| `conformance/negative_zero_tostring_test.go` T1, `(-(0.00).sum()).toString()` | `[String 0]` | `[String 0.00]` | H4 `sum()` keeps scale 2; 040's negation keeps the places |
| same, `(-(0.00 - 0.00)).toString()` | `[String 0]` | `[String 0.00]` | H1 difference: scale 2; the negation keeps it (040) |
| same, `(0.00 - 0.00).toString()` | `[String 0]` | `[String 0.00]` | H1 difference: scale 2 |
| same T2 `TestToStringOfClampedAndComputedZerosIsPinned`, the same three expressions | `0`, `0` | `0.00`, `0.00` | H1 |
| same T2, `(0.0 * -1).toString()` | `[String 0]` | `[String 0.0]` | H1 product: scales 1 + 0 |
| `difftest/negative_zero_tostring_test.go`, `(-(0.00).sum()).toString()` | `0` | `0.00` | H4, as above |
| same, `(-(0.00 - 0.00)).toString()` | `0` | `0.00` | H1, as above |

`TestTheSuitesAnswerAlikeUnderTheDecimalLibrarysSettings` runs the suites again
under the library's settings and has no assertion of its own. No assertion was
changed whose new value no rule gives.

Tests added (expected values by hand from H1-H4, §4a and the written places;
every row in R4, R4B and R5 where the harness runs models):

| T | Where | What |
|---|---|---|
| T1 | `conformance/computed_places_test.go`, `TestTheScaleOfAComputedDecimal` | 294 rows: sums, differences and products at their scales; terminating quotients (`1.0 / 4`, `2.0 / 2`, `4 / 2`, `2 / 2.00`, `100 / 8.00`, `1 / 0.50`, `1 / 131072`, `1 / 1099511627776`, negative and zero operands); recurring ones (`1 / 3`, `1.0 / 3`, `1 / 7`, `1.2 / 1.8`) and the 3.0.0 `= 0.67` / `~ 0.67` examples; the boundaries of each, by value; Quantity quotients (`2.0 'mg' / 2`, FP-12); resource decimals (`1.50e-1`, `1.5e2`, `12.50`, a zero clamped to 1000 places); `1e1 / 2^1001` at precision 1000 and `q * b = 10` (C1), `1 / 2^1001` and `1 / 2^3000` at 16 places; the divisor's exponent floored (`1.00 / 1e1` is `0.10`); H5b: `1e-1000 / 10 = 0`, `15.round(-1) = 20`; through `toString()` and `precision()` |
| T1 API | same, `TestTheScaleOfAComputedDecimalOverRootsAndVariables` | roots and variables built with `types.MustDecimal` |
| T2 | `types/decimal_places_test.go` | 1,500 generated Decimal pairs and 600 Quantity pairs (exponents -4 to 2, signs, zeros, divisors with and without primes beyond 2 and 5) against a `big.Rat` oracle: a terminating quotient is exact at `max(scale(a) - scale(b), 0, places)` and `q * b = a`; a non-terminating one has 16 places and lies within half a unit of the 16th |
| T3 | `corpusdiff/computed_places_test.go` | the decimals without an exponent of the official examples (R4 386, R4B 393, R5 408, an exact count in every mode): `* 1`, `+ 0`, `- 0` and `/ 1` write the token's places (a negative zero without its sign) and `precision()` is the written places. 5 s and 120 MB without `-race`, 27 s and 374 MB with it |
| T4 | `difftest/batteries/computed-places`, `difftest/computed_places_test.go` | 37 expressions, 74 rows (R4 and R5), expected answers written before any run, byte for byte |
| T5 | `conformance/computed_places_test.go`, `TestTheScaleOfTheResultOfAFunction` | §4a's table, each row's text and `precision()`, the two overflow cases of C2, `(18 months).toQuantity('a')`, and the out-of-scope functions by value |
| T6 | same, `TestTheReadersOfStringSeeTheScaleOfAComputedDecimal`, `TestAWrittenDecimalKeepsItsTextNextToAComputedOne` | `Decimal.String()`, `StringForm()`, `Collection.String()`, `join()`, `toString()`, `EvaluateToString`, `EvaluateToStrings`, `trace()`, the growth measure of a computed root (four bytes), equality, equivalence, `|` and `distinct()` over `3.00` and `3`; written values keep their text |

**Mutations** (scratch copy `scratchpad/mut/copy`, `rsync` without `.git` and
`build`, the pinned corpus linked; each mutant edited and restored from the
repo's file, targeted tests only: `conformance` T1/T5/T6, `types` T2, root
settings and math, `difftest` T4, `corpusdiff` T3 with `-short`):

| M | Mutant | Killed by |
|---|---|---|
| M1 | status-quo rendering (`Format`) | T1, T1 API, T5, T6, settings and math pins, T4, T3 (run on the first version of the code; `String()` has not changed since) |
| M2 | a terminating quotient at 16 places | T1, T1 API, T5, T6, T2, settings pin, T4, T3 |
| M3 | natural scale only (the preferred-scale term dropped) | T1, T6, T2, T4, T3 |
| M3b | natural scale only, by `Natural()` on the result | T1, T6, T2, T4, T3 |
| M4 | the larger operand's scale (`2 / 2.00` is `1.00`) | T1, T1 API, T2, T4 |
| M5 | a recurring quotient at the operands' places | T1, T1 API, T5, T2, settings pin, T4 |
| M6 | a terminating quotient past 16 places rounded | T1 (`1 / 131072`), T4 |
| M7 | the Quantity quotient keeps `dropTrailingZeros` | T1, T5, T2 (Quantity), T4 |
| M8 | a conversion loses its zero drop (`dropTrailingZeros` as `Computed`) | T5 (`(18 months).toQuantity('a')`, `(1.00 'g' \| 1 'mg').sum()`), settings pin, T4 |
| M9 | `round(n)` re-read through `Natural` | T5, math pin, T4 |
| M10 | written values rendered from their value | T6 (`TestAWrittenDecimalKeepsItsTextNextToAComputedOne`: `1.5e2`, `-0.0`, `1E-3`) |
| M11 | the corpus loop skipped | T3 (exact evaluated set, 0 of 386, 393, 408) |
| X1 | C1: the exponents' difference left out of the termination test | T1 (`1e1 / 2^1001`), T2, settings, T4, T3 |
| X2 | C2: `avg()` as the bounded sum over the count | T5 (two `9e999`) |
| X3 | `sum()` re-read through `Format` | T5, settings pin, T4 |
| X4 | the Quantity's `round(n)` at its natural scale | math pin (`(1.5 'mg').round(2)`) |
| X5 | the quotient's sign lost | T1, T2, settings, T4, T3 |
| X6 | a scale with no floor at 0 (`1.00 / 1e1` is `0.100`) | T1, T2 |
| X7 | `mod` at its natural scale | T5 (`4.00 mod 2.0`), T4 |
| X8 | `abs()` at its natural scale | T5 (`(2.00).abs()`), T4 |

M3 survived its first form (the term dropped from a rational that carried the
coefficients' trailing zeros); `1.0 / 1e1` showed the termination test was
counting the coefficients' zeros, and the code now takes the places from the
quotient rational. T1 gained `1.00 / 1e1`, `1.0 / 1e1` and `20 / 2.00`, and T2
generates exponents up to 2; M3 and X6 are killed from then on.

**T4 three-engine run** (`cd difftest && HL7_VALIDATOR_JAR=../build/validator/validator_cli-6.10.2.jar
go run . -battery batteries/computed-places/battery.tsv -jobs 2 -raw -v`, validator
6.10.2, fhirpath.js 5.2.0, 74 cases, under five minutes; R4 and R5 answered alike on
every row; the output is in the session scratchpad, `battery.txt`). This engine
equals the expected answers on all 37 expressions (the Go test, byte for byte).
Against the other engines, per expression (here / fhirpath.js / validator):

| Class | Expressions | Answers | Record |
|---|---|---|---|
| The three agree (7) | `(1.0 / 4)`, `(4 / 2)`, `(100 / 8.00)`, `(1.50 / 2)`, `(1 / 131072)` `.toString()`; `(1.2 / 1.8 ~ 0.67)`; `(4 / 2).lowBoundary()` | `0.25`, `2`, `12.5`, `0.75`, `0.00000762939453125`, `true`, `1.50000000` | H2 and the 3.0.0 equivalence example |
| fhirpath.js alone differs (14) | `(1.50 * 2)`, `(1.0 + 2.00)`, `(0.00 - 0.00)`, `(2.0 / 2)`, `(1.0).round(2)` `.toString()` | `3.00`, `3.00`, `0.00`, `1.0`, `1.00` here and in the validator; `3`, `3`, `0`, `1`, `1` in fhirpath.js | H1, JS-16 (JavaScript numbers); the validator's scale is the rule H1 takes |
| | `precision()` of `(1.50 * 2)`, `(1.0 / 4)`, `(2.0 / 2)`, `(4 / 2)`, `(1.50 / 2)`, `(1 / 131072)`, `(2 / 4)`; `(1.50 * 2)` and `(2.0 / 2)` `.lowBoundary()` | `2`, `2`, `1`, `0`, `2`, `17`, `1` here and in the validator; `Not implemented: precision` in fhirpath.js; the boundaries `2.99500000` and `0.95000000` here and in the validator; fhirpath.js reads the number | FP-15 fixed; fhirpath.js has no `precision()` (FP-13's neighbour) |
| The validator alone differs (6) | `(2 / 2.00)`, `(1 / 0.50)` | `1`, `2` here and in fhirpath.js; `1.0`, `2.0` in the validator | JAVA-25: a divisor with more places than the dividend; H2's flooring adaptation, as recorded in the plan |
| | `(1 / 3)`, `(1.0 / 3)` `.toString()`; `(1.2 / 1.8 = 0.67)` | `0.3333333333333333` here and in fhirpath.js; `0.3`, `0.33`, and `true` in the validator | JAVA-24: 3.0.0 states the comparison false; decided, not followed |
| | `1.combine(2).combine(2).avg()` | `1.6666666666666667` here and in fhirpath.js; the validator ends the evaluation | JAVA-27 |
| This engine alone differs (2) | `(0.00 - 0.00).lowBoundary()` | `-0.00500000` here; `-0.50000000` in both others | JAVA-26 (a case of JAVA-11); fhirpath.js reads the number, `0` |
| | `(5.5 \| 4.7 \| 4.8).avg().precision()` | `1` here; `Not implemented: precision` and an evaluation error elsewhere | not a disagreement of value: only this engine answers |
| The three differ (8) | `(2.0 'mg' / 2)`, `(1.50 'mg' * 2)` | `1.0 'mg'`, `3.00 'mg'` here; `1 'mg'`, `3 'mg'` in fhirpath.js; the validator ends the evaluation | FP-12, JS-16, JAVA-27 |
| | `(1 / 3).precision()` | `16` here; `Not implemented` in fhirpath.js; `1` in the validator | H3, JAVA-24 |
| | `(1.0 \| 2.00).sum()`, `(5.5 \| 4.7 \| 4.8).avg()` | `3.00`, `5.0` here; `3`, `5` in fhirpath.js; the validator ends the evaluation | H4, JS-16, JAVA-27 |
| | `(2.00).abs()`, `(4.00 mod 2.0)` | `2.00`, `0.00` here; `2`, `0` in fhirpath.js; `2.0` and `-0.00` in the validator | H4, JS-16, JAVA-28 |
| | `(18 months).toQuantity('a')` | `1.5 'a'` here; empty in fhirpath.js; the validator ends the evaluation | H4; the other engines have no calendar-to-UCUM conversion here (JAVA-27) |

Nothing here contradicts a rule of the plan: every difference is fhirpath.js's
JavaScript numbers (JS-16), the validator's own scales (JAVA-24, JAVA-25,
JAVA-26, JAVA-28) or an evaluation the validator does not run (JAVA-27). The
decimals the validator and this engine write alike are the sums, differences,
products and terminating quotients whose divisor has no more places than its
dividend, plus `round(2)`.

**Records.** `docs/upstream-findings.md`: FP-12 and FP-15 fixed; FP-39
(Quantity by Quantity in float64, H5), FP-40 (an underflowing quotient is `0`,
H5b), FP-41 (`round(-1)`, kept as the documented divergence, H5b); JAVA-24 to
JAVA-28; JS-16 extended. `CONFORMANCE.md`: "The places of a computed decimal"
(H1-H4, the quotient rule named an engine policy and an adaptation of GDA) and
the negative-zero section's computed-zero bullet. `CHANGELOG.md` untouched.

**Costs.** Quotient: the termination test builds `10^|shift|` (at most 4,000
digits) and runs `FloatPrec` on the reduced rational before expanding, so
`1 / 2^3000` answers at 16 places at once. T2 runs in 0.3 s; T3 in 5 s and 120 MB
(27 s and 374 MB under `-race`); `make check` 8 min 22 s, `rc` 0, lint 0 issues
in the three modules.

**Open for the review.** `Quantity` by `Quantity` stays float64 (FP-39); the
renderings of `sqrt`, `ln`, `log`, `exp`, `power`, `truncate`, `ceiling` and
`floor` are not asserted (a follow-up FP, as §4a); `Decimal.String()` of an API
`NewDecimalFromDecimal` value with a positive exponent writes it plain, as
before.

## 6. Code review round 1

Codex found 2 high, 4 medium and 2 low. All are fixed on the same branch; every
expected value comes from the rules (H1–H4, §4a), not from running the engine.

| # | Finding | Resolution |
|---|---|---|
| 1 (high) | Quantity `avg()`/`sum()` depended on item order | `sumQuantities` folds `Add` only to find the final unit, converts each operand to it with a zero of that unit, and sums in that unit; H4 gives (1.5+1.5+0+1)/4 = `1.0 'mg'` in all four orders tested |
| 2 (high) | `(9e999 'g').combine(1 'mg').avg()` returned an out-of-range Quantity | `types.MeanOf` divides the unbounded total and applies `WithinRange`; overflow is empty. It serves Decimal and Quantity (C2 kept: two `9e999` average to `9e999`) |
| 3 (medium) | `divideDecimals` ~5x slower than main | Rewritten in `types/division.go`: gcd-reduced coefficients, the exponent difference a separate integer, 2s and 5s counted off the divisor (trailing zero bits and a loop), a `uint64` path with `bits.Mul64` checks and a `big.Int` fallback; no 10^shift Rat, no FloatPrec |
| 4 (medium) | `Decimal.Divide` of `1 / 1e5000000` fell into DivRound (18 MB, 302 ms) | Exported `Decimal.Divide` and `Quantity.Divide` return `ErrDecimalRange` for an operand beyond `DecimalDigits`; the unbounded path stays internal (`MeanOf`) |
| 5 (medium) | The Quantity oracle called production `Decimal.Divide`; two mutants survived | One `big.Rat` oracle (`checkQuotient`) for both tests, signed divisors, explicit FP-12 boundary rows (`(2.0 'mg' / 2).lowBoundary()` = `0.95000000 'mg'`, high `1.05000000 'mg'`, and the 2-place and negative-divisor cases). Mutants N4 (divisor abs) and N5 (normalized boundary input) killed |
| 6 (medium) | Three mutants survived | (a) `TestTheEqualityIndexReadsTheValueOfAComputedDecimalNotItsText`, 40 items over the threshold of 32; (b) `TestTheJSONTraceOfAComputedDecimalKeepsItsPlaces` asserts the serialized `"input":["3.00"]`; (c) five raw Decimal rows in the difftest battery (`(1.50 * 2)` → `3.00` …). N6, N7, N8 killed |
| 7 (low) | Corpus test pinned counts only | `computedPlacesDigests`: SHA-256 of each sorted token set. N9 (same count, other set) killed |
| 8 (low) | Changed comments in English | `Decimal.String`, `Decimal.Divide`, `Quantity.Divide`, `quantityResult` and the new code are in Spanish |

### Cost (`BenchmarkDecimalDivide`, `-count 5` medians, ns/op and allocs)

| Division | main (68e419a) | after round 1 |
|---|---|---|
| `1.50 / 2` | 62 ns, 4 | 26 ns, 2 |
| `4 / 2` | 59 ns, 4 | 25 ns, 2 |
| `12345.6789 / 0.0025` | 70 ns, 4 | 29 ns, 2 |
| `1 / 3` (recurring) | 84 ns, 7 | 85 ns, 7 |
| exponent gap 1999 (`1e999 / 1e-1000`) | 2.8 µs, 18 | 2.2 µs, 26 |

Round 1 is within 1.5x of main everywhere; the common case is faster. Before
the rewrite the same cases measured 73 ns/4, 386 ns/32 and 18 µs.

### Mutants

M1–M11 and X1–X8 killed again (their edit strings follow the new code), plus
N1–N9 (the order, the unbounded mean, the unbounded Divide, the abs divisor, the
normalized boundary, text keys, the stripped trace, the stripped raw difftest
Decimal, the same-count corpus set): all killed.

## 7. Code review round 2

Codex found 2 high and 4 medium. All are fixed on the same branch; every
expected value comes from the rules, not from running the engine.

| # | Finding | Resolution |
|---|---|---|
| 1 (high) | `sum()` folded pair by pair, so the first pair decided whether a unit was reached: `(1 year).combine(1 day).combine(1 's')` gave `31622401 seconds`, with `1 's'` first it gave empty | `types.SumQuantities` decides on the whole collection: the final unit is the finest one to which every other converts directly and in which each other is worth at least one (ties: the smaller text); if none exists, or a special unit meets another, the sum is empty. Every item is then converted once. `avg()` uses it |
| 2 (high) | `(0.000000000000000001 minute).combine(1 's').sum()` gave `1.0000000000000001 seconds`, `+` gives `1.00000000000000006 seconds` | Items convert straight into the final unit with `valueIn`'s exact factor (as `+` does); the item already in the unit keeps its scale; no synthetic zero is added |
| 3 (medium) | `MeanOf(1, 0)` hung, `MeanOf(0.00, 0)` returned `0.00` | `MeanOf` returns no mean for a count that is not positive |
| 4 (medium) | `MeanOf(1e2147483647, 1)` panicked in `QuoRem` | `meanQuotient` checks the exponent (at most `DecimalDigits+20`, a count has at most 19 digits, and not below `-4·DecimalDigits`) and the bit length of the coefficient before dividing; `1e1011 / 1e18 = 1e993` still succeeds |
| 5 (medium) | A divisor `5^1400` took 173 µs: one division per factor | `removeFactor` counts by batches (squares up, then down): about 22 divisions |
| 6 (medium) | Rejecting a divisor `2^10000000` took 107 ms: `NumDigits()` ran before the range guard | `smallCoefficient` decides by the coefficient's bit length; no digit count |

### Order independence: the rule (finding 1)

`+` is not associative across units: `1 year + 1 's'` is empty (a calendar year
has no exact length in seconds) and `1 year + 1 day + 1 's'` is `31622401
seconds`. A collection has no left-to-right order in FHIRPath (`sum()` is over a
collection), so the sum cannot depend on how the items happen to be paired.
The rule picked is the one `+` applies to each item against the final unit:
the sum is the value when every item combines, directly, with the finest unit
of the collection, and empty otherwise. `(1 year, 1 day, 1 's')` is empty in
all six orders because `1 year + 1 's'` is empty; `(1 year, 1 day)` is
`366 day`. This changes `sum()` of the year-day-second order that gave a
value on main; it is the divergence from main for that one collection, in
favour of the rule that gives one answer. `types/decimal_places_test.go`
(`TestSumQuantitiesDoesNotDependOnTheOrder`) and `conformance/computed_places_test.go`
check every permutation of each case.

### Cost (`BenchmarkDecimalDivide`, `-count 5` medians, ns/op and allocs)

| Division | main (68e419a) | round 2 |
|---|---|---|
| `1.50 / 2` | 70 ns, 4 | 42 ns, 4 |
| `1 / 3` (recurring) | 103 ns, 7 | 118 ns, 9 |
| `12345.6789 / 0.0025` | 75 ns, 4 | 53 ns, 4 |
| exponent gap 1999 | 2.3 µs, 18 | 2.6 µs, 26 |
| `1 / 5^1400` | 88 ns, 6 | 7.1 µs, 50 (173 µs before the batches) |
| `1 / 2^10000000`, rejected | 97 ns | 132 µs (107 ms before) |

The two last rows are not 1.5x of main: main divides them without a guard
(the same overflow as finding 4 of round 1), and the 5^1400 quotient has 1400
places, which cannot be known to round before its factors are counted.

### Mutants (round 2)

M1–M11, X1–X8 and N1–N9 killed again (N1 is now "the sum takes the unit of its
first item"). New, all killed: P2 (conversion rounded to 16 places), P4 (the
mean of an oversized total unguarded: panic), P5 (factors counted one at a
time: ratio test against a per-factor loop in the same run), P6 (digits counted
before the range guard), P7 (count 0 treated as 1). P1 (a failing conversion
treated as acceptable in `finestUnit`) survives and is equivalent: the item that
does not convert is refused again by the conversion in `SumQuantities`, with the
same empty answer (withdrawn in §8: with the tie rule it is not equivalent).

## 8. Code review round 3 (Codex): did not converge

Verified by the orchestrator against main with a probe. The user decided to fix
without a fourth round; the last column is the resolution:

| # | Severity | Finding | Verified | Proposed resolution | Resolution |
|---|---|---|---|---|---|
| R1 | high | `avg()` of resource decimals `1e999` and `1e-999` is empty; the exact mean `5e998 + 5e-1000` is in range (`types/division.go:329`: the guard counts coefficient digits without the exponent) | Regression: main answers a value | Bound on the exponent and the divisor's magnitude; keep the final `WithinRange` | `meanQuotient` bounds the mean by the total's exponent plus the digits of its coefficient, less the 19 digits of a count, and no longer by the coefficient's digits alone; `WithinRange` stays. Tested in `types` and from a JSON resource (`1e999`, `1e-999` average `5e998 + 5e-1000`) |
| R2 | high | `(0.000000000000000001 minute).combine(1 second).sum()` is `1.0000000000000001 second` (the calendar conversion rounds at 16 places) | Not from this change: main gives the same, and so does the binary `+` | Record as an FP entry (the shared calendar conversion); out of scope | Recorded as FP-42 in `docs/upstream-findings.md`; no code change |
| R3 | medium | P1 is not equivalent: it turns `(1 year).combine(1 's').combine(1 second).sum()` from `31536002 second` into empty | Confirmed; main is order-dependent here (empty or a value) | Add the case in every permutation; correct §7 | Fixed by the tie rule of `finestUnit` (units worth the same are each tried, in text order): `(1 year, 1 's', 1 second)` is `31536002 second` in all six orders. P1 is not equivalent and is killed. §7's equivalence claim was wrong (it held only for the old exhaustive search) |
| R4 | medium | `SumQuantities` tries every unit against every other: 256 distinct annotated units cost 65,792 conversions | Not reproduced by me | Rank candidates once by canonical dimension and scale, then check the finalists | `finestUnit` runs a tournament (n conversions) and verifies only the units worth the same as the winner; `TestFinestUnitConvertsLinearlyInTheUnits` counts conversions (256 units, at most 4n) |
| R5 | medium | `10^1999 × 10^-1000` divided by 1 takes 903 µs (2.9 µs before): zeros stripped one by one | Not reproduced by me | Skip stripping when the preferred scale already covers the shift | Zeros are not counted when the preferred scale already covers the shift, and are counted by batches (`removeFactor(num, 10)`) otherwise; benchmark row `10^1999e-1000 / 1` and a time test |
| R6 | medium | Exported `SumQuantities` on a single `1e5000000 'g'` allocates 18.3 MB in 253 ms | Not reproduced by me | `InDecimalRange` on each operand before adding; the total may still grow past the range for `avg()` | `SumQuantities` runs `InDecimalRange` on each operand first; the total may still pass the range for `avg()`; test with a bytes and time bound |

**User decision (2026-12-26):** fix without a fourth round (R1 and R3–R6 fixed,
R2 recorded as FP-42). §7's note that P1 is equivalent is withdrawn: with the
tie rule P1 changes the answer for `(1 year, 1 's', 1 second)` and is killed.

### Mutants (round 3)

The whole set (M1–M11, X1–X8, N1–N9, P1, P2, P4–P7) was rerun in a scratch copy
and every mutant is killed; P1 (a failing conversion accepted in
`receivesAll`) is now killed by `(1 year, 1 's', 1 second)`. New, all killed:
Q1 (mean guard on the coefficient's digits: R1), Q2 (only the tournament
winner tried: R3), Q3 (every candidate against every unit: R4, 255 `g{..}` and
a `ug`), Q4 (zeros counted one at a time and always: R5), Q5 (a sum operand
unbounded: R6).

### Cost (`BenchmarkDecimalDivide`, round 3, medians of 5 on a loaded machine)

`10^1999e-1000 / 1`: 2.8 µs, 14 allocs (main 8.3 µs, 14). The other rows moved
with the machine's load (`1.50 / 2` 172 ns here, 42 ns in §7), not with the code.

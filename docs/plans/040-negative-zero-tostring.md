# 040 — `toString()` of a negative zero (FP-11)

## 1. Problem and prior review

A Decimal zero written with a minus sign keeps the sign in `toString()`,
while every other route to the same value writes none. Measured on main
(191b571), probe in the scratchpad (`probe039/main.go`), R4 model:

| Expression | `toString()` |
|---|---|
| `(-0.0)`, `(-(0.0))` | `-0.0` |
| `(-0.00)` | `-0.00` |
| resource `valueDecimal: -0.0` / `-0` / `-0.00` | `-0.0` / `-0` / `-0.00` |
| `'-0.0'.toDecimal()` | `0.0` |
| `(-0.0 'mg')`, resource `valueQuantity.value: -0.0` | `0.0 'mg'` |
| `(-0.0).toQuantity()` | `0.0 '1'` |
| `(-0)` (Integer), resource `valueInteger: -0` | `0` |
| resource `valueDecimal: -0e-3` (039) | `0.000` |

`(-0.0) = 0.0` is true and `(-0.0).toString().toDecimal() = 0.0` is true:
the value has no sign; only the text the Decimal keeps (`original`, carried
across `Negate` with the sign flipped, `types/decimal.go:524`) has one.

**Specification.** Neither FHIRPath text speaks of a negative zero. The
String forms are `(\+|-)?\d+(.\d+)?` (2.0.0) and `(-)?#0.0#` (3.0.0); both
allow a sign and neither requires one for zero, so the text is ambiguous
(the format is of the value, which has no sign, but it does not say so).
FHIR's decimal regex (R4, R4B; R5 alike) admits `-0.0` as written. Under the
project's rule, the references decide where the text is ambiguous.

**References** (battery of #244, `boundary-places`): the HL7 validator 6.10.2
writes `0.0`, fhirpath.js 5.2.0 `0`. Both drop the sign. fhirpath.js also
drops the places, as it does for every decimal (JS-8, JS-16); the validator
keeps them, which is the scale rule this engine chose in 039 (the Quantity's
value text). So the references agree on the sign, and the places follow the
engine's recorded rule.

**gofhir/server (frozen)** never renders a decimal (039 §1). Nothing to take.

## 2. Plan

### Decisions (revised after round 2, §3b: the references agree by route)

- **H1 (a computed negative zero has no sign).** Negating a zero (unary minus,
  `Decimal.Negate()`) gives a zero with no sign that keeps its places:
  `(-0.0)` → `0.0`, `(-0.00)` → `0.00`, `-(-0.0)` → `0.0`, `-(+0.00)` (API) →
  `0.00`, and so every route that carries such a value (`iif`, `aggregate`, a
  negated `sum()`). The change is in `Negate()`: for a zero it drops the sign
  from the carried text instead of adding one, so `toString()`, `String()`
  and `precision()` agree (the places are unchanged; the growth measure of a
  negated zero is one byte smaller).
- **H2 (a written negative zero keeps its text).** A zero written with a sign
  in a resource or through the API (`valueDecimal: -0.00`, `NewDecimal("-0.0")`)
  keeps it in `toString()`, as today, and so does its Quantity's value
  (`value.value`); the whole Quantity keeps writing `0.00 'mg'` (unchanged).
- **H3 (why, A1/B1).** The text is silent on a zero's sign. The references
  answer alike per route (Codex probe, R4 and R5): the literal `(-0.00)` is
  `0.00` in the validator and `0` in fhirpath.js, both unsigned; a resource
  `-0.00` is `-0.00` in the validator and in fhirpath.js's precise-decimal
  mode (its JSON-number mode loses every spelling, JS-16). So the references
  decide: a negated zero is unsigned, a written one keeps its spelling. The
  places follow the validator and the engine's scale rule (039).
- **H4.** `precision()`, the boundaries, equality and arithmetic unchanged;
  non-zero negatives keep their sign; Integers unchanged.
- **H5 (records).** FP-11 fixed (its entry is the literal); CONFORMANCE.md
  (the reading by route and both references); 039's controls that pin `-0.0`
  from a literal (`decimal_settings_test.go:63`) migrate with literal
  expected strings; those that pin a written `-0.0` stay. `fix:`.

### Tests (expected values from the references by route and the written places, never from a run)

- **T1** (`conformance/`, R4, R4B, R5), one row per route with its literal
  expected string: literals `(-0.0)`, `(-0)` Decimal-free control, `(-0.00)`,
  `-(-0.0)`, `-(0.0)`; `iif(true, -0.00, 1)`, a seeded `aggregate`,
  `-(0.00).sum()` style negations; a resource `valueDecimal` and
  `valueQuantity.value` of `-0.0`/`-0`/`-0.00` (kept) and their negation
  `-(value.value)` (unsigned for a zero); API roots/variables
  (`NewDecimal("-0.0")` kept; its `Negate()` and `+0.00`'s unsigned);
  non-zero controls (`-1.5`, `-0.5`, `-0.05`, and their negations), positive
  zeros, the Integer `-0`; `toString().startsWith('-')` per route.
- **T2:** for unclamped resource zeros, `value.toString()` stays `0.00 'mg'`
  and `value.value.toString()` the written text (H2); clamped zeros
  (`-0.` + 1,001 zeros, `-0e-1001`) and computed zeros (`(0.00 - 0.00)` writes
  `0`, its Quantity `0.00 '1'`) pinned apart by literal strings (A2, B2).
- **T3** (corpusdiff, metamorphic): for every zero decimal in the pinned
  examples, the sign rewrite `-x` keeps its spelling in `value.toString()`
  and `-(value)` of the original is unsigned with the original's places; the
  evaluated set recorded inside the check equals the enumerated set, exact
  count per release (2/2/3 measured), every mode.
- **T4** (battery): literal and resource rows for `-0.0`, `-0`, `-0.00` and
  their negations (R4 and R5), raw byte-for-byte comparison, both references'
  answers recorded per input mode; expected engine answers from H1–H3 before
  the run.
- **T5 (unchanged parts):** written zeros' `String()`, `EvaluateToString(s)`,
  `join()`, `trace()`; `precision()` and boundaries of every row; the growth
  measure of a written `-0.00` root stays five bytes.

### Mutations

M1 status quo (`Negate()` signs a zero). M2 `Negate()` also drops the sign of
non-zero values. M3 places dropped (`0.00` → `0`). M4 the sign stripped from
written zeros too (H2). M5 only the literal path fixed (aggregate, iif, API
`Negate()` keep it). M6 `-+0.00` kept (only `-` handled). M7 the corpus
rewrite skipped (exact evaluated set). M8 `precision()` changed by the fix.

### Exit criterion

In R4, R4B and R5, a negated Decimal zero writes no sign and keeps its places
on every route; a zero written with a sign in a resource or the API keeps its
spelling, as both references answer; non-zero values, Integers, `precision()`
and the boundaries unchanged. Clamped and computed zeros pinned as measured
(§T2). `make check` green, T1–T5 green, M1–M8 killed, battery differences
classified.

### Out of scope

FP-12, FP-15 (a quotient's places; also `(-0.0).abs()` writes `0`), FP-36,
FP-37.

## 3. Adversarial round 1 (Codex, 2026-12-25)

| # | Finding | Severity | Resolution |
|---|---|---|---|
| A1 | `boundary-places` has no `toString()` rows; the text is silent (confirmed); the references split: validator `0.0`, fhirpath.js `0` for the literal but `-0.00` for a precise-decimal resource value | high | **Accepted**: T4 adds literal and resource rows, raw comparison, per input mode; H1b states why the engine follows its own value where the references split |
| A2 | T2 contradicted H3 on computed (`(0.00 - 0.00)` writes `0`, precision 2) and clamped (`-0e-1001`) zeros | high | **Accepted**: T2 restricted; those pinned apart |
| A3 | T1 conflated the Quantity and its value; routes that keep the sign (`iif`, `aggregate`, negated `sum()`) missing | medium | **Accepted**: rows per route, double negation |
| A4 | API spellings (`-.0`, `-00.00`, `-0.`, `-+0.00` from `Negate()` on `+0.00`) undecided; a test used `String()` as its oracle | medium | **Accepted**: H1 strips the leading sign run only; literal expected strings |
| A5 | M7 survives: 039's floors are met by exponent rewrites alone | medium | **Accepted**: exact evaluated set of sign rewrites per release, every mode |
| A6 | Sign-sensitive readers change (`startsWith('-')`); pin the unchanged API strings and the growth floor | medium | **Accepted**: T1 pins the transition, T5 the unchanged parts |

## 3b. Adversarial round 2 (Codex, 2026-12-25)

A3–A6 resolved as coverage; T3's zero tokens 2/2/3 per release.

| # | Finding | Severity | Resolution |
|---|---|---|---|
| B1 | H1b compared different routes: on the literal both references drop the sign (validator `0.00`, fhirpath.js `0`); on a resource `-0.00` both keep it (validator, fhirpath.js precise mode). The fallback picks the references; numeric equality cannot decide spelling | high | **Accepted**: the plan splits by route (H1–H3): a negated zero is unsigned (fixed in `Negate()`), a written one keeps its spelling |
| B2 | T2 and the exit criterion still contradicted the clamped (`-0.` + 1,001 zeros) and computed (`(0.00 - 0.00)` → `0`) cases | medium | **Accepted**: T2 and the exit criterion restricted, those cases pinned apart |

## 3c. Adversarial round 3 (Codex, 2026-12-25) — did not converge

B1 resolved for literals and unmodified resource values; B2 for T2's examples.
Callers of `Decimal.Negate()`: only unary minus (`eval/operators.go:491`);
abs, subtraction, aggregates, boundaries and UCUM do not call it.

| # | Finding | Severity | Proposed resolution |
|---|---|---|---|
| C1 | H3 overstates agreement on a negated resource value: fhirpath.js (both numeric modes) refuses `(-extension.value)` and `(-value.value)`; the validator R5 gives `0.00` (R4 not measured); both drop the sign for double-negated literals, `iif` and a seeded `aggregate`; a negated `sum()` is `0` in fhirpath.js and refused by the validator | medium | H3 narrowed to what was measured; T4 records each refusal and the unmeasured validator R4 |
| C2 | A negated computed zero is undecided: `(-(0.00 - 0.00)).toString()` is `0.00` in the validator and `0` in fhirpath.js; the plan gives `0` (subtraction carries no text, precision 2) | medium | Pinned explicitly as `0`, recorded as the computed-places question of FP-12/FP-15, out of scope |
| C3 | H2 and the exit criterion need "without an exponent": `-0e-3` → `0.000` and `-0.0e5` → `0` stay as 039 decided | medium | H2 and the exit criterion qualified; those pins kept |
| C4 | The growth delta depends on spelling (one byte for `0.00`, none for `-0.00`, two for `+0.00`) | low | Wording corrected |

## 4. User decisions (2026-12-25)

Round 3 closed without a fourth round; C1–C4 applied; plan approved. Where
sections differ, this one governs:

- **C1:** H3 claims only what was measured: on literals, double negation,
  `iif` and a seeded `aggregate` both references drop the sign; a resource
  zero as written keeps it in both (fhirpath.js precise mode); a negated
  resource value is `0.00` in the validator R5, refused by fhirpath.js, not
  measured in the validator R4; a negated `sum()` is `0` in fhirpath.js and
  refused by the validator. T4 records each answer and refusal per engine,
  version and input mode.
- **C2:** `(-(0.00 - 0.00)).toString()` is pinned as `0` (a subtraction carries
  no text; the places of computed values are FP-12/FP-15, out of scope);
  recorded beside the references' `0.00`/`0`.
- **C3:** H2 and the exit criterion read "a zero written with a sign and
  without an exponent keeps its spelling"; written zeros with an exponent
  follow 039 (`-0e-3` → `0.000`, `-0.0e5` → `0`), their pins kept.
- **C4:** H1's growth note reads: the measure of a negated zero changes with
  its spelling (one byte less for `0.00`, none for `-0.00`, two for `+0.00`).

## 5. Implementation (Sonnet, 2026-12-25)

**Engine.** `Decimal.Negate()` (`types/decimal.go`): for a zero that carries a
text, the negated text is the original with its whole leading sign run dropped
(`strings.TrimLeft(original, "+-")`), so `0.00`, `-0.00` and `+0.00` negate to
`0.00`, `-.0` to `.0`, `-00.00` to `00.00`, `-0.` to `0.`; a zero with no text
(computed) stays a zero with no text; every non-zero value flips its sign as
before. Confirmed: the one caller of `Decimal.Negate()` is `eval/operators.go`
(`Negate`, the `types.Decimal` case), reached only by the unary minus
(`applyPolarity`); `Quantity.Negate()` and `Integer.Negate()` are other
methods. Nothing else changed: `String()`, `StringForm()`, `precision()`,
boundaries and equality are untouched.

**Migrated pin.** `decimal_settings_test.go:63`: `(-0.0).toString()` is `[0.0]`
(was `[-0.0]`). The written-zero pins (`noExponentRows` `-0.0`, the API root
`NewDecimal("-0.0")`, `-0e-3` and `-0.0e5`) are untouched and pass.

**Pre-existing quirk, not changed.** `NewDecimal("+2.5").Negate().String()` is
`-+2.5` (the non-zero path only flips a leading `-`); out of scope (H4: non-zero
values unchanged) and not pinned.

**Tests** (expected values by hand from §1-§4 and the written places, never
from a run):

| T | Where | What |
|---|---|---|
| T1 | `conformance/negative_zero_tostring_test.go`, `TestToStringOfANegativeZeroByRoute` | 92 rows by route, each in R4, R4B and R5, a literal expected `[String ...]` each: literals (`-0.0`, `-0.00`, `-0.000`), parenthesised, double negation, Integer `-0`, `iif`, seeded `aggregate`, negated `sum()`, negated and plain computed zero, Quantity forms, non-zero controls, `startsWith('-')` per route, equality, `toString().toDecimal()`, `precision()` 1 and 2, boundaries equal to the positive zero's; a resource `valueDecimal` and a `valueQuantity.value` of `-0.0`, `-0`, `-0.00`, `-0.000` and `0.00` as written, negated, double-negated, through `iif`, with `precision()` and `=`; exponent zeros (`-0e-3`, `-0.0e5`, `0e-3`, `-0e0`) as 039; clamped (`-0e-1001`, `-0.` + 1,001 zeros) and their negation |
| T1 API | same file, `TestNegateOfAZeroWrittenThroughTheAPIHasNoSign` | `NewDecimal` of `-0.0`, `-0`, `-0.00`, `+0.00`, `0.00`, `-.0`, `-00.00`, `-0.`: `String()` keeps the text, `Negate()` drops the sign run, as a root, as a variable and through `(-$this)`; non-zero `Negate()` controls |
| T2 | same file, `TestToStringOfClampedAndComputedZerosIsPinned` | `(0.00 - 0.00)` `0`, its negation `0` (C2), its Quantity `0.00 '1'`, `(0.0 * -1)` `0` |
| T5 | same file, `TestTheTextOfAWrittenNegativeZeroIsKeptWhereToStringIsNotTheReader` | written `-0.00`: `String()`, `Collection.String()`, `join()`, `EvaluateToStrings`, `trace()` keep `-0.00`; growth floor of a `-0.00` root is five bytes (`'abcde'.toChars()` fits at limit 1, `'abcdef'` does not) |
| T3 | `corpusdiff/negative_zero_tostring_test.go` | the zero decimals (no exponent) of the pinned examples, by a byte-level guard (`hasZeroNumber`) so the same files are read in `-short` and in full: 2 (R4: `0`, `0.00`), 2 (R4B: same), 3 (R5: plus `0.0`), exact count in every mode; for each, the sign rewrite `-x` keeps its text in `toString()`, the original keeps its own, and `-(value)` of the original and of the rewrite, and `-(-value)`, is `x`. `-short` and full: 5 s, peak RSS 120 MB (measured with `/usr/bin/time -l` on the compiled test) |
| T4 | `difftest/negative_zero_tostring_test.go`, `difftest/batteries/negative-zero` | 39 expressions in R4 and R5 (78 rows): literals, double negation, `iif`, aggregate, negated `sum()`, computed zero, and `d.json`/`o.json` rows for `-0.0`, `-0`, `-0.00`, `0.00` written, negated, double-negated, through `iif`, and the Quantity whole; raw byte-for-byte expected strings. `difftest` gains `-raw`: with `-battery`, each engine's raw answer per case, before `threeWayValue` |

**T4 three-engine run** (`go run . -battery batteries/negative-zero/battery.tsv
-java ../build/validator/validator_cli-6.10.2.jar -jobs 2 -raw -v`, validator
6.10.2, fhirpath.js 5.2.0 in its default JSON-number mode; R4 and R5 answered
alike on every row). Answers per row as `engine | fhirpath.js | validator`:

| Expression (over) | This engine | fhirpath.js | validator 6.10.2 |
|---|---|---|---|
| `(-0.0)`, `(-0.00)`, `(-(-0.0))`, `(-(0.00))` `.toString()` | `0.0`, `0.00`, `0.0`, `0.00` | `0` each | `0.0`, `0.00`, `0.0`, `0.00` |
| `iif(true, -0.00, 1)`, `(1).aggregate($total, -0.00)` | `0.00` | `0` | `0.00` |
| `(-0)` Integer | `0` | `0` | `0` |
| `(-(0.00).sum())` | `0` | `0` | refused (`Error evaluating FHIRPath expression.`) |
| `(-(0.00 - 0.00))` (C2) | `0` | `0` | `0.00` |
| `(-0.0 'mg')` | `0.0 'mg'` | `0 'mg'` | `0.0 'mg'` |
| `(-0.5)` | `-0.5` | `-0.5` | `-0.5` |
| resource decimal `-0.0`, `-0`, `-0.00`, `0.00` as written | `-0.0`, `-0`, `-0.00`, `0.00` | `0` each | `-0.0`, `-0`, `-0.00`, `0.00` |
| the same negated, double-negated, through `iif` | `0.0`, `0`, `0.00`, `0.00` | refused (`Unary - can only be applied to a number or Quantity`) | `0.0`, `0`, `0.00`, `0.00` (R4 too: C1's unmeasured case) |
| Quantity `value.value` as written / negated | as the resource decimal / unsigned | `0` / refused | as the resource decimal / unsigned |
| the whole Quantity | `0.0 'mg'`, `0 'mg'`, `0.00 'mg'`, `0.00 'mg'` | `0 'mg'` each | same as this engine |

This engine equals the validator on 74 of 78 rows (37 of 39 expressions); the
two differing expressions are the negated `sum()` (validator refuses) and
`-(0.00 - 0.00)` (C2, validator `0.00`). fhirpath.js equals this engine on five
expressions only (`(-0)`, the negated `sum()`, `-(0.00 - 0.00)`, `(-0.5)`, the
`-0` Quantity whole) because JSON-number mode loses every spelling (JS-8,
JS-16). Its precise-decimal mode, probed in round 2, is not in this battery.

**Mutations** (scratch copy under the session scratchpad, `cd copy || exit`,
targeted suites only: `conformance` T1/T2/T5, root `decimal_settings_test.go`,
`corpusdiff` T3 with `-short`, `difftest` T4):

| M | Mutant | Killed by |
|---|---|---|
| M1 | status quo: `Negate()` signs a zero (the zero branch off) | T1 by route, T1 API, `TestResultsDoNotDependOnTheDecimalLibrarysSettings`, T3, T4 |
| M2 | `Negate()` drops the sign of non-zero values too | T1 by route (`(-1.5)`), T1 API, T4 |
| M3 | places dropped (`0.00` negates to `0`) | T1 by route, T1 API, settings pin, T3, T4 |
| M4 | the sign stripped from written zeros too (`String()`) | T1 by route, T1 API, T5 (`-0.00` kept), T3, T4 |
| M5 | only the literal path fixed (`Negate()` as before; the unary minus over a literal post-processed) | T1 by route (double negation, `iif`, resource), T1 API, T3, T4 |
| M6 | `-+0.00` kept (only `-` handled: `TrimPrefix`) | T1 API (`+0.00` negates to `0.00`); the corpus and the route rows carry no `+` |
| M7 | the corpus rewrite skipped (`hasZeroNumber` always false) | T3 (exact evaluated set, 0 of 2/2/3) and `TestHasZeroNumberFindsAZeroValue` |
| M8 | `precision()` of an unsigned zero with places changed (`LastPlace` plus one) | T1 by route (`(-0.0).precision()` 1, `(-0.00).precision()` 2) |
| M9 | `-raw` classifies pairs through `sameThreeWay` | `TestRawModeGroupsByExactAnswersAndPrintsEachOne` |
| M10 | `-raw` prints nothing (the printer disabled) | same test (the raw answers of both engines are asserted) |
| M11 | both evaluations of the signed rewrite removed from T3 | T3: the signed-read and signed-negation sets, each exactly the found zeros |
| M12 | a textless zero's scale reset to 0 in `Negate()` | T2: `(-(0.00 - 0.00)).precision()` 2, boundaries `-0.00500000` and `0.00500000` |
| M13 | the unpinned marker dropped from the raw rows | `TestRawLinesCarryTheJavaAnswerAndTheUnpinnedMark` |
| M14 | `Java:` printed although Java did not run | `TestRawModeGroupsByExactAnswersAndPrintsEachOne` |
| M15 | a plain subtraction's zero resets its scale to 0 | T2: `(0.00 - 0.00).precision()` 2 and its boundaries |
| M16 | `rawLine` back to `answer.text()` (comma-joined) | `TestRawLineTellsOneItemWithACommaFromTwo` |
| M17 | the raw summary blames an engine for a Java line holding a comma (round 3) | `TestRawSummaryDoesNotBlameAnEngineForAJavaLineHoldingAComma` |

All seventeen (M1-M8 and the reviews' M9-M17) fail at least one test (M8 first survived: it was aimed at
`ImplicitPrecision`, which `precision()` does not read; retargeted at
`LastPlace`, which it does, and killed).

**Records.** `docs/upstream-findings.md`: FP-11 fixed; the C2 note under FP-15
(FP-12 gives the cause). `CONFORMANCE.md`: "toString() of a negative zero", by
route, with the references' answers and refusals per input mode.


## 6. Code review round 1 (Codex, 2026-12-25)

Codex found no correctness regression in `Negate()` and reproduced the
validator's 74 of 78 rows. Six findings, all accepted:

| # | Finding | Severity | Resolution |
|---|---|---|---|
| 1 | `-raw` printed raw spellings but classified through `sameThreeWay` (26 "agreements" against 10 exact) | medium | `sameRaw`: with `-raw` the battery counts and groups by exact string equality; `TestSameRawTellsDecimalSpellingsApart` (`0.00` against `0`, `0.0` in Java's line) and `TestRawModeGroupsByExactAnswersAndPrintsEachOne` (fails with the flag off) |
| 2 | `Java: []` printed when Java never ran; the unpinned marker missing from raw rows | medium | `rawLine` leaves an absent engine out and leads each row with the marker; `TestRawLinesCarryTheJavaAnswerAndTheUnpinnedMark` and the no-Java assertion |
| 3 | T3 passed with both evaluations of the signed rewrite removed | medium | each successful evaluation is recorded by route and token; five route sets (original read, signed read, original negation, signed negation, double negation) are each exactly the found zeros, 2/2/3, every mode (M11) |
| 4 | a textless zero's scale reset to 0 in `Negate()` passed | medium | T2 pins `-(0.00 - 0.00)` and `(0.00 - 0.00)`: `precision()` 2, `lowBoundary()` `-0.00500000`, `highBoundary()` `0.00500000` (M12) |
| 5 | records: FP-11 unqualified; FP-15 and CONFORMANCE spoke of every computed zero | low | FP-11 qualified by route and fhirpath.js input mode; the subtraction renders `0` and retains scale 2 (rendering and scale described apart), not generalised (`(0.005).lowBoundary(2).toString()` is `0.00`, measured) |
| 6 | the API test did not apply the version's model; the short corpus test reads ~463 MiB before its byte filter | low | `ctx.SetModel(v.model)` on every API context. The corpus read: the walk needs every example (a zero can be anywhere), `-short` reads the same files as the full run; measured per version, R4 5,308 files in 1.9 s, R4B 2,842 in 1.7 s, R5 2,824 in 2.4 s (test total about 6 s, peak RSS about 120 MB); the guard (`hasZeroNumber`) skips the schema walk, not the read, and no cheaper exact filter exists |

**Gate.** `make check` rc 0, lint 0 issues in every module; T1-T5 green;
M1-M17 killed.

## 7. Code review round 2 (Codex, 2026-12-25)

Findings 1, 2, 3, 5 and 6 of round 1 confirmed fixed; two medium open, both
accepted:

| # | Finding | Resolution |
|---|---|---|
| 1 | plain `(0.00 - 0.00)` pinned `precision()` 2 but not its boundaries | T2 adds `lowBoundary()` `-0.00500000` and `highBoundary()` `0.00500000` for it (from the boundary rule: half a unit of the last place, 8 digits); M15 |
| 2 | `rawLine` joined items with commas: `["a, b"]` and `["a","b"]` both printed `[a, b]` | `rawText` writes each result list as a JSON array of strings, Java's line quoted as it came (`line "a, b"`), an error as its first line; `TestRawLineTellsOneItemWithACommaFromTwo` with exactly that pair; M16 |

**Gate.** `make check` rc 0, lint 0 issues; M1-M17 killed.

## 8. Code review round 3 (Codex, 2026-12-25) — did not converge

- Fixed: plain `(0.00 - 0.00)` boundaries (a scale-reset mutant fails in R4,
  R4B, R5); the raw printer's JSON arrays (comma-join mutant fails).
- **Open, medium (confirmed by reading `sameRaw`, `difftest/battery.go`):**
  Java answers as one comma-joined line, and `sameRaw` compares it with
  `strings.Join(results, ",")`, so a Java line `a,b` matches both `["a,b"]`
  and `["a","b"]`; `-raw` then reported "this engine alone differs" where the
  item counts show Go and Java agree (1) and fhirpath.js differs (2). Proposed
  fix: when the Java line matches two conflicting arrays, report Java's
  agreement as indeterminate (or compare counts when Java's count is known).
  Affects the `-raw` diagnostic only; no engine answer, and none of the 78
  negative-zero rows has a comma in a result.

## 8. Code review round 3 (Codex, 2026-12-25) — did not converge; fixed without a fourth round

One medium, in the comparison tool (`-raw`), not the engine: Java's answer is
one comma-joined line, so `a,b` matches Go `["a,b"]` and fhirpath.js
`["a","b"]` alike, and the summary said "this engine alone differs" though by
item count Go and Java agree (1) and fhirpath.js differs (2). The harness has
no Java item count, only the line.

User decision 2026-12-25: fix without a fourth round. **Resolution:**
`rawCompare` returns a second result, indeterminate, when Java's line equals the
other engine's joined items and holds a comma; `-raw` groups a case under
"Java's agreement is indeterminate (its line holds a comma)" when this engine
and fhirpath.js differ and Java matches either one so, and blames no engine; if
both engines wrote the same list, Java agrees as before.
`TestRawSummaryDoesNotBlameAnEngineForAJavaLineHoldingAComma` runs
`iif((-0.00).toString().length() > 1, 'a,b', ('a' | 'b'))` with stubbed answers
(`evaluateHereFn` is the injection point) and asserts the summary names no single
engine, and that equal lists still agree; M17 restores the old blame and fails.

**Gate.** `make check` rc 0, lint 0 issues; M1-M17 killed.

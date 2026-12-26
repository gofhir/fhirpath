# 043 — The precision of `~` between quantities (FP-45)

## 1. Problem and prior review

`~` between two quantities in different units converts to the less granular
unit (3.0.0) and rounds to the precision of the less precise operand. The
engine gives a converted value the precision it was written with in its own
unit (`finePlaces`, `types/quantity.go`): `200 'cm'` is "given to the
centimeter", two places in metres, so `2.4 'm' ~ 200 'cm'` compares `2.40`
with `2.00` and is false (CONFORMANCE.md, "`~` between two quantities").

**Specification.** 3.0.0, Equivalence: "`Quantity`: value comparison based on
decimal as described above, after conversion to the least granular unit", and
the Decimal rule above it: "values must be equal, comparison is done on values
rounded to the precision of the least precise operand. Trailing zeroes after
the decimal are ignored in determining precision." Quantity Equivalence
repeats it: "Once the units are the same, the values can be compared using
decimal equivalence: ... Trailing zeroes after the decimal are ignored in
determining precision (as described above)." The order is explicit: convert,
then compare the converted values as Decimals, trailing zeros carrying no
precision. `200 'cm'` is `2 'm'` once converted (`2.00`, zeros ignored), so
`2.4 'm' ~ 200 'cm'` rounds both to 0 places and is true. The parenthetical
"(using the least granular unit ensures that the precision of the converted
value is not artificially increased by the conversion...)" explains the
choice of unit; it does not add a precision of its own. 2.0.0 compared in the
most granular unit, with no rounding rule for quantities.

The worked examples (3.0.0) hold under both readings: `2.1 'cm' ~ 21 'mm'`,
`21 'mm' ~ 2 'cm'`, `4 'g' ~ 4000 'mg'` ("(4 ~ 4.000)"), `4 'g' ~ 4040 'mg'`
("(4 ~ 4.040)"), `1 '[in_i]' ~ 2.5 'cm'`, `23 'Cel' ~ 73.4 '[degF]'`,
`1 year ~ 11 months`. They are true here and stay true.

**References.** Probe `probe043` (30 expressions, R4 and R5 alike, 9 min 54 s;
scratchpad), this engine / fhirpath.js 5.2.0 / validator 6.10.2:

| Expression | here | js | Java | 3.0.0 read literally |
|---|---|---|---|---|
| `2.4 'm' ~ 200 'cm'` (both orders) | false | false | **true** | true |
| `1.1 'g' ~ 1000 'mg'` (both orders) | false | false | **true** | true (`1.1` ~ `1`, 0 places) |
| `4.041 'g' ~ 4040 'mg'` | false | false | **true** | true (`4.041` ~ `4.04`, 2 places) |
| `2.6 'm' ~ 200 'cm'`, `1.1 'g' ~ 1001 'mg'`, `4 'g' ~ 4600 'mg'` | false | false | false | false |
| `1 'm' ~ 140 'cm'` | true | false | true | true |
| `1.0 'm' ~ 140 'cm'` | true | false | **false** | true (`1.0` has 0 places) |
| `30 seconds ~ 1 minute`, `30 's' ~ 1 'min'` | true | false | false | true (`0.5` rounds to `1`) |
| `0.5 ~ 1`, `1.5 ~ 2`, `2.5 ~ 3` / `2.5 ~ 2` | true / false | same | same | same |
| the seven 3.0.0 examples | true | 4 false (2.0.0's unit) | true (2 errors) | true |

fhirpath.js follows 2.0.0 (the most granular unit), so it is no reference for
3.0.0's rule. The validator follows the literal reading on every row that
separates the two rules (`2.4 'm' ~ 200 'cm'`, `1.1 'g' ~ 1000 'mg'`,
`4.041 'g' ~ 4040 'mg'`), but contradicts its own Decimal rule twice: it
counts the trailing zero of `1.0 'm'`, and it answers `30 's' ~ 1 'min'`
false while `0.5 ~ 1` is true in all three engines.

**gofhir/server (frozen)** has no quantity equivalence. Nothing to take.

## 2. Plan

### Decisions

- **E1 (the text decides).** Each operand's precision is that of its value in
  the less granular unit, as a Decimal, trailing zeros ignored: the written
  value's places for the operand already in that unit (`1.0` → 0), and for
  the converted one the places of its exact converted value with trailing
  zeros dropped (`200 'cm'` → `2` → 0; `4040 'mg'` → `4.04` → 2;
  `1000 'mg'` → `1` → 0). A converted value that does not terminate
  (`11 months` → `0.91666…` year) has a precision of 34 places: 042's
  policy for a nonterminating exact conversion (D2), applied to the exact
  value, never the count of its rendered digits (`1 day` in years renders
  33 places). The text rounds a recurring value to the other
  operand's places (`1.2 / 1.8 ~ 0.67`, lines 3509–3510) but is silent on a
  cap; both references answer `1 'mo' ~ 0.08333333333333333333333333333333332
  'a'` true, as a 34-place cap does, and so does this engine's Decimal `~`
  over a recurring quotient. Taken from the references where the text is
  silent. Both values are rounded once, from the exact
  conversion (042 D3), half away from zero, signed: 3.0.0 `round()` ("a
  decimal value greater than or equal to 0.5 ... will round to 1 ... less
  than or equal to -0.5 ... will round to -1", line 2677), as the engine's
  Decimal `~` already does.
- **E2 (what changes, both ways).** The rule decides; the rows below are
  the ones measured, and T2 covers the rest. False → true where only the converted
  value's step made it precise: `2.4 'm' ~ 200 'cm'`, `1.1 'g' ~ 1000 'mg'`,
  `4.041 'g' ~ 4040 'mg'`, both orders (the validator's answers), and
  `1.501 'kg' ~ 1500 'g'` (true at tenths; CONFORMANCE.md:4166 records the
  validator false). True → false where the converted value repeats and the
  other operand is finer than the old step: `11 months ~ 0.919 years`
  (`11/12` rounds to `0.917`), true today in all three models. Pins to
  migrate: `equality_comparison_quantity_test.go:718–749` (metres,
  kilograms, hours, days, offset kelvins), `nested_quantity_equivalence_test.go:518–519`,
  `calendar_conversion_test.go:375–385` (zero, millikelvin),
  CONFORMANCE.md:4166, 4273, 4276. Also measured in round 2: true → false
  `1 '[in_i]' ~ 0.026 'm'` (`0.0254` → `0.025`; FHIR `referenceRange.low` and
  its range likewise), `273.1 'K' ~ 0 'Cel'` (`273.15` → `273.2`; the
  reverse stays true); false → true `8 'cm' ~ 3.15 '[in_i]'` (`400/127` →
  `3.15`), `12 'mo' ~ 1.4 years` (whole years). `!~` flips with each. The greedy nested example
  (`(1 'g' | 1.1 'g') ~ (1100 'mg' | 1.4 'g')`, `eval/operators.go:768`)
  stays false: `1 'g'` takes `1100 'mg'`, leaving `1.1 'g' ~ 1.4 'g'`,
  while the other ordering is true. Equivalence of collections is not order
  dependent (3.0.0), and a pairing exists for both (`1 'g'` with `1.4 'g'`,
  `1.1 'g'` with `1100 'mg'`): the greedy answer is a known deviation
  (recorded in CONFORMANCE.md as a limit; a new FP entry), not changed
  here. Tests document both orderings as the engine answers them, labelled
  as the known deviation, with the normative answer (true) in the comment.
- **E3 (unchanged).** The unit chosen (least granular; on a factor of 1 the
  left operand's), special units by their step (a degree Fahrenheit is 5/9
  of a kelvin), calendar against UCUM (`'a'`, `'mo'`), `=` and ordering, the
  equality index, `distinct()`/`in`/`contains` over Quantities (`=`
  based: Observation `200 cm` against `2.4 m` stays out of `in`, `contains`
  false, two distinct, pinned through the index), ties half away from zero;
  `inUnitOfStep` for calendar and affine direction and `unitStep` for
  arithmetic. Every caller reaches the rule through `Quantity.Equivalent`
  (`eval/operators.go`, `types/object.go`, `json_equivalent.go`,
  `typed_equivalent.go`); T1 covers each route. The index is exercised:
  32 distinct fillers before the quantity pair (`indexFrom = 32`).
- **E3b (recorded, out of scope).** A failed conversion (`1 'cm' ~ 1 's'`)
  answers false here, where 3.0.0 says empty ("If this process returns empty
  ... the result of the equivalence comparison is empty"): a new FP entry.
- **E4 (records).** FP-45 fixed; JAVA entries: `1.0 'm' ~ 140 'cm'` false
  (a trailing zero counted), `30 's' ~ 1 'min'` false (against its own
  `0.5 ~ 1`); CONFORMANCE.md row rewritten (the text's order, the rule-1
  reading). Release `fix:` with migration notes (`~` between quantities is
  true where only the converted value's trailing zeros made it false).

### Tests (expected values from E1 applied by hand, never from a run)

- **T1** (`conformance/`, R4, R4B, R5): §1's rows in both orders, the seven
  3.0.0 examples in both orders, plus written trailing zeros on either side
  (`2.40 'm' ~ 240 'cm'`, `1.00 'g' ~ 1001 'mg'`), negative values, zero,
  ties after conversion (`25 'mm' ~ 3 'cm'` true, `35 'mm' ~ 3 'cm'` false),
  a repeating conversion on either side, calendar and UCUM durations, special
  units, and Quantities from resources (FHIR Quantity) and the API. Each
  expected answer carries its derivation in a comment: unit, the two values,
  the two precisions, the rounded pair.
- **T1b:** negative ties (`-25 'mm' ~ -3 'cm'` true, `-35 'mm' ~ -3 'cm'`
  false), and Decimal ties with negatives, so the signed rule is pinned on
  its own. R4B included in every row.
- **T2 (property):** for generated pairs of mass and length units with
  values of 0–4 places, an independent `big.Rat` routine applies E1; the
  engine agrees, both orders.
- **T3 (nested):** complex values holding Quantities (`=` unchanged, `~`
  re-derived), the CONFORMANCE.md examples migrated with their derivation.
- **T4 (battery):** the probe rows committed as `quantity-equivalence`, R4 and
  R5, raw; expected answers written before the run; differences classified.
- **Migrations:** every pin E2 changes listed in §5 with old value, new value
  and the E1 derivation, before the assertion changes.

### Mutations

M1 the written precision of the converted value (the old rule). M2 trailing
zeros counted on the written operand (`1.0` → 1 place). M3 trailing zeros
counted on the converted value. M4 a repeating conversion given 34 places of
precision replaced by none (unbounded, the round-1 reading): `1 month ~
0.08333333333333333333333333333333332 years` (35 places) is true under E1
(34-place cap) and false under the mutant. M5 ties half even. M6 the more granular unit. M7 `max` instead
of `min` of the two precisions.

### Exit criterion

In R4, R4B and R5, `~` between quantities converts to the less granular unit
and compares the two values as Decimals, trailing zeros ignored, rounded once
to the less precise; the seven 3.0.0 examples and E2's rows hold in both
orders; `make check` green; T1–T4 green; M1–M7 killed.

### Out of scope

`=` and ordering between quantities; the Decimal `~` itself; FP-46 (log
units through float64).

## 3. Adversarial round 1 (Codex)

| # | Finding | Resolution |
|---|---|---|
| 1 | E1 overstates the text for repeating values and ties | Accepted: terminating values decided by the text; repeating values an implementation choice consistent with 042; ties cite `round()` (line 2677), negative ties pinned (T1b) |
| 2 | The migration goes both ways: `11 months ~ 0.919 years` turns false; more pins; CONFORMANCE.md:4166 | Accepted: E2 |
| 3 | The greedy nested example stays false; a test takes its expectation from the engine | Accepted: E2, T3 by hand |
| 4 | M7 impossible as written; M4 needs a reachable row | Accepted: M7 `max`, M4's row |
| 5 | Callers and the equality index | Accepted: E3 |
| 6 | Failed conversions answer false, the text says empty | Accepted as a record: E3b (out of scope) |

## 3b. Adversarial round 2 (Codex)

| # | Finding | Resolution |
|---|---|---|
| 1 | E2 misses changes both ways (`1 '[in_i]' ~ 0.026 'm'`, `273.1 'K' ~ 0 'Cel'`, `8 'cm' ~ 3.15 '[in_i]'`, `12 'mo' ~ 1.4 years`) | Accepted: E2 is the rule, rows added, `!~` included |
| 2 | The greedy nested answer violates order independence | Accepted as a known deviation (new FP), documented, not changed here |
| 3 | The precision cap of a repeating value: text silent, both references true at 34 places | Accepted: E1 takes the 34-place cap from the references; M4 inverted |
| 4 | The index is not exercised by two items | Accepted: 32 fillers |

## 3c. Adversarial round 3 (Codex): did not converge

Round-2 #1, #2 and #4 closed; M4 reachable. Two medium findings remain,
waiting for the user (no fourth round):

| # | Finding | Proposed change |
|---|---|---|
| F1 | E1's rationale for 34: the M4 row passes at 16 places too, and the Decimal `~` over a 16-place quotient differs (`(1 / 12) ~ 0.08333333333333331` true, `1 month ~ 0.08333333333333331 years` false under E1). "The precision of its written form" is ambiguous: `1 day` in years renders 33 places (`0.002739726027397260273972602739726`), so counting rendered digits makes `1 day ~ 0.0027397260273972602739726027397261 years` true, where E1 on the exact `1/365` at 34 places gives false | Attribute 34 to 042's conversion policy (34 places for a nonterminating exact conversion), not to the rendered text; pin both rows (the 16-place lower bound and the `1 day` row, false) |
| F2 | T3 still lets the engine set expectations: `conformance/nested_quantity_equivalence_test.go:276` takes `want = forward` when its oracle declines, and :496–506 compare nested with the engine's top level, including the migrating `1.1 'g' ~ 1000 'mg'` | Keep the symmetry and routing checks; give each migrated pair an independent E1 expectation at both levels |

## 4. User decision (2026-12-26)

Round 3 closed by the user without a fourth round: F1–F2 applied, plan
approved.

- **F1.** E1 now attributes the 34 places to 042's conversion policy on the
  exact value (above). T1 pins `1 month ~ 0.08333333333333331 years` false
  (the lower bound: a 16-place cap would answer true, as the Decimal
  `(1 / 12) ~ 0.08333333333333331` does under 041's 16-place quotient) and
  `1 day ~ 0.0027397260273972602739726027397261 years` false (exact `1/365`
  at 34 places is `…7260`; counting the 33 rendered digits would answer
  true).
- **F2.** In `conformance/nested_quantity_equivalence_test.go`, the fallback
  `want = forward` (line 276) and the comparison with the engine's top level
  (lines 496–506) keep their role as symmetry and routing checks, but every
  migrated pair (`1.1 'g' ~ 1000 'mg'` and E2's rows) gets an independent
  E1 expectation, written by hand, at both the top level and nested.

## 5. Implementation

### 5.1 The change

`types/quantity.go`: `Quantity.Equivalent` takes the converted value's precision
from its exact value (`granularity.convertedPlaces`, `exactPlaces`: the places of the
reduced fraction, no trailing zeroes; 34, 042's policy, where the denominator holds a
prime beyond 2 and 5) in place of the places the value was written with in its own unit
(`finePlaces`, `fineStep`). `fineStep` and `inverseOrder` are gone (nothing reads
them); `stepOf` stays, as `inUnitOfStep` orders the two units by it.

### 5.2 Assertions changed, recorded before each edit

Every new value is E1 applied by hand (unit; the two values and their places; the
precision, the minimum; the rounded pair, half away from zero).

| Where | Expression | Old | New | E1 derivation |
|---|---|---|---|---|
| `equality_comparison_quantity_test.go` `TestQuantityEquivalenceSpecExamples` | `2.4 'm' ~ 200 'cm'`, both orders | false | true | m; 2.4 (1), 200 cm = 2 m (0); 0 places; 2 vs 2 |
| same | `1.501 'kg' ~ 1500 'g'`, both orders | false | true | kg; 1.501 (3), 1500 g = 1.5 kg (1); 1 place; 1.5 vs 1.5 |
| same | `1.01 'h' ~ 60 'min'`, both orders | false | true | h; 1.01 (2), 60 min = 1 h (0); 0 places; 1 vs 1 |
| same | `24 'h' ~ 1.4 'd'`, both orders | false | true | d; 1.4 (1), 24 h = 1 d (0); 0 places; 1 vs 1 |
| `equality_comparison_quantity_test.go` `TestQuantityEquivalenceTie` | `0.5 'K' ~ -272.15 'Cel'` | false | true | K, the left unit; 0.5 (1), -272.15 Cel = 1 K exactly (0); 0 places; round(0.5) = 1 vs 1 (the old comment's 0.85 was a slip: -272.15 + 273.15 = 1) |
| `conformance/calendar_conversion_test.go` `TestAStepBelowTheSmallestDecimalStillSetsThePrecision`, renamed `...DoesNotSetThePrecision` (new rows added: `0.6 'm' ~ 0 '10*-1000.mm'` false, `-273.1 'Cel' ~ 0 '10*-1000.mK'` false, `0 'mK' ~ -273.149 'Cel'` true) | `0.4 'm' ~ 0 'mm'` and `0 'mm' ~ 0.4 'm'` | false | true | m; 0.4 (1), 0 mm = 0 m (0); 0 places; round(0.4) = 0 vs 0 |
| same | `0.4 'm' ~ 0 '10*-1000.m'`, `0.4 'm' ~ 0 '10*-1000.mm'`, `0 '10*-1000.mm' ~ 0.4 'm'` | false | true | the same: a zero is 0 m exactly, no places, whatever its unit's step |
| same | R4b: `-273.149 'Cel' ~ 0 '10*-1000.mK'`, the other order, and `-273.149 'Cel' ~ 0 'mK'` | false | true | Cel; -273.149 (3), 0 of that unit = 0 K = -273.15 Cel exactly (2); 2 places; round(-273.149, 2) = -273.15 vs -273.15 (the 042 rows tracked the written precision of a zero; the symmetry they protect holds: both orders agree) |
| `conformance/nested_quantity_equivalence_test.go` `TestNestedQuantityEquivalenceFollowsTheTopLevel` | literal `1.1 'g' ~ 1000 'mg'`, both orders | false | true | g; 1.1 (1), 1000 mg = 1 g (0); 0 places; 1 vs 1 |
| same file, the oracle `nqeEquivalent` | pairs in different units it left undecided | no expectation (`want = forward`, the engine's own answer) | E1 by hand (F2) | `nqeEquivalent` applies E1 with `big.Rat`; `decided` is gone, so nothing takes its expectation from the engine |
| same, pairs table | each pair gets its own expectation at the top level and nested (`1.1 g ~ 1000 mg` true, `1 g ~ 1400 mg` true: g; 1 (0), 1.4 (1); 0 places; 1 vs 1) | only equal to the top level | by hand | derivations in the table's `why` |
| `types/calendar_conversion_test.go` `TestTheOrderOfAStepComesFromTheRational` | the `inverseOrder` loop | 4 rows | removed | the function had no caller left (it ordered `fineStep`); `stepOf`'s rows stay |

### 5.3 Tests (written first, from E1 by hand)

- `conformance/quantity_equivalence_precision_test.go`: T1 (`TestQuantityEquivalencePrecisionRows`: about 75 rows in both
  orders and with `!~`, R4, R4B and R5, each with its derivation: unit, the two values and places, the
  precision, the rounded pair; §1's rows, E2's both ways, F1's two 34-place rows and the 16-place lower
  bound, the seven 3.0.0 examples, written trailing zeros, negatives, zero, ties, calendar and UCUM
  durations, special units, the same unit), T1 resources (`...FromResources`: Observation
  `valueQuantity` against `referenceRange.low` and literals, R4, R4B, R5), T1 API (`...FromTheAPI`:
  `types.Quantity` variables and `Quantity.Equivalent`), T1 index (`...KeepsEqualityAndTheIndex`: 32
  fillers before the pair; `=`, `in`, `contains` and `distinct()` unchanged, `~` of the collections
  follows E1), T1b (`TestDecimalEquivalenceTiesWithNegatives`), T2 (`...MatchesAnIndependentRoutine`: a
  `big.Rat` routine over mass and length units, 28 values of 0 to 4 places, 37,000 evaluations, both
  orders), and the greedy pairing's two orderings as the engine answers them, labelled as the known
  deviation with the normative answer in the comment (`TestKnownDeviationGreedyPairingOfCollections`, top level and nested).
- T3: `conformance/nested_quantity_equivalence_test.go`: the oracle now applies E1 (the pairs it left out
  are decided, so `want = forward` is gone) and every migrated pair has its own expectation at both the top
  level and nested (13 pairs).
- T4: `difftest/batteries/quantity-equivalence/battery.tsv` (30 expressions, 60 rows, R4 and R5) and
  `difftest/quantity_equivalence_test.go` (the expected answers, written before the run).

### 5.4 Mutations (scratch copy, `types/quantity.go`; the affected tests only)

| Mutant | Killed by |
|---|---|
| M1 the written precision of the converted value (old rule, rebuilt from the value ratio) | `TestQuantityEquivalencePrecisionRows`, `TestQuantityEquivalenceSpecExamples`, `TestNestedQuantityEquivalence*` |
| M2 trailing zeros counted on the written operand (`max(0, -exponent)`) | `TestQuantityEquivalencePrecisionRows` (`1.0 'm' ~ 140 'cm'`, `1.00 'g' ~ 1001 'mg'`, `1.0 g` rows), `TestQuantityEquivalenceSpecExamples` |
| M3 trailing zeros counted on the converted value (`-exponent` of it; a converted value is written without trailing zeroes, the written operand of one unit is not, so it bites there) | `TestQuantityEquivalencePrecisionRows` (the same-unit rows `1.4 'g' ~ 1.0 'g'`, `0.01 'g' ~ 0.000 'g'`), `TestQuantityEquivalenceSpecExamples` |
| M4 a repeating conversion with no cap | `TestQuantityEquivalencePrecisionRows` (`1 month ~ 0.08333333333333333333333333333333332 years`) |
| M5 ties half even | `TestQuantityEquivalencePrecisionRows` (`25 'mm' ~ 3 'cm'`, `-25 'mm'`), `TestQuantityEquivalenceTie` |
| M6 the more granular unit | `TestQuantityEquivalencePrecisionRows`, `TestQuantityEquivalenceSpecExamples`, `TestAStepBelow...` |
| M7 `max` of the two precisions | `TestQuantityEquivalencePrecisionRows`, `TestCalendarDurationEquivalence` |

All seven killed, each by a test that carries a hand-derived expectation.

### 5.5 T4, three-engine run

`cd difftest && HL7_VALIDATOR_JAR=../build/validator/validator_cli-6.10.2.jar go run . -battery
batteries/quantity-equivalence/battery.tsv -jobs 2 -raw -v` (validator 6.10.2, fhirpath.js 5.2.0; 60
rows, about 10 minutes; output in the scratchpad, `battery043.txt`). R4 and R5 answered alike on every row.
This engine equals the expected answers on all 30 expressions (the Go test, byte for byte, written before
the run). Per expression (here / fhirpath.js / validator):

| Class | Expressions | Answers | Record |
|---|---|---|---|
| The three agree (9) | `0.5 ~ 1`, `2.5 ~ 2`, `2.5 ~ 3`, `2.6 'm' ~ 200 'cm'`, `1.1 'g' ~ 1001 'mg'`, `4 'g' ~ 4600 'mg'`, `2.1 'cm' ~ 21 'mm'`, `1 '[in_i]' ~ 2.5 'cm'`, `8 'cm' ~ 3.15 '[in_i]'` | true, false, true, false, false, false, true, true, true | none |
| fhirpath.js false (2.0.0's most granular unit); here and the validator true (9) | `2.4 'm' ~ 200 'cm'` and its reverse, `1 'm' ~ 140 'cm'`, `1.1 'g' ~ 1000 'mg'` and its reverse, `4.041 'g' ~ 4040 'mg'`, `4 'g' ~ 4040 'mg'` and its reverse, `21 'mm' ~ 2 'cm'` | true here and in the validator, false in fhirpath.js | FP-45 fixed; fhirpath.js follows 2.0.0 (JS-17) |
| this engine alone, the text (4) | `1.0 'm' ~ 140 'cm'`, `30 seconds ~ 1 minute`, `30 's' ~ 1 'min'`, `1.501 'kg' ~ 1500 'g'` | true here, false in fhirpath.js and in the validator | JAVA-30, JAVA-31, JAVA-32 |
| the validator agrees, fhirpath.js differs (1) | `1 '[in_i]' ~ 0.026 'm'` | false here and in the validator (0.0254 rounds to 0.025 at three places), true in fhirpath.js | 2.0.0's unit (JS-17) |
| the validator ends the evaluation (7) | `23 'Cel' ~ 73.4 '[degF]'` (true / true), `1 year ~ 11 months` (true / false), `0.919 years ~ 11 months` (false / true), `273.1 'K' ~ 0 'Cel'` (false / false), `0 'Cel' ~ 273.1 'K'` (true / false), `12 'mo' ~ 1.4 years` (true / false), `1 month ~ 0.08333333333333331 years` (false / true) | here / fhirpath.js | JAVA-29, JAVA-32 |

Every row where this engine differs from a reference is the reading of 3.0.0 (the validator, where it
agrees, follows the literal reading on the rows that separate the two rules, as §1 measured); none is a
defect of this engine.

### 5.6 Cost

`BenchmarkQuantityCompare{Linear,Affine,Calendar}Equivalent`, medians of 10 runs against HEAD in a scratch
copy: `4 'g' ~ 4040 'mg'` 1.08 to 1.30 µs (54 to 51 allocations), `1.5 'Cel' ~ 274.6 'K'` 2.69 to 3.12 µs
(146 to 147), `1 year ~ 1 'a'` 406 to 341 ns (13 to 11). The precision is one exact multiplication and
comparison; the cost of the rounded conversion (042) is unchanged. Recorded in CONFORMANCE.md.

### 5.7 Records

`docs/upstream-findings.md`: FP-45 fixed; FP-47 (a failed conversion answers false, the text says empty:
E3b), FP-48 (the greedy pairing); JAVA-30 (`1.0 'm' ~ 140 'cm'`), JAVA-31 (`30 's' ~ 1 'min'`), JAVA-32
(`1.501 'kg' ~ 1500 'g'`; errors on temperatures and calendar pairs); JAVA-29's status updated.
`CONFORMANCE.md`: the `~` between two quantities row rewritten, the validator row (the second table)
updated, D3's pointer fixed in both copies of the section (the file carries the section twice from before
this plan, lines 2619 to 3087 and 3672 to 4252; only the second has the tables). Not touched:
`CHANGELOG.md`.

Not touched: `eval/operators.go` (the greedy pairing, out of scope).

## 6. Code review round 1 (Codex)

| # | Finding | Resolution |
|---|---|---|
| 1 (high) | `convertedPlaces` capped a verified exact result at 34 places: `1e-35 'm' ~ 2e-33 'cm'` was true | Fixed: an exact quotient that ends keeps its significant places, uncapped. Pinned by `TestQuantityEquivalencePrecisionOfAnExactQuotientHasNoCap` (35, 999 and 1000 places, with a same-value control each, both orders and `!~`; 1e-35 m vs 2e-35 m: 1 vs 2 at 35 places, false) |
| 2 (high) | A terminating quotient classified as repeating through the rendered decimal: `1e-1000 'm' ~ 1e-1000 'cm'` was true | Fixed: where the written value is not the quotient, termination is read from the reduced fraction (`exactPlaces`: only the factors 2 and 5, places = the larger exponent); the quotient is rounded once. By hand under E1 and 042's bounds: 1e-1000 cm is 1e-1002 m, which ends but is below what a Decimal holds; m; 1e-1000 (1000 places), 1e-1002 (1002); 1000 places; 1e-1000 vs round(1e-1002, 1000) = 0: false, both orders. CONFORMANCE.md's `~` row says so |
| 3 (medium) | The resource and nested tests missed the directional E2 rows; reversing the operands for a left FHIR Quantity object survived | `TestQuantityEquivalencePrecisionFromResources` now has `fwd` and `rev` (an Observation value against `referenceRange.low` and a literal): `273.1 K ~ 0 Cel` false forward, true reverse; `0.026 m` against `1 [in_i]` false both; `3.15 [in_i]` against `8 cm` true both. `TestNestedQuantityEquivalenceKeepsTheDirection` does the same for nested children (single child and array of one) |
| 4 (medium) | The index test accepted an index that misses every Quantity | Positive control: 32 distinct fillers plus `2 'm'` and `200 'cm'` give `distinct().count()` 33, and `2 'm' in (...)` true |
| 5 (low) | `granularity.fine` unread; the `convertedPlaces` comment in English; FP-47 on `!~`; "was false" on `1 g ~ 1400 mg` | `fine` removed; comments in Spanish; FP-47 says the incompatible `!~` returns true; the nested row no longer says "was false" (it was true on main) |

Cost, after the fix (`BenchmarkQuantityCompare{Linear,Affine,Calendar}Equivalent`): 0.98 to 1.10 µs, 2.3 to 2.7 µs, 336 to 366 ns; 51, 147 and 11 allocations. The terminating cases never leave the fast path, so nothing changes against §5.6.

### Mutations, again (scratch copy, the affected tests only)

M1 to M7 (M1 is now "the converted value never limits the precision", since `fine` is gone: it makes `2.4 'm' ~ 200 'cm'` false as the old rule did) plus M8 (the cap back on the exact path), M9 (termination read from the rendered value: 34 whenever the written value is not the quotient), M10 (operands reversed for a left FHIR Quantity object, `eval/operators.go`), M11 (an index key that writes the value and not the unit). All eleven killed: M1 to M7 as in §5.4 plus `...HasNoCap`, M8 and M9 by `TestQuantityEquivalencePrecisionOfAnExactQuotientHasNoCap`, M10 by `...FromResources`, M11 by `...KeepsEqualityAndTheIndex`.

## 7. Code review round 2 (Codex)

| # | Finding | Resolution |
|---|---|---|
| 1 (high) | Cost: `exactPlaces` stripped the factors 2 and 5 of the denominator one at a time | `big.Rat.FloatPrec()` gives the places of a terminating quotient and says whether it terminates; the places are clamped to `DecimalDigits` before narrowing to `int32` (no precision of the other operand exceeds it). Test `TestQuantityEquivalencePrecisionOfAHugeDenominatorIsBounded` (m divided n times by `10*1000`, n = 1, 4, 16; answers by hand: true, false, false; a bound of 8 MB and 20 ms per comparison) and `BenchmarkQuantityEquivalentAcrossAHugeUnit` |
| 2 (medium) | The model-aware nested direction was untested (`shapedQuantities`, `types/typed_equivalent.go`) | `TestQuantityEquivalenceDirectionOfModelTypedExtensionChildren`: two `Extension.valueQuantity` children in R4, R4B and R5; `273.1 K` and `0 Cel` false forward, true in reverse, with the inch/metre and centimetre rows |
| 3 (medium) | A rendered-zero shortcut survived | `TestQuantityEquivalencePrecisionOfARoundedZeroAndATerminatingCalendarValue`, both signs, both orders and `!~`, literals exact: `1e-1000 seconds ~ 1e-1000 minutes` true (minute, 1000 places; 1e-1000/60 min repeats, 34 places; precision 34; 0 vs 0); `(60 + 3e-1000) seconds ~ (1 + 1e-36) minutes` false (36 places; the conversion is 1 + 5e-1002, terminates, 1002 places; precision 36; 1.000...001 vs 1). My derivation agrees with the expected values |

### Cost, before and after (`n = 16`: 10^-16000 m, `1e-1000 'm' ~ 1 'm/10*1000/...'`)

| | time | allocated |
|---|---|---|
| before (the factor loop) | 325 ms (181 ms in the one-shot probe) | 135.8 MB |
| after (`FloatPrec`) | 0.25 ms | 170 KB |

n = 1 (10^-1000 m): 149 µs, 228 KB, 2084 allocations (the terminating value is written in 1000 places); n = 4: 41 µs, 47 KB.
The ordinary rows are unchanged: `4 'g' ~ 4040 'mg'` 0.98 to 1.29 µs, 51 allocations; a temperature 2.4 to 4.2 µs (noisy), 147; a year against `'a'` 356 ns, 11.

### Mutations (scratch copy; the affected tests only)

M1 to M11 as in §5.4 and §6, plus M12 (operands reversed in `shapedQuantities`), M13 (the factor loop back in place of `FloatPrec`), M14 (the rendered-zero shortcut: 1000 places for a rounded zero, 34 for every other inexact rendering), M15 (the clamp at 34 instead of `DecimalDigits`). All fifteen killed: M12 by the Extension test, M13 by the cost bound, M14 by the calendar regression, M15 by `...HasNoCap`, `...HugeDenominatorIsBounded` and the calendar regression.

## 8. Code review round 3 (Codex): did not converge

Round-2 findings closed (mutants: `shapedQuantities` reversal, rendered-zero
shortcut and a 34-place clamp all fail; `FloatPrec()` gives `(3, true)` for
`-0.125`, `(0, true)` for zero, `(1002, true)` for ±10^-1002). One medium
finding, in a test: the 20 ms `NsPerOp` bound counts CPU wait under CI load.
The allocation bound alone kills the factor-loop mutant (139 MB against
170 KB). Applied without a fourth round, as the user said to continue
(2026-12-26): the timing assertion removed, timing left to
`BenchmarkQuantityEquivalentAcrossAHugeUnit`.

# 031: comparing quantities through non-linear UCUM units (FP-33)

## 1. Prior review (2026-12-07)

**The defect.** When two quantities have different units, the engine converts
the right operand into the left one's unit (`internal/ucum.Convert`). For a
unit whose UCUM conversion is not a multiplication (`[pH]`, `B`, `Np`,
`B[W]`, `dB[V]`, `%[slope]`, `[p'diop]`) the library has no rational form
(`ErrNotRational`) and the float path converts. `[pH]` decreases as
concentration grows, so the order depends on which operand is converted.
Measured on f785427 (scratchpad `fp33/p/main.go`):

| Expression | Here | Why |
|---|---|---|
| `0.05 'mol/L' < 1 '[pH]'` | true | 1 pH becomes 0.1 mol/L |
| `1 '[pH]' > 0.05 'mol/L'` | false | 0.05 mol/L becomes 1.30 pH |
| `1 '[pH]' = 0.1 'mol/L'` | false | 0.1 mol/L becomes 0.9999999999999998 pH |
| `1 '[pH]'.toQuantity('mol/L')` | 0.1 mol/L | |
| `45 'deg'.toQuantity('%[slope]')` | 99.99999999999997 %[slope] | float `tan` |

**Specification** (FHIRPath 3.0.0, Comparison; Quantity Equality):
- Comparison: "When quantity units are different the quantities must be
  converted to the same unit, or a common unit before comparison. … Once the
  units are the same, the values can be compared using simple decimal
  comparison".
- Equality: "Any commensurable target unit may be chosen, since trailing zeroes
  after the decimal point are ignored when comparing the resulting decimal
  values".

Both passages assume that the choice of unit does not matter. That holds for
multiplications and for increasing conversions (`B`, `Np`, `%[slope]`), up to
float rounding. It fails for a decreasing one (`[pH]`): pH order is the
reverse of concentration order. So the text does not define the order between
`[pH]` and `mol/L`. This is a limitation of the specification, to report to
HL7 (skill rule 4), not a defect of `gofhir/ucum`.

**Three engines** (fhirpath.js 5.2.0, HL7 validator 6.10.2; battery of 240
expressions × R4 and R5 over 15 pairs, scratchpad `fp33/battery.tsv`,
`three-v.txt`). R4 and R5 answer alike. 134 of 240 agree.
- **Java treats these units as linear (JAVA-21):** `1 '[pH]' = 1 'mol/L'`,
  `1 'B' = 1 'Np'`, `1 'B[W]' = 1 'B[kW]'` are true; `2 '[pH]' = 0.01 'mol/L'`
  is false. 90 rows where Java alone differs. Not followed.
- **fhirpath.js has the same asymmetry (JS-13):** `1 '[pH]' > 1 'mol/L'` and
  `1 'mol/L' > 1 '[pH]'` are both true there, as here.
- **Where this engine alone differs (8 rows), float rounding decides:**
  `1 '[pH]' = 0.1 'mol/L'` (both references true, here false), and
  `45 'deg' = 100 '%[slope]'` (both false, here true).
- `[hp_X]` and the other homeopathic potencies (also decreasing) are not known
  to the UCUM library here: every comparison is empty. Unchanged.

**gofhir/server (frozen).** Compares quantities through this engine.

## 2. Decision D1 (the user's)

How to order two quantities of different units when either unit converts
through a non-linear function:

- **A. Always in the canonical unit** (mol/L, rad, `1`). Antisymmetric, and
  physically right: `1 '[pH]' < 1 'mol/L'`. But same-unit `[pH]` order stays
  by value as the text requires (`1 '[pH]' < 2 '[pH]'`), so a chain closes in
  a cycle: `1 '[pH]' < 2 '[pH]'`, `2 '[pH]' < 0.05 'mol/L'`,
  `0.05 'mol/L' < 1 '[pH]'`.
- **B. Always in the non-linear unit** (pH space). Antisymmetric and
  consistent with same-unit order, but inverts the physical order:
  `1 '[pH]' > 0.5 'mol/L'` is true although 0.1 mol/L < 0.5 mol/L.
- **C (recommended). Order empty when the units differ and either converts
  through a decreasing function; equality decided in the canonical unit.**
  The text leaves that order undefined, and empty is what it prescribes when
  conversion does not settle a comparison. Equality is the same in any unit
  for a one-to-one conversion, so `1 '[pH]' = 0.1 'mol/L'` becomes true, as
  both references answer. Increasing non-linear units (`B`, `Np`, `B[W]`,
  `%[slope]`, `[p'diop]`) are ordered in the canonical unit, where order agrees
  with their own.

Under every option, equality and order through the float path need a stated
rounding: decided in plan step 2, measured over the battery.

**The user chose C (2026-12-07).**

## 3. Plan (superseded by §5 after adversarial round 1)

### Where the code changes

`types.Quantity.compareExact` (`types/quantity.go`, its last branch) is the
one place a non-rational pair is decided: today it converts the right operand
into the left one's unit through `valueIn` and the library's float path. `=`
(`Equal`), the order (`Compare`) and `~` (`Equivalent`, through
`inLessGranularByPoints`) reach it. `EqualityIndex` gives a non-linear unit no
key (`ucum.Canonical` returns `errNotALine`), so `|`, `distinct()`, `in` and
`contains` compare such items with `=` one by one and follow it unchanged.

### Scope

1. **Both operands into the canonical unit.** For a pair where either unit has
   no rational conversion, each value is expressed in the canonical unit
   through the library: the exact `CanonicalRat` where the unit is linear,
   the float `Canonical` where it is not. The left operand is no longer
   special.
2. **Direction from the library, not from a list.** A new
   `internal/ucum.Decreasing(code)` reports whether the unit's canonical value
   falls as its own value rises, measured with the library's `Canonical` at
   two values and cached per unit, as `Step` is. No unit is named in
   production code (rule 5). UCUM's special functions are monotonic, so two
   points settle it; a unit for which they do not (equal values) is treated
   as decreasing, which only empties answers.
3. **Order.** Different units, either decreasing: `<`, `<=`, `>`, `>=` are
   empty (`Compare` reports the pair as not comparable). Otherwise the two
   canonical values are compared.
4. **Rounding.** A float canonical value is known to about 15 significant
   digits. Both canonical values are rounded to 15 significant digits before
   comparing, so `1 '[pH]' = 0.1 'mol/L'` and `45 'deg' = 100 '%[slope]'` are
   equal, and order agrees with `=` (equal values are neither `<` nor `>`).
   The digit count is checked against every pair of the battery before it is
   fixed.
5. **Equality and equivalence.** `=` is true when the rounded canonical values
   are equal, for decreasing and increasing units alike: a one-to-one
   conversion preserves equality whichever unit is chosen. `~` decides as `=`
   for these pairs (no granularity exists on a non-linear scale), and
   documents it.
6. **Same unit.** Two quantities in the same unit compare by value, as today
   and as the text requires.
7. **Unchanged:** `toQuantity()` (its float result), arithmetic (special units
   already refuse it), linear and affine units, calendar durations.

### Out of scope

- The homeopathic potencies (`[hp_X]` …): the UCUM library here does not
  convert them; every comparison stays empty.
- A `Decreasing` or monotonic-direction API in `gofhir/ucum`: proposed to the
  user as UC-2 (an improvement, not a defect); not needed for this increment.

### Exit criterion

- For every pair in the battery and both directions: `a < b` iff `b > a`,
  `a = b` iff `b = a`, `a <= b` iff `b >= a`; order empty whenever the units
  differ and either is decreasing; `=` agrees with `|` (one item iff equal).
- Over R4, R4B, R5 and no model, the same answers (conformance module).
- The battery moves into the repo (`difftest/batteries/log-unit-comparison/`)
  with a README classifying each divergence from fhirpath.js and Java, each
  with its reason (JS-13, JAVA-21, or the text).
- `make check` green; `corpusdiff` against main shows no differences (no
  official example uses these units in a comparison, to be confirmed).

### Tests (step 5, written before the code)

- **Properties** over all pairs from a set of quantities in `[pH]`, `mol/L`,
  `nmol/L`, `B`, `dB`, `Np`, `1`, `B[W]`, `W`, `B[kW]`, `dB[V]`, `V`,
  `%[slope]`, `deg`, `rad`, `[p'diop]`: antisymmetry, symmetry of `=`,
  `=` consistent with `<=` and `>=`, transitivity of `<` among comparable
  pairs, and `=` consistent with `|`, `distinct()`, `in`.
- **Hand cases** with expected values from the UCUM definitions (`[pH]` =
  -lg of mol/L; `B` = lg of `1`; `%[slope]` = 100·tan): `1 '[pH]' = 0.1 'mol/L'`
  true, `1 '[pH]' < 1 'mol/L'` empty, `1 'B' = 10 '1'` true, `1 'B' < 20 '1'`
  true, `20 '1' > 1 'B'` true, `100 '%[slope]' = 45 'deg'` true, and the
  rows of section 1.
- **Same-unit order** unchanged (`1 '[pH]' < 2 '[pH]'` true).
- **No change** for linear, affine and calendar pairs: the existing
  quantity batteries and conformance tests stay green.

### Mutations (step 7)

Left operand converted again; `Decreasing` always false; always true; no
rounding; rounding to 16 or 14 digits (to see that the battery decides the
count); order not emptied for decreasing; `~` left on the old path.

### Dependencies

None.

## 4. Adversarial round 1 (Codex, 2026-12-07)

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| A1 | high | Rounding to 15 digits breaks transitivity of `=`: `1 'B' = 10 '1'` and `1 'B' = 10.00000000000001 '1'`, but the two linear values differ (024 made `=` transitive) | **Accepted** (follows from §3.4 and §3.6). No rounding contract can keep `=` transitive across exact same-unit values |
| A2 | high | Float64 does not guarantee 15 digits: `10^300.12…` agrees to 12 digits; `10^-323` is subnormal, `10^-324` underflows | **Accepted** (the library exponentiates a float, `special.go:269-274`) |
| A3 | high | Two samples cannot prove monotonicity: `[m/s2/Hz^(1/2)]` converts by squaring, non-monotonic over negatives | **Accepted, verified** (`sqrtHandler`, `special.go:296-305`; `-1 '[m/s2/Hz^(1/2)]' < 2 'm2/s4/Hz'` is true today) |
| A4 | high | `~` goes through `inLessGranular`, not `compareExact`; making it `=` has no basis in the equivalence text | **Accepted, verified** (`types/quantity.go:273-281`) |
| A5 | med. | "Empty for decreasing" is not mandated by the text: `1 '[pH]'` converts to `0.1 'mol/L'` | **Accepted.** Presented as a documented support limitation, with the HL7 clarification |
| A6 | med. | `sort()`, `min()`/`max()` and `comparable()` consume the order; not in the exit criteria | **Accepted** |
| A7 | med. | The homeopathic codes are `[hp'_X]` …, which the library converts (decreasing) | **Accepted** |
| A8 | med. | Literal-only battery; FHIR Quantities from resources (code, unit, comparator) not exercised; R4B missing | **Accepted** |
| A9 | med. | Mutations miss false equality, transitivity, domain and overflow; arithmetic and boundaries uncharacterized | **Accepted** |

A1 to A4 remove the numeric basis of option C as written: a float comparison
across a non-linear conversion cannot keep `=` transitive, and two samples
cannot tell its direction. The decision goes back to the user (§5).

## 5. Decision D2 and the revised plan (2026-12-07)

**The user chose: no comparison across units when either is non-linear.**
Two quantities in different units, where the library reports that one of the
conversions has no rational form (`ErrNotRational`: the logarithmic, `tan` and
square-root scales), are treated as incommensurable. This is a documented
support limitation (A5): FHIRPath 3.0.0 lets an implementation that cannot
convert return empty ("Implementations that do NOT support UCUM unit
conversion may return empty ({ }) for calculations involving quantities with
different units"), and the text leaves the order through a decreasing
conversion undefined (§1).

### Behavior

The pair answers as two incommensurable units answer today (measured on
f785427 with `1 'cm'` against `1 's'`):

| Operation | Answer |
|---|---|
| `=`, `!=`, `<`, `<=`, `>`, `>=` | empty |
| `~` | false; `!~` true |
| `\|`, `union()`, `distinct()` | both items kept |
| `in`, `contains` | false (as `=` is never true) |
| `sort()` | error, as for `cm` against `s` |
| `min()`, `max()` | empty |
| `comparable()` | false (today true for `[pH]` against `mol/L`) |

Same unit (`1 '[pH]' < 2 '[pH]'`) compares by value, unchanged.
`toQuantity()`, same-unit arithmetic (`1 '[pH]' + 1 '[pH]'`) and boundaries
are unchanged, and pinned by regression tests (A9).

Which units are non-linear comes from the library's own error for the pair,
as today (`ucum.NotRational`); no unit is named in production code and no
direction is measured (A3 no longer applies). No rounding is introduced
(A1, A2 no longer apply).

### Where the code changes

- `types.Quantity.compareExact` (`types/quantity.go`, the non-rational
  branch): report the pair as not comparable instead of converting through
  `valueIn`.
- `inLessGranularByPoints` (`types/quantity.go:353-360`), the path of `~`
  (A4): its non-rational fallback stops converting, so `~` is false.
- `comparable()` (`funcs/quantity.go:49`): false for such a pair.
- Anything else reaching `valueIn` with a non-rational pair is found by
  `grep` and listed in step 5; `toQuantity()` keeps converting.

### Exit criterion

- Every operation in the table above, over every cross-unit pair of the
  battery in both directions, answers as stated; same-unit pairs as before.
- The same over FHIR Quantities read from resources in R4, R4B and R5 (code,
  unit, missing code, `system` not UCUM, a `comparator`, profile types such as
  `SimpleQuantity`, A8), and with no model.
- The homeopathic codes `[hp'_X]`, `[hp'_C]`, `[hp'_M]`, `[hp'_Q]` (A7) and
  `[m/s2/Hz^(1/2)]` (A3) included.
- The battery moves into the repo (`difftest/batteries/log-unit-comparison/`)
  with a README that classifies each divergence from fhirpath.js and Java
  (JS-13, JAVA-21, or this limitation), run over R4 and R5.
- `make check` green; `corpusdiff` against main shows no differences.

### Tests (step 5, before the code)

- Expected values come from the table above (the rule), not from running the
  code.
- Properties over all cross-unit pairs: every order operator empty, `=` empty,
  `~` false, `|` keeps both. These answers make antisymmetry and
  transitivity hold trivially; the test checks them anyway.
- Regression: linear, affine (`Cel`, `[degF]`) and calendar pairs unchanged
  (existing quantity batteries and conformance tests); same-unit non-linear
  order, arithmetic, `toQuantity()` and boundaries unchanged.

### Mutations (step 7)

Restore the float conversion in `compareExact`; in `inLessGranularByPoints`;
`comparable()` left true; a non-rational pair treated as linear (`Factor`
path); `|` keyed so it merges the pair.

### Specification and other libraries

- A draft observation to HL7 (the text assumes the target unit does not
  matter; it does through `[pH]` and the other decreasing scales). Published
  only with the user's approval.
- JS-13 and JAVA-21 logged. UC-2 (a direction or monotonicity API in
  `gofhir/ucum`) is not needed and is dropped.

## 6. Adversarial round 2 (Codex, 2026-12-07)

Codex could not run Go in its sandbox; the claims below were probed here on
f785427 (scratchpad `fp33/p/main.go`).

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| A2-1 | high | `=` chooses empty or false through `Quantity.Comparable` (`eval/operators.go:708-717`); changing only `funcs/quantity.go` leaves `=` false | **Accepted, verified.** The rule lives in `Quantity.Comparable`, which `=`, order, `~`, `comparable()`, `min()`/`max()` and `sort()` all consult |
| A2-2 | high | `~` reaches `ucum.Step` before the changed fallback; `Step` measures `B` against `dB` through floats | **Accepted, verified:** `1 'B' ~ 10 'dB'`, `1 'B' = 10 'dB'` and `1 'B' < 20 'dB'` are true today. `Equivalent` checks `Comparable` before granularity |
| A2-3 | med. | The 3.0.0 equivalence text (STU) gives empty, not false, when conversion yields empty | **Accepted as documented.** This engine already answers `1 'cm' ~ 1 's'` false; D2 pairs follow the engine's incommensurable path, and CONFORMANCE.md records both. Changing `~` for incommensurable units is out of scope |
| A2-4 | med. | "Same unit" compares raw strings; `[pH]{x}` and `([pH])` denote the same scale | **Accepted, verified, and a defect today:** `1 '[pH]' = 1 '[pH]{x}'` is false while `1 '[pH]' < 2 '[pH]{x}'` is true and `~` true. Rule: for a D2 pair, units equal once UCUM annotations (`{…}`, which carry no meaning) are removed compare by value. Redundant parentheses stay a documented loss |
| A2-5 | med. | Battery mixes rejected pairs and linear controls; collection operations unspecified; `EqualityIndex` only keys from 32 items | **Accepted.** Battery split; `intersect`, `exclude`, `subsetOf`, `in`, `contains` specified; collection tests below and above 32 items; mutations added (guard bypassed in `Equivalent`, affine pair over-rejected) |
| A2-6 | low | A6, A8, A9 only claimed | **Accepted.** Closed only with recorded results in step 7 |

### Amendments to §5

- **The predicate.** A pair is a D2 pair when its unit strings differ after
  removing annotations and `ucum.ConvertRat` reports `NotRational` for it.
  `Quantity.Comparable` returns false for it; `Equivalent` asks `Comparable`
  before measuring granularity; `compareExact` returns `ErrIncompatibleUnits`
  for it. Affine pairs (`Cel`, `[degF]`, `K`) convert as rationals and are not
  D2 pairs.
- **Annotations.** `[pH]` against `[pH]{x}` compares by value in every
  operator.
- **Collections.** `intersect()` and `exclude()` treat a D2 pair as unequal,
  `subsetOf()`/`supersetOf()` likewise; tested with 2 and with 40 items.

## 7. Adversarial round 3 (Codex, 2026-12-07, last)

Codex read the code without running it; A3-1 and A3-3 were checked here.

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| A3-1 | med. | `numberAgainstOverflow` (`eval/operators.go:66-85`) uses `Comparable` to tell another dimension from an unknown overflow | **Accepted, verified.** `Comparable` stays dimensional; a new `Quantity.Decidable(other)` (dimensional and not a D2 pair) is what `quantityPairVerdict`, `Compare`, `Equivalent` and `comparable()` consult |
| A3-2 | med. | `ConvertRat` per comparison is uncached; `quantityPairVerdict` asks twice | **Accepted.** The D2 classification of a unit pair is cached in `internal/ucum`, bounded, as `Factor` and `Step` are; linear, affine and calendar comparisons benchmarked against main before acceptance |
| A3-3 | med. | A guard at the entry of `Equivalent` would make `1 year ~ 1 'a'` false | **Accepted, verified** (`types/quantity.go:269-280`). The guard goes after the calendar translation; both directions pinned |
| A3-4 | med. | §5's tests still say every cross-unit pair is rejected; the promised mutations are missing | **Accepted.** Tests in three groups below; mutations added |
| A3-5 | low | Annotation removal has no parsing contract | **Accepted.** Only one trailing annotation is removed (rule below); every other annotated form stays a D2 pair, a documented loss |

### Amendments to §5 and §6 (final)

- **`Decidable`.** `Comparable` keeps its meaning (same dimension). D2 lives
  in `Decidable`, so the overflow classification and its tests do not move.
- **Annotation rule.** A unit ending in one `{…}` whose content has no `{`,
  `}`, `[` or `]`, preceded by a non-empty unit, has that suffix removed when
  deciding whether a D2 pair is in the same unit. `{tbl}` alone and
  `10*3{cells}` are untouched by D2 (they are linear).
- **Tests, three groups, each with its own expectation:**
  1. D2 pairs (different scales, one non-linear, both directions): the table
     of §5.
  2. Same scale written with a trailing annotation (`[pH]` against
     `[pH]{x}`, `B` against `B{y}`): compare by value in every operator.
  3. Controls (linear, affine `Cel`/`[degF]`/`K`, calendar, `1 year ~ 1 'a'`
     both ways, overflow against `B`): unchanged from main.
- **Mutations added:** the `Equivalent` guard bypassed; the guard placed
  before the calendar translation; an affine pair classified as D2;
  `Decidable` used in `numberAgainstOverflow`; the cache returning another
  pair's answer.

Round 3 left four medium findings, all resolved in the text above; by the
three-round cap the plan goes to the user without a fourth round.

## 8. Implementation and validation (steps 5-7, 2026-12-10)

Plan approved by the user on 2026-12-10. Implemented by a Sonnet subagent;
verified here.

- **Code.** `internal/ucum`: `Undecidable(from, to)` (the library's
  `NotRational` for the pair, cached under the bound `Factor` keeps) and
  `SameScale` (the §7 annotation rule). `types.Quantity.Decidable`;
  `Equivalent` guard after the calendar translation; `inLessGranularByPoints`
  and `compareExact` no longer convert through floats. `quantityPairVerdict`
  and `comparable()` use `Decidable`; `numberAgainstOverflow` keeps
  `Comparable`.
- **Tests first.** With main's production code, `TestLogUnitPairsAreUndecided`,
  `TestLogUnitSameScaleWithAnnotation`, `TestLogUnitFHIRQuantities` and
  `TestLogUnitCollections` fail (checked here); the control tests pass on
  both.
- **Existing tests changed.** `1 'B' ~ 10 '1'` (`TestQuantityEquivalenceTie`)
  and `1 'B' ~ 14 '1'` (FP-26 symmetry) were true and are now false both ways:
  `B` against `'1'` is a D2 pair. For the same reason `2 = 2 'B'` (a number
  read as `'1'`) is empty.
- **Not D2, already undecided.** `[p'diop]` against `%[slope]` or `deg`,
  `[hp'_X]` against `[hp'_C]`, `[hp'_M]` against `[hp'_Q]` are not
  `Comparable` in the library; they stay in the tests as regressions.
- **Battery.** `difftest/batteries/log-unit-comparison/` (`battery.tsv` D2
  pairs, `same-scale.tsv`, `controls.tsv`), its README classifying every
  divergence (this limitation, JS-13/JS-12, JAVA-21).
- **corpusdiff** against main: no differing answers over R4, R4B and R5.
- **Benchmarks** (main against branch, `quantity_decidable_bench_test.go`):
  linear, affine and calendar comparison within noise; +1 allocation per `=`
  (the cache key); `1 '[pH]' = 1 'mol/L'` about 58 % faster.

### Mutations (step 7)

Script `mut.py` over a copy, each mutant run against `./types`,
`./internal/ucum`, `./eval`, `./funcs`, the root package and `conformance`.

| Mutant | Result |
|---|---|
| M1 float fallback restored in `compareExact` | killed |
| M2 float conversion restored in `inLessGranularByPoints` | survives: equivalent, the `Equivalent` guard keeps D2 pairs out (M5 is killed); only same-scale pairs reach it, where the value does not change |
| M3 `comparable()` uses `Comparable` | killed |
| M4 non-rational treated as linear | killed |
| M5 `Equivalent` guard bypassed | killed |
| M6 guard before the calendar translation | survives: equivalent, calendar words map to linear UCUM codes, so no pair with one is ever `NotRational` |
| M7 affine pair classified D2 | killed |
| M8 `Decidable` in `numberAgainstOverflow` | survived first: `TestLogUnitOverflowAgainstBel` compared two quantities and never reached it. Rewritten (a number against an overflowing `B` and `m` quantity, same answers on main and branch); killed |
| M9 cache key ignores the target unit | killed |
| M10 equality index keys non-rational units by value | killed |
| M11 annotation rule disabled | killed |
| M12 annotation rule strips any braces | killed |
| M13 calendar exclusion in `noRationalForm` dropped | survives: equivalent, a shortcut (as M6) |
| M14 `quantityPairVerdict` uses `Comparable` | killed |

`make check` green after the last change (2026-12-10).

## 9. Code review (step 8)

### Round 1 (Codex, 2026-12-10)

Codex could not run Go in its sandbox; both findings were reproduced here
before the fix and pinned by tests that failed.

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| R1 | med. | Same-scale equivalence reached `valueIn` whenever `Step` succeeded; on the square-root scale the conversion loses the sign | **Confirmed:** `(-1 '[m/s2/Hz^(1/2)]') ~ (-1 '[m/s2/Hz^(1/2)]{x}')` was false, `1` against `-1{x}` true. `inLessGranularByPoints` checks `SameScale` before `Step`. Tests with negative values on the square-root, `[pH]` and `B` scales |
| R2 | med. | `withoutAnnotation` took the last `{`, so `B{x{y}` stripped to `B{x`, against §7 (an annotation with a brace inside stays) | **Confirmed:** `1 'B{x{y}' = 1 'B{x{z}'` was true and `\|` kept one item. The prefix before the stripped annotation must have balanced braces. `B{x{y}` against `B{x{z}` added to the D2 pairs; `m{a}.B{x}` against `m{a}.B` stays the same scale |

Mutations rerun in full: M2 now targets the same-scale shortcut and is
killed; M15 (the brace balance check ignored) added and killed. 13 killed,
M6 and M13 equivalent as before. `make check` green.

### Round 2 (Codex, 2026-12-10)

Codex could not run Go (its sandbox refused a build cache); both findings
reproduced here with tests that failed before the fix.

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| R3 | med. | `Undecidable` keyed its verdict `"d2\x00"+from+"\x00"+to` in the map `Factor` shares, so `Factor("d2", "m\x00cm")` after `Undecidable("m", "cm")` returned `(nil, nil)` | **Confirmed in the package** (not reachable through FHIRPath: `Comparable` rejects such units first). `Step`'s `"step\x00…"` key had the same collision on main. The three caches now key by `pairKey{kind, from, to}`; `TestCachesDoNotCollide`. One allocation fewer per linear comparison; times within noise |
| R4 | low | The brace check compared counts, not order: `B}{x{y}` stripped to `B}{x` | **Confirmed** (`SameScale("B}{x{y}", "B}{x{z}")` was true; not reachable through FHIRPath, the units are invalid). `bracesClosed` scans the prefix in order |

Mutations rerun in full (17): M7, M9 and M15 moved to the new code; M16 (the
verdict cache under the factor kind) and M17 (brace order ignored) added. 15
killed, M6 and M13 equivalent. `make check` green.

### Round 3 (Codex, 2026-12-10, last)

Converged: no finding of medium or higher severity. Codex ran Go this round
(root `go test ./...`, `go test -race ./internal/ucum -count=5`, the
conformance `TestLogUnit` tests) and checked that every read and write of the
shared map uses `pairKey` and that the bound accounting holds under
concurrency.

## 10. Closing (step 9, 2026-12-10)

- `make check` green after the last code change.
- Mutations: 17, 15 killed, 2 equivalent (§8, §9).
- Pending, with the user's approval only: the HL7 observation (§5); commit,
  PR and merge.

## 11. Draft HL7 observation (Jira, FHIRPath; not published)

Quotes checked against the pinned FHIRPath 3.0.0 text
(`conformance/testdata/spec-cases/SPEC_SOURCES`, HL7/FHIRPath@c95ad83,
`input/pages/index.md`). To be filed by the user at jira.hl7.org, only with
the user's approval.

**Summary.** Quantity comparison across a non-linear UCUM unit depends on the
target unit; the text says the choice does not matter.

**Specification sections.** Quantity Equality; Comparison (STU paragraph);
Unit conversions.

**Text in question.**

- Quantity Equality: "When the units are different the quantity values must
  be converted to the same unit, or a common unit before comparison. Any
  commensurable target unit may be chosen, since trailing zeroes after the
  decimal point are ignored when comparing the resulting decimal values".
- Comparison: "When quantity units are different the quantities must be
  converted to the same unit, or a common unit before comparison." and "Once
  the units are the same, the values can be compared using simple decimal
  comparison".

**Problem.** Both passages assume that the target unit does not change the
result. That holds when the conversion is a multiplication (`'cm'`, `'m'`) or
an increasing function, but UCUM also defines units whose conversion is a
decreasing function, such as `[pH]` (−log10 of the molar concentration) and
the homeopathic potencies (`[hp'_X]`…). Through a decreasing function the
order of the values is reversed, so the answer depends on which operand is
converted:

| Expression | Convert the right operand to the left unit | Convert the left operand to the right unit |
|---|---|---|
| `1 '[pH]' > 0.05 'mol/L'` | 0.05 mol/L = 1.30 pH: **false** | 1 pH = 0.1 mol/L: **true** |
| `0.05 'mol/L' < 1 '[pH]'` | 1 pH = 0.1 mol/L: **true** | 0.05 mol/L = 1.30 pH: **false** |

The logarithmic (`B`, `Np`, `B[W]`, `dB`…), tangent (`%[slope]`) and
square-root scales have the same issue in a weaker form: their conversion is
not a multiplication, so it is done in floating point, and equality depends on
rounding (`1 '[pH]' = 0.1 'mol/L'` gives false when 0.1 mol/L converts to
0.9999999999999998 pH).

**Implementations differ.** Measured on R4 and R5 over 240 expressions:

- fhirpath.js 5.2.0 converts one operand and shows the asymmetry above:
  `1 '[pH]' > 1 'mol/L'` and `1 'mol/L' > 1 '[pH]'` are both true.
- The HL7 Java validator 6.10.2 treats these units as linear factors:
  `1 '[pH]' = 1 'mol/L'` and `1 'B' = 1 'Np'` are true.
- A third implementation returns empty for any comparison between two
  different units when either conversion is non-linear, relying on "Implementations that do NOT
  support UCUM unit conversion may return empty ({ }) for calculations
  involving quantities with different units".

**Proposed resolution.** Add to Quantity Equality, Comparison and
Equivalence:

> When the conversion between the two units is not linear (UCUM units defined
> through a function, such as `[pH]`, `B`, `Np` or `%[slope]`), the result of
> comparing quantities in different units is not defined by this
> specification, and implementations SHALL return empty (`{ }`). Quantities
> in the same unit compare by their values.

An alternative is to define the comparison through the UCUM canonical
(base) unit, which fixes the direction, and to say how to handle the
floating-point rounding of the non-linear functions; this would need
implementations to share a rule for rounding.

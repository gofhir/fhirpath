# 053 — The unit of a Quantity product or quotient (#319)

**Status:** three adversarial rounds, none converged, all resolved (§8 to §10). Approved by the user on 2027-01-01 with D1 (a), D2 and D3 as recommended, without a fourth round.

Branches `chore/ucum-4.7` (step A) and `fix/quantity-units` (step B), from 182fc4b (v1.17.0), brought to main after v1.17.1. Written as plan 050, a number another plan took first.

## 1. Problem

`*` and `/` between Quantities convert and write units in a way the text does not:

| Expression | Text | v1.17.0 |
|---|---|---|
| `120 'm' / 60 's'` | `2 'm/s'` | `2 'm.s-1'` |
| `60 / 1 's'` | `60 '/s'` | `60 's-1'` |
| `1 '/m' * 1 '/cm'` | `100 '/m2'` | `0.01 'cm-2'` |
| `1 'km/g' * 1 'm/mg'` | `1 'km2/g2'` | `1 'm2.mg-2'` |
| `10 'mg/mL' * 5 'L'` | `50 'mg.L/mL'`, by the rule | `50000 'mg'` |
| `1000 '[IU]' / 10 'mL'` | `100 '[IU]/mL'`, by the rule | `100000000 '[IU].m-3'` |

The results are equal as Quantities; `.value` and `.unit` are not.

## 2. Text

FHIRPath, `input/pages/index.md` of HL7/FHIRPath, "Quantity multiplication and division" (FHIR-58137, HL7/FHIRPath#32, last changed 2026-11-19; unpublished, for 3.1.0):

1. "If the complete operand units are commensurable, convert the quantity values to the most granular of those units before combining them. Compare the complete units, including any exponents and denominators, rather than comparing individual unit atoms. If the conversion factor is 1, use the unit of the left operand."
2. "Compose the units by adding the exponents of matching unit atoms for multiplication, or subtracting the denominator's exponents from the numerator's exponents for division. Remove atoms whose resulting exponent is zero. If no atoms remain, use the UCUM default unit `'1'`."
3. "Multiply or divide the values after any conversion to obtain the result value."

"Preserve the operand units, after any required conversion, when composing the result unit; do not replace them with UCUM base units merely to canonicalize the result."

Also: "Attempting to operate on quantities with invalid or "special" units will result in empty", and calendar units are empty. The published 3.0.0 already has `2 'm/s'` and `60 '/s'`.

On a number beside a Quantity, the note under `*`, on "mixed type parameters": the number becomes a Quantity of unit `'1'`, which "effectively makes the operation a simple decimal multiplication of the 2 values, and returns a Quantity with the same unit as the Quantity argument". Under `/`: "`60 's' / 2 // 30 's'` ; simple division of the integer value", and `60 / 1 's'` is `60 '/s'`; the note there says only that the number becomes a Quantity. Rule 1 and the note under `*` disagree when the other unit is commensurable with `'1'` (`%`, `mol`, `{tablet}`): for `2 * 50 '%'`, the note gives `100 '%'` and the rule `10000 '%2'` (D1).

Not in the text: how several denominators are written, and whether annotations survive.

cqframework/cql-tests#161 asks whether the per-atom rule was the one intended. This plan follows the text as merged.

## 3. Two steps, two pull requests, one release

### Step A: gofhir/ucum v4.3.0 to v4.7.0

`UnitComposer` (ucum#136, requested for this) is in v4.7.0. It needs Go 1.26, the oldest release supported; `go.mod` goes from 1.24.1 to 1.26. gofhir/cql is on 1.27 and gofhir/server on 1.26.

Measured on a copy: the packages of the engine and the conformance harness change only here:

| Change | Cause | What is done |
|---|---|---|
| `-1000 'B'` in `'1'` is empty, and was `10^-1000`; the same for `-999.5 'B'` and `[pH]` 1000 and 999.5 | ucum 4.3.2 reports a result beyond float64 as `ErrOutOfRange`; it gave 0, which `exponentialLoss` resolves | `ConvertExact` takes `ErrOutOfRange` to `exponentialLoss` too, where the value was lost below. Lost above, it is `ErrNotFinite`, as an infinite value already is, and not `ErrUnderflow`, which `~` reads as a small value. A loss that `exponentialLoss` cannot resolve, as `-4000 'dB'` in `'1'`, is empty; v1.17.0 answered a wrong `0` |
| `2 'm' * 3 '0'` is empty, and was `0 'm'` | ucum 4.6.5 rejects `0` in place of a unit (UCUM §8) | Correct. Closes the known loss FP-51; its tests and records change |

| `2 'rad'` in `'%[slope]'` is empty, and was `-218.5…` | ucum 4.4.6: an angle out of the domain of the tangent | Correct |
| `1 '[pi]1000' * 1 '[IU]'` is empty, and was a number of 500 digits | `combined` asks the library for a float64 product, which is now `ErrOutOfRange` | Nothing in this step: step B stops using that product. The two steps go in one release |

Before the PR: an old-against-new run over the conversion, comparison and product batteries, with every difference explained by an entry of the ucum changelog (last digits of logarithmic and temperature scales; codes now rejected, such as braces or spaces inside an annotation).

### Step B: the rule of the text

Only `combined` in `internal/ucum` changes, and it gets shorter:

1. Each unit is divided by itself with `ComposeQuotient`, which gives `'1'` for any valid unit, and an error for an invalid one or one with a special atom, `Cel/min` too: empty. It is looked at before any conversion, which could replace it: `1 'K/min' / 1 'Cel/min'`. It writes no long code, so `'m1000.m1000'` by `'/m1000'` is still `'m1000'`.
2. An operand in `'1'` is a number, and nothing is converted (D1). `MultiplyQuantity` and `DivideQuantity` already do so, except for `'1'` divided by a unit.
3. Otherwise `IsComparable` decides. An error (a code that is invalid or too large to expand) is an error, and empty. `false` without an error: nothing is converted.
4. Commensurable: `f = Factor(left, right)`, how much of `right` one `left` is. `f > 1`: `right` is the finer, and both operands are read in it. `f < 1`, or `f = 1`: in `left`.
5. The unit is `ComposeProduct` or `ComposeQuotient` of the two units after step 4. `ErrNotComposable` is empty. ucum keeps the numbers of a unit, so where no atom is left the code can be a number: `1 '2.m' * 1 '/m'` is `'2'`. The text says `'1'` there, so that number goes into the factor: `2 '1'`.
6. The factor of the values is `f` for a quotient, and `max(f, 1/f)` for a product; 1 if nothing was converted. It is exact, and `CanonicalRat` is no longer needed here. `1/f` is a new rational: the one of `Factor` is shared.

`Factor` now takes units from every product, so it applies the size bound `combined` has (`maxFactorBits`), and not only the count. A pair with no factor, `Cel` with `K`, has none to measure, and its error is kept as today.

The writing of values (`significant`) does not change.

Consequences:

| Expression | v1.17.0 | New | Why |
|---|---|---|---|
| `7 'kcal' / 3 'kJ'` | `2.33… 'kcal.kJ-1'` | `9.76… '1'` | commensurable, so converted |
| `1 'L' * 1 'dm3'` | `1 'L.dm3'` | `1 'L2'` | factor 1, left unit |
| `1 'mg/kg' / 1 'd'` | `1 'mg.kg-1.d-1'` | `1 'mg/(kg.d)'` | notation of ucum 4.7.0 |
| `1 / 4 'mmol'` | `0.25 'mmol-1'` | `0.25 '/mmol'` | D1 |
| `50 '%' * 2 'mol'` | `100 '%.mol'` | `6.02…E27 '%2'` | UCUM defines `mol` as a number, so it is commensurable with `%` |
| `1 'K/min' / 1 'Cel/min'` | `1 '1'` | empty | `Cel` is special |
| `6 'Cel/min' * 2 'min'` | `12 'K'` | empty | `Cel` is special |
| `1 'm999' * 1 'm2'` | a code that does not read back | empty | the exponent is over UCUM's limit here |

## 4. Out of scope

- `~`, `=`, `+`, `-`, and how a literal is read.
- The shortcut of `'1'` does not check the other unit: `2 * 3 'xyz'` is `6 'xyz'`, and the text says empty for an invalid unit. As in v1.17.0; recorded as a finding of its own.
- Logarithmic conversions beyond float64 that v1.17.0 already loses: `400 'B'` in `'1'` is empty, and is 10^400; `-323.6 'B'` has one significant digit; `2E-323 'dB'` in `'B'` is `0`. No product uses them. Recorded as a finding of its own.
- Annotations: `10 '{score}' / 2 'h'` is `5 '/h'`, as v1.17.0 loses it. Keeping them belongs to gofhir/ucum.

## 5. Decisions

- **D1. An operand in `'1'` beside a unit commensurable with it** (`%`, `mol`, `{tablet}`). With any other unit both readings agree, but for a unit that is not reduced, which (a) leaves as written: `6 'm.s/s' / 2` is `3 'm.s/s'`, and by rule 2 `3 'm'`.

  | Expression | Said by the text | (a) `'1'` is a number that scales | (b) Rule 1, but where the note speaks |
  |---|---|---|---|
  | `2 * 50 '%'` | the note: same unit as the Quantity | `100 '%'` | `100 '%'` |
  | `50 '%' / 2` | rule 1, by the letter | `25 '%'` | `0.25 '1'` |
  | `1 / 4 'mmol'` | rule 1, by the letter | `0.25 '/mmol'` | `4.15…E-22 '1'` |
  | `2 '1' * 50 '%'` | rule 1, by the letter | `100 '%'` | `10000 '%2'` |

  (a) is what v1.17.0 answers, but for the notation. It extends the note of `*` to `/` and to a written `'1'`, which the note does not say: under `/` it departs from the letter of a text not yet published, though not from the quantity, since `25 '%' = 0.25 '1'`. The published 3.0.0 has no rule on this. (b) makes `2 * X` and `2 '1' * X` differ, where the note says the first is the second.

  Recommended: (a), recorded in `CONFORMANCE.md` as a decision and not as the text, and changed if HL7 answers otherwise. The question is sent to HL7 once the user approves the message.
- **D2. Minimum Go 1.26.** It reaches every consumer of the library. Recommended: yes, in a minor version, as ucum did.
- **D3. Two pull requests and one release,** so that a difference is attributed to the library or to the rule. Recommended: yes.

## 6. Tests, first

1. Every example of the text in §2, value and unit, by hand, for the three FHIR versions.
2. The rows of §1 and §3, by hand. Both operand orders, where the unit differs by the tie rule.
3. Property over the ucum-common codes, sampled, both operators: the canonical value of the result is the product or quotient of the operands' canonical values, computed with `CanonicalRat`, which the new code does not use. The values are chosen so that the result ends; one that does not end is compared with the expected rational rounded once; the unit reads back; and commensurable operands give a unit made of only one operand's atoms.
4. `(a * b) / b = a` and `a * b = b * a`, as Quantities, for results that end and a divisor that is not zero. Negative and zero values.
   Units written by hand for: ties in both orders, `%` with `mol`, `rad` with `%` (not commensurable: UCUM gives `rad` its own dimension), `[IU]` with `[iU]`, annotations, `'1'` on either side with `%`, `mol`, a calendar unit and `Cel`, a special unit that a tie would replace, a unit too large to expand divided by itself, `'m1000.m1000'` by `'/m1000'`, and units that leave only a number (`'2.m'` by `'/m'`, `'m'` by `'100.m'`).
5. The existing tests whose unit changes only in notation (`m.s-1` to `m/s`) are changed by hand and listed.
6. The lost logarithmic values: below, above, and one that is not resolved; `~` with each; the angle out of domain; the unit `0`; that `Factor` does not keep a factor over the bound, and that it keeps the error of a pair with none. The fixture of `TestCombinedKeepsABoundedCache` becomes `'[pi]300'` by `'%'`: with `'[IU]'` nothing is converted any more, and its factor is 1.
7. Against fhirpath.js and the Java engine, in `difftest`, each difference classified.
8. Cost: the benchmark of plan 048, no slower for a pair in the cache.
9. Mutations: finer and coarser swapped; the tie to the right; the factor not applied, or inverted; comparing atoms; the special unit looked at after converting; an error of `IsComparable` read as `false`; `'1'` converted; the quotient composed as a product; `ErrNotComposable` ignored; `ErrOutOfRange` always an error, and always a zero.

## 7. Exit

The rows of §1 give the text's column; `make check`, `make conformance` and the harness green; no official case lost; `CONFORMANCE.md` rewritten where it describes the per-atom rule and `60 's-1'`; FP-51 closed.

## 8. Adversarial round 1 (Codex, 2027-01-01): did not converge

Codex could not run Go. Findings 1, 2, 4 and 6 were run here on v1.17.0 with ucum 4.3.0 and 4.7.0; 3 and 5 were read in the code.

| # | Severity | Finding | Resolution |
|---|---|---|---|
| 1 | high | A tie could replace a special unit before it was seen | **Accepted** (step B.1) |
| 2 | high | The shortcut of `'1'` is not rule 1, and does not check the unit | **Accepted in part**: the text disagrees with itself, now D1. The unchecked unit is not new, and is recorded (§4) |
| 3 | high | Any error of `Factor` was read as not commensurable | **Accepted** (B.3) |
| 4 | high | Step A makes `1 '[pi]1000' * 1 '[IU]'` empty | **Accepted**: recorded (step A); solved by B, in the same release |
| 5 | high | `Factor` has no bound on size | **Accepted** (B) |
| 6 | medium | Range errors above, below and out of domain are not told apart | **Accepted** (step A) |
| 7 | medium | The oracle asked for exact values where the result is rounded | **Accepted** (tests 3 and 4) |

## 9. Adversarial round 2 (Codex, 2027-01-01): did not converge

Codex could not run Go; 1, 3 and 5 were run here, with both versions of ucum.

| # | Severity | Finding | Resolution |
|---|---|---|---|
| 1 | high | Composing an operand with `'1'` refuses `'m1000.m1000' * '/m1000'`, which has an answer | **Accepted**: the unit is divided by itself (B.1) |
| 2 | high | The note is only about mixed operands and multiplication; `rad` is not commensurable with `'1'` | **Accepted**: D1 says where (a) departs from the letter |
| 3 | high | `400 'B'` in `'1'` should be 10^400 | **Rejected here**: empty in v1.17.0 too, and not a product. Recorded (§4) |
| 4 | high | `2E-323 'dB'` in `'B'` should not be zero | **Rejected here**: the same in v1.17.0. Recorded (§4) |
| 5 | medium | `-323.6 'B'` keeps one digit | **Rejected here**: the same in v1.17.0. Recorded (§4) |
| 6 | medium | The size bound would read a nil factor | **Accepted** (B) |

## 10. Adversarial round 3 (Codex, 2027-01-01): did not converge; the user is asked

| # | Severity | Finding | Resolution |
|---|---|---|---|
| 1 | high | Where all atoms cancel, a number of the unit stays as the unit: `'2'` and not `'1'` | **Accepted** (B.5, tests) |
| 2 | medium | The shortcut of `'1'` leaves `'m.s/s'` unreduced | **Accepted** in the record of D1; as in v1.17.0 |
| 3 | medium | `1E-1000 'm' / 10` is `0 'm'` and should be empty | **Rejected here**: the same in v1.17.0, recorded as FP-40 |
| 4 | medium | The fixture of the cache bound no longer has a large factor | **Accepted** (tests) |

## 11. Implementation (2027-01-01) and code review

The rule was checked over every ordered pair of the 840 ucum-common codes, `*` and `/`: 1,411,200 results, no difference in value or unit from an oracle made of `CanonicalRat` and the composer, which uses neither `Factor` nor `IsComparable`.

### Round 1 (Codex, 2027-01-02): did not converge

Codex could not run Go. Findings 1, 2, 3 and 6 were run here, on the change and on v1.17.0; 4 and 5 were read.

| # | Severity | Finding | Resolution |
|---|---|---|---|
| 1 | high | `-1 'B'` in `10*-310`, which is 10^309, was `0`: every value nearer to zero is out of float64 too, and the double, which fits, was taken as proof of a zero | **Accepted** (step A): the direction is read in the canonical unit, and a value the library reports as lost is never zero |
| 2 | medium | `1 '1000000.1000000' * 1 '1000000.1000000'` is empty, and was 10^24 | **Accepted, not worked around**: the library refuses to read back its own number. Recorded as UC-3, with a test |
| 3 | high | `-1000000000 'B'` in `'1'` compares an integer of 10^9 digits | **Accepted** (step A), though v1.17.0 has it: the exponent decides |
| 4 | medium | The caches keep the whole string a unit was cut from | **Recorded** (FP-55): as in v1.17.0 |
| 5 | low | The property test does not look at the dimension | **Accepted** |
| 6 | low | `CONFORMANCE.md` says a special unit is always empty | **Accepted** |

The correction of 1 was compared, over 17,920 conversions to and from logarithmic, root and tangent scales, with the code before it and with v1.17.0. Against v1.17.0, in that sample, no value is lost but those ucum now refuses (a negative in a square root, an angle out of domain); a `0` that was wrong is now its value or empty. Last digits change both ways (ucum 4.4.x).

### Round 2 (Codex, 2027-01-02): did not converge

Codex could not run Go; all four were run here.

| # | Severity | Finding | Resolution |
|---|---|---|---|
| 1 | medium | `-400 'B'` in `10*-800`, 10^400, is reported as lost below | **Accepted**, as low: the answer is empty either way, and `~` is false either way. Told by the canonical value |
| 2 | medium | `1 '10*1000.m2/s4/Hz'` in a root scale is reported as lost below, after 2,150 conversions | **Accepted**, as 1: into a special unit the operand decides, with no search |
| 3 | medium | `0.006 'kB[uV]'` in `'B[mV]'` is `1.249…E-16`, and was 0 | **Recorded** (FP-53): a last digit of ucum's float64 path, accepted in step A; the text above said too much |
| 4 | low | `2 '1' / 3 'Cel'` is empty, and `CONFORMANCE.md` excepts any operand in `'1'` | **Accepted** |

### Round 3 (Codex, 2027-01-02, the last): did not converge, closed by the user

Codex could not run Go; both were run here, on the change and on v1.17.0. The user chose to correct the first, record the second and close without a fourth round.

| # | Severity | Finding | Resolution |
|---|---|---|---|
| 1 | medium | The direction of a lost value takes about 2,000 conversions for `1e308 'B'` in `'1'`: 2.3 ms, and 3.6 µs in v1.17.0 | **Accepted** (step A): the magnitude goes to one by square roots, about ten steps, 22 µs. Same answer as before over the 2,522 questions of the sweep that reach it, and the 17,920 conversions are unchanged. `TestTheDirectionOfALostValueTakesFewConversions` counts them |
| 2 | medium | `4e-324 'm2/s4/Hz'` in the root scale is 2.2228e-162, where it is 2e-162 | **Recorded** (FP-53): v1.17.0 answers the same |

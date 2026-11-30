# 027 — Membership and set operations decide as `=` does (FP-28)

Status: closed (step 9), 2026-11-30; code review converged in round 6 (§8). Plan approved by the user without round 3 (Codex usage limit). The user chose D1 A and D2 A (§2).
Measured with the scratchpad probe and two batteries (scratchpad `fp28/`,
fhirpath.js 5.2.0, HL7 validator 6.10.2, R4 and R5 alike); the batteries move to
`difftest/batteries/quantity-membership/` in step 7.

## 1. Prior review

### The finding

FP-28 (`docs/upstream-findings.md`, plan 026 A3): `=` reads two FHIR Quantities
as quantities, while `in`, `contains`, `distinct()` and `|` compare them as
objects, `id` included. It is wider than ids: over two lows `1 'mg'` and
`1000 'ug'`, with no id, `low = low'` is true and `low in low'` false. And it
breaks transitivity through a literal: `low in 1 'mg'` and `1 'mg' in low'` are
true, `low in low'` false.

Money has the same split: two Money of 10 and 10.0 USD with different ids are
equal under `=` (CONFORMANCE.md, "Two Money values compare under `=` by amount
and currency"), and `in` is false, `|` keeps both.

### What the code does

- `=` decides each pair in `equalPair` (`eval/operators.go`): temporals, then
  `quantityPairVerdict` (both sides read by `AsQuantity`, or a number against a
  quantity), then `itemsEqual`, which is `Value.Equal` or `MoneyEqual`.
- Every other operation that the text defines by `=` calls `Value.Equal`
  through `Collection.Contains` or `EqualityIndex` (`types/collection.go`,
  `types/equality_index.go`): `in`, `contains`, `|`, `union()`, `distinct()`,
  `isDistinct()`, `intersect()`, `exclude()`, `subsetOf()`, `supersetOf()`,
  and `repeat()` (`eval/evaluator.go`, `evaluateRepeat`).
- `ObjectValue.Equal` (`types/object.go`) compares two objects by their JSON
  (`equalJSON`), and reads a FHIR Quantity as a quantity only when the other
  side is a quantity literal or a number. `Quantity.Equal` reads an object on
  the other side as a quantity (`asQuantity`).
- The index already gives no key to an object that reads as a quantity
  (`keyWriter.write`), so quantities are compared with every item. A Money is
  keyed by its JSON, `id` included: once `=` decides Money by amount and
  currency, two Money with different ids would land in different buckets, and
  from 32 items on (`indexFrom`) the index would miss them.

### gofhir/server

It has no FHIRPath of its own: it uses this library (v1.14.0). Nothing to take,
improve or drop.

### Specification

FHIRPath 3.0.0 (2.0.0 says the same with "using equality semantics" or
"<<equals>> (`=`)"):

- `|`: "eliminating any duplicate values *(items are considered duplicates if
  and only if the equals (`=`) operator returns `true`. i.e. `false` and empty
  both indicate that the items are not duplicates…)*".
- `distinct()`: "Items are considered to be equal when the equals (`=`)
  operator returns `true` *(i.e. `false` and empty both indicate that the items
  are distinct)*".
- `in`: "returns true if the item is in the right operand using equality
  semantics"; `contains` is its converse.
- `repeat()`: "as long as the projection yields new items (as determined by the
  equals (`=`) operator)".
- `intersect`, `exclude`, `subsetOf`, `supersetOf` are defined over the same
  membership.

FHIR's FHIRPath page (R4, R4B, R5 alike) maps a FHIR Quantity to a
System.Quantity, so under `=` two Quantities compare as quantities; this
engine has done so since #112.

### Measured

Battery 1 (130 cases): pairs that differ by id, by unit (`1 'mg'` and
`1000 'ug'`), by display (`unit: milligram`), by key order, and by dimension
(`1 'cm'`, `1 's'`), each under `=`, `~`, `in`, `contains`, `|`, `union`,
`distinct`, `isDistinct`, `intersect`, `exclude`, `subsetOf`, `supersetOf`,
plus literals against resource values.

- **Java** decides every operation as its `=`: true for the id, unit and display
  pairs, so `in` true, `|` one item, `intersect` one, `exclude` none.
- **fhirpath.js** compares those pairs as objects everywhere, `=` included
  (`low = low'` false for the three pairs).
- **This engine** answers `=` as Java and the rest as fhirpath.js: 48 rows
  where Java alone differs, 6 where fhirpath.js alone differs (`=`). Each
  reference is consistent with itself; this engine is not.
- Differing dimension: `=` is empty here, false in both (a recorded rule:
  quantities of different dimensions are unknown); every set operation agrees
  (not duplicates).

Battery 2 (30 cases, edges):

- UCUM `1 'a'` against `12 'mo'`: `=` true here and in Java; `in` false here,
  true in both references; `|` keeps two here, one in both.
- A comparator `<` beside the same quantity without: `=` true here and in Java
  (fhirpath.js errs on a comparator); `in` false here, true in Java.
- Two Quantities whose value is `1e1000 'mg'`: `=` empty here (the overflow
  rule of #232, CONFORMANCE.md "The range of a Decimal"), true in both
  references; `in` true here and in both, `|` one item everywhere.
- Two Money, 10 and 10.0 USD with ids `a` and `b`: `=` true here, false in both
  references; `in` false and `|` two items everywhere.

## 2. Decisions for the user

**D1. A FHIR Quantity beyond the decimal bound, against another written with
the same value and unit.** `=` is empty (#232); `in` and `|` treat them as the
same today, as both references do (whose `=` is true).

- **A (recommended):** they stay duplicates. In set operations an overflowing
  Quantity equals another of the same value and unit, as `Quantity.Equal`
  already reads two values beyond the bound. Matches both references, and
  `repeat()` over data that yields such a quantity again still stops. The
  exception to "duplicates if and only if `=` is true" is recorded in
  CONFORMANCE.md, next to the overflow rule that causes it.
- **B:** follow `=` literally: not duplicates. `X | X` keeps two copies of the
  same overflowing quantity, against both references, and `repeat()` over such
  data does not stop until the collection limit.

**D2. Money.** `=` decides Money by amount and currency (a recorded rule, both
references answer false where the ids differ).

- **A (recommended):** set operations follow `=` for Money too, as the text
  says, so `in` is true and `|` keeps one: a new difference from both
  references, which follows from the recorded `=` rule.
- **B:** leave Money out of 027; FP-28 is about Quantities. The split between
  `=` and `in` stays for Money, logged as a finding.

## 3. Plan

The user chose D1 A and D2 A, 2026-11-17.

### Scope

One rule: every operation the text defines by `=` takes two items as the same
exactly where `=`, compared in the order the operation compares
(`stored.Equal(value)`: for `x in y`, each item of `y` against `x`), is true
(D1: plus the overflow exception). Where `=` itself is not symmetric or not
transitive (FP-21, calendar units, FP-30), the set operations inherit it; they
do not add a split of their own. That is `ObjectValue.Equal` between two
objects:

- both read as quantities (`AsQuantity`, so with a model only the types of the
  existing `quantityTypes` table, FP-29): `Quantity.Equal`;
- both overflowing Quantities (D1 A): `Quantity.Equal` over the values as
  read, which needs the same unit and the same value;
- both Money (D2 A): `MoneyEqual`;
- otherwise `equalJSON`, as now.

And in `=` (A6): an object that is not a Quantity by its type (an
adjudication, with a model) is no overflowing quantity: the type is checked
before the range, so `x = x` over an adjudication whose value is `1e1000` is
true, as `in` is.

`itemsEqual` in `eval/operators.go` then needs no Money case of its own (kept
only if a test shows a difference).

`EqualityIndex` (A3, A4): an overflowing Quantity and a Money get no key, as a
quantity has none today, so they are compared with every item. Money is told
by its decoded keys, not by a byte search that misses `"\u0063urrency"`; or,
if that costs too much on the benchmark, the escaped key is recorded as a known
loss next to JP-3. No new key format.

Out of scope: nested Quantities and Money inside a complex value (`=` compares
them as JSON, and so will membership: no split); `~` (already reads
quantities); the asymmetry and the non-transitivity of `=` itself (FP-21, the
calendar units, FP-30); FP-29 (the table of Quantity types, its own rule-5
exception, still without an ADR: this increment adds no type name).

### Exit criterion

1. For every pair `(x, y)` of the conformance table, in R4, R4B and R5, with
   and without a model: `x in y`, `y contains x`, `(y | x).count() = 1`,
   `y.combine(x).isDistinct().not()`, `x.intersect(y).exists()`,
   `x.exclude(y).empty()`, `x.subsetOf(y)` are all true exactly where `y = x`
   is true (D1: or both overflow with the same value and unit). Where `=` is
   not symmetric (FP-21: calendar units; FP-30: a number against a unit of tiny
   scale), a number's `Equal` hands the comparison to the quantity, so the
   order is not always `y = x`: those pairs are only required to agree with
   `=` in one of the two orders, and no row pins which.
2. The same through the index (A8): for each consumer that builds one (`|`,
   `distinct`/`isDistinct`, `intersect`, `exclude`, `subsetOf`, `repeat`;
   `in` and `contains` ask once and always scan, B2), a
   case whose sizes build the index (queries and items at or above
   `indexFrom`), checked against the scan, and one just below.
3. `=` verdicts that are empty, not false, stay empty (temporals of different
   precision, different dimensions, a number against an overflow), each pinned.
4. `repeat()` dedupes by the same rule; a test pins what it now drops (A9):
   two equal Quantities with different extensions keep only the first, and its
   traversal does not reach the second's extension. CONFORMANCE.md says so.
5. Battery `quantity-membership` classified; no row where this engine is alone
   unless recorded in CONFORMANCE.md.
6. `make corpusdiff BASE=origin/main`: every difference is one of the rows
   above, or 0.
7. `make check` green; mutations of `ObjectValue.Equal` (each branch), the
   Money and overflow keys, the type-before-range check and `itemsEqual`
   caught.

### Tests and data

- `conformance/quantity_membership_test.go`: the table (pairs by id, unit,
  display, key order, dimension, comparator, calendar `a`/`mo`, overflow,
  Money by id, by written amount and by an escaped key, a Quantity against a
  Money, an adjudication with a model, an adjudication beyond the bound), each
  case citing the 3.0.0 text, expected values from Java where it agrees with
  the text, the metamorphic rule (criterion 1) checked for every pair, with and
  without a model, R4, R4B and R5.
- `types` tests: `ObjectValue.Equal` symmetric over the table where `=` is,
  and the index against `containsScan` above and below `indexFrom`.
- The property tests of 023 and 024 keep passing; their generators gain the
  quantity and Money pairs, with the calendar units left out as `=` itself is
  not transitive there (A2).
- Battery `difftest/batteries/quantity-membership/` with its README
  classification.
- Cost (A10): a benchmark of 1,000 distinct Money values and of 1,000 equal
  amounts with different ids, and the 022 set-operation benchmarks with
  quantities, on main and on the branch. Acceptance: no benchmark slower by
  more than 10% where the answer does not change.

### Deliberate divergences (CONFORMANCE.md)

- Set operations over Quantities follow `=`, where fhirpath.js compares the
  objects (it does under `=` too).
- D1 A: an overflowing Quantity is a duplicate of one of the same value and
  unit, though `=` is empty.
- D2 A: Money in set operations by amount and currency, against both references.

### Risks

- Symmetry: `ObjectValue.Equal` stays symmetric (023) wherever `=` is; between
  two Quantities it inherits the asymmetry of `=` (FP-21, FP-30), as the literal
  regression in `types/object_equality_symmetry_test.go` already pins for
  quantity literals (B3).
- Cost: quantity objects are already unkeyed; reading `AsQuantity` on both
  sides of each object comparison costs a parse. Measured against main on the
  benchmarks of 022 before and after.

## 4. Adversarial round 1 (Codex, 2026-11-17)

Ten findings; each checked with the probe (scratchpad `fp28/v1.json`,
`cr.json`) or against the code.

- **A1 (high), accepted.** `=` between calendar units is not symmetric (FP-21):
  `x = y` true and `y = x` false for `0.0833333333333333 'a'` and `1 'mo'`
  read from a resource; `x in y` compares `y.Equal(x)`. The criterion now
  states the order each operation compares in, and claims nothing of the
  reverse. Fixing `=` stays with FP-21.
- **A2 (high), accepted as a restatement.** `=` is not transitive across
  calendar units: `1 'a' = 12 'mo'` and `12 'mo' = 360 'd'` true, `1 'a' =
  360 'd'` false; with literals `(1 year | 12 months | 360 days)` already keeps
  two or one by order (measured). Set operations inherit it; the 024 property
  keeps the calendar units out, and the plan says why.
- **A3 (high), accepted.** An overflowing Quantity is keyed by its JSON, `id`
  included, so after D1 two duplicates would land in different buckets from 32
  items on. It gets no key.
- **A4 (high), accepted.** A Money with an escaped key is missed by the byte
  search, so equality over Money is not transitive and its key is finer. Money
  gets no key, and is told by its decoded keys (or the loss is recorded next to
  JP-3 if that costs too much).
- **A5 (high), rejected for 027, logged as FP-30.** `0 '10*35' = 1` is true and
  `1 = 0 '10*35'` false (measured): converting 1 into `10*35` rounds to zero.
  `1 in q` asks `q.Equal(1)`, the same as `q = 1`, so membership adds no split;
  the asymmetry is in `=`.
- **A6 (high), accepted.** With a model, an adjudication whose value is `1e1000`:
  `x = x` empty, `x in x` true (measured). `quantityValue` checks the range
  before the type, so a non-Quantity reads as an overflow. The type is checked
  first.
- **A7 (medium), accepted.** The plan claimed every profile of Quantity; the
  table is fixed (FP-29). The scope now names the table and adds no type name.
- **A8 (medium), accepted.** Forty fillers in one operand do not build the
  index when the other side asks once. Criterion 2 requires each consumer at
  and below the threshold; criterion 3 pins empty against false.
- **A9 (medium), accepted.** `repeat()` keeps the first of two equal Quantities,
  so the second's extension is not reached: what the text asks, pinned and
  written in CONFORMANCE.md.
- **A10 (medium), accepted.** Benchmarks over Money and quantities, with an
  acceptance threshold.

## 4b. Adversarial round 2 (Codex, 2026-11-17)

- **B1 (high), accepted as a restatement.** `0 '10*35' in 1` is true and
  `1 = 0 '10*35'` false (measured; `(1 | 0 '10*35').count()` is 1 on main,
  literals alone): `Integer.Equal` hands the comparison to the quantity, so the
  order is not `y = x`. It is FP-30's asymmetry, not a split this increment
  adds; criterion 1 now asks asymmetric pairs to agree with one order only.
- **B2 (medium), accepted.** `in` and `contains` always scan
  (`Collection.Contains`); criterion 2 leaves them out of the index cases.
- **B3 (medium), accepted.** The risk statement claimed unconditional symmetry;
  it now matches criterion 1 and the existing literal regression.

## 5. Tests first (2026-11-17)

Written by a Sonnet subagent; expected values from §1 (Java where it agrees
with the text) and the decisions, not from this engine.

- `conformance/quantity_membership_test.go` (fixtures in
  `quantity_membership_fixtures_test.go`): the table (17 pairs, 14 without a
  model), the metamorphic rule over every pair of the fixtures, empty verdicts,
  `repeat()` (first of two equal Quantities, and through the index).
- `types/quantity_membership_test.go`: set operations at and around
  `indexFrom` (32 and 8) against the scan, `ObjectValue.Equal` over Quantity and
  Money rows, a symmetry/transitivity sweep.
- The 023 and 024 generators gain nested Quantity and Money children.

On main they fail only for the planned reasons: set operations disagreeing
with `=` (id, unit, display, comparator, calendar `a`/`mo`), D1 overflow with
different ids, D2 Money by id and by an escaped key (the fixture first wrote
the key unescaped; fixed by hand), index counts off by the special items,
`repeat()`, and A6 (`x = x` empty over an adjudication beyond the bound). The
023/024 properties with the new generators pass on main.

## 6. Implementation (2026-11-17)

By a Sonnet subagent. First pass: `ObjectValue.Equal` reads two objects as
quantities, overflowing quantities (D1) or Money (D2) before `equalJSON`;
`money()` passes its byte pre-check on any `\u` escape and reads the decoded
key; `quantityValue` checks the type before the range (A6); `itemsEqual` and
`moneyEqual` are gone from `eval/operators.go`, as `ObjectValue.Equal` covers
Money. One old test changed, as planned: `conformance/unitless_quantity_test.go`
pinned `ua in ub` false and their `distinct()` two items, the split FP-28 names.

Benchmarks against main missed A10's threshold: Money with no key made 1,000
distinct Money values 350 times slower (pairwise), and a byte pre-check for
`"value"` on every object comparison made large-resource set operations up to
three times slower. **Plan adjusted (A4):** a Money gets the key `m` +
currency + canonical amount, which is exactly as coarse as `MoneyEqual` (a Money
equals only a Money); an overflowing Quantity keeps no key. The pre-check is to
test a top-level numeric `value` before anything else.

Second pass: a Money is keyed by `m` + currency + canonical amount, read from
its decoded keys (`moneyFields`); `ObjectValue.Equal` asks `equalJSON` first
(two objects with the same children are the same under every branch) and reads
quantities or Money only when the first object passes a byte test for a
`"value"` key followed by a colon, or holds an escape; the scan
(`containsScan`, which `Collection.Contains` now calls) reads the probe once.
New tests: `types/money_key_test.go` (the Money key no finer than
`MoneyEqual`, and through the index). Benchmarks (10 runs each, scratchpad
`c4-stat.txt`, a loaded machine): every existing set-operation benchmark
within noise of main, geomean +1.8%; `DistinctMoneyDifferent1K` +10.0% and
seven times the allocations, the cost of reading each Money's amount for its
key, where main compared their JSON and answered wrongly for equal amounts.
Accepted at the threshold.

## 7. Validation (2026-11-17)

- **Battery** `difftest/batteries/quantity-membership` (80 cases, R4 and R5),
  classified in its README: 76 rows agree in the three engines, 60 rows are
  fhirpath.js alone (JS-12: it compares FHIR Quantities as objects, `=`
  included), 24 this engine alone, each recorded: `subsetOf()` and
  `supersetOf()` where Java compares objects though its own `in` does not
  (JAVA-19), dimensions and overflow under `=` (recorded rules), Money (D2).
  A first run gave the battery as a relative path and every Java answer was an
  error; the README says to pass it absolute.
- **Mutations** (scratchpad `mut/history027*.txt`): W1–W12, one per branch of
  the change, all caught. Of the older sets that touch the changed files
  (026 subset, 026, 022, 023, 024: 147 mutants), the known equivalents survive
  (V10, K5, K9, K12a, S1), and:
  - K16a and K16b survived: `TestAsymmetricAndNontransitiveGroups` used a
    group (an object `1 g`, `1 'g'`, an object `1000 mg`) that `=` is no longer
    intransitive over, since the two objects are now equal. The group is now
    `1 year`, `12 months`, `360 days`; both caught.
  - K12b and K17 no longer matched (the scan moved to `containsScan`);
    re-anchored there as K12b, K12c (the object branch's direction), K17,
    K17b: all caught, K12c after adding a UCUM-coded `a`/`mo` object pair to
    the same test, which the scan and the index must compare in one direction.
  - U4 (026) no longer matched: the type check is now asked once, in
    `quantityValue`; the copy in `quantityOf` was dead and is removed. U4b,
    the remaining check disabled, is caught.
- **corpusdiff** (`make corpusdiff BASE=origin/main`, 2026-11-17): 0 answers
  differ over the R4, R4B and R5 examples.
- `make check` green (2026-11-17).

## 8. Code review

Codex was out of usage until 2026-11-19 14:10. On 2026-11-19 the user asked
for an independent Opus reviewer instead.

### Round 1 (Opus, 2026-11-19)

The mutations of §7 were rerun before it (scratchpad
`mut/history027r1*.txt`, 27 min alongside the review): 158 caught; the known
equivalents V10, K5, K9, K12a and S1 survive; K12b and K17 no longer match in
the old sets and are caught as re-anchored in `mutate027b.py`. The reviewer
ran 13 mutants of its
own; 11 caught, M8 equivalent (the key amount through `amount.String()`), M1
survived (R1c).

- **R1a, medium, confirmed: performance.** Reproduced with the reviewer's
  benchmark over main and the branch (`-benchtime=200x -count=2`): `distinct()`
  over 20 Patients 32–89 µs and 1 alloc → 166–185 µs and 381 allocs; over
  1,000 Quantities 0.15–0.23 s and 48 MB → 1.0–1.3 s and 196 MB. Causes:
  the pre-check passes any object with a backslash (every narrative `div`
  holds `\"`) or a nested `"value":` (every Identifier), so it rules out
  almost no resource; `containsScan` compares the JSON and then calls `Equal`,
  which compares it again; the probe's quantity is read again for every item.
  Accepted:
  - the pre-check gains a second stage: after the byte test, the object must
    have a top-level `value` that is a number (`jsonparser.Get`, which decodes
    escaped keys and reads only the object's own keys);
  - the part of `Equal` after the JSON comparison becomes one method that
    `Equal` and `containsScan` share, so the scan compares the JSON once;
  - `containsScan` reads the probe's quantity once, as it already does its
    Money.
- **R1b, low, confirmed: the index and the scan disagree on invalid Money.**
  `{"value":5,"currency":"USD"}` against `{"value":[5],"currency":"USD"}` or
  `{"value":null,"value":5,"currency":"USD"}`: `Equal` true, the scan true,
  the index false, both ways. The Money key reads fields with
  `jsonparser.Get`, which `equalJSON` does not (a one-item array reads as its
  item, a null is skipped). Accepted: an object with a top-level `currency`
  that does not read as Money gets no key, so it is compared with all.
- **R1c, low, confirmed: mutant M1 survives.** With the backslash test of the
  pre-check removed, every suite passes: no fixture escapes the `value` key.
  Accepted: a test with an escaped `value` key (built in Go code, not typed)
  through `=`, `in` and the index; M1 joins the 027 mutation set.
- **R1d, low, confirmed: style.** Comments the diff adds in English, which the
  charter wants in Spanish (`ObjectValue.Equal`, `mayBeQuantityOrMoney`,
  `money`, `moneyFields`, `quantityValue`, `containsScan`), and a stale
  "Money has no equality key" in `types/money_bench_test.go`. Accepted.

Fixes, first pass (2026-11-19): `typedRead` (one read of an object for its
type, shared by `Equal` and `containsScan`), the two-stage pre-check, no key
for an unreadable `currency`, the R1b and R1c tests, comments in Spanish.
Patients20 back to 1 alloc; Quantities1K 0.40–0.51 s against 0.12–0.14 s on
main (each pair is now read as quantities). An interleaved benchmark (5
alternating runs of each binary) still gave Patients20 +13%, Patients1K
+22%, Identifiers1K +28%, LongPatientsDifferLate +53%: any backslash (every
narrative `\"`) still passed the first stage, and the index walked an object
twice (`value`, then `currency`). Second pass: the first stage passes an
escape only as `\u00XX` of a letter of the key, the only way JSON escapes a
letter, and one walk reads both keys. The walk is a byte scanner over the
object's own keys (`scanOwnKeys`), falling back to `jsonparser.EachKey` for an
escaped own key: against `EachKey` alone it measured 13–30% faster
(interleaved, 6 runs; Patients20 29.5 → 24.7 µs, LongPatientsDifferLate
21.7 → 15.2 µs). `FuzzScanOwnKeysAgreesWithEachKey` checks it against
`EachKey` on every valid object (9.6 M inputs in 90 s, no difference).
Against main the residual cost, with the machine loaded (load 8–10): Patients1K
+8%, Patients20 +31%, Identifiers1K +30%, LongPatientsDifferLate +57%: an
object with a `"value":` anywhere is walked once to its own keys, which main
never did, and which telling a Quantity or a Money from it requires.
Quantities20 +292%: each pair is now read as quantities.

Mutations after the fixes: `mutate027c.py` (33 mutants: the 027 set
re-anchored, the scanner, the escape rule, the unreadable `currency`) and the
older sets (scratchpad `mut/history027r2*.txt`, 24 min). Besides the known
equivalents (V10, K5, K9, K12a, S1), four survived:
- S2 and S3 (the scanner ends a string at an escaped quote, in a long and a
  short string): the fuzz seeds did not hold one. Fuzzing each mutant found
  `{"":{"":"\"{\""},"currency":0}` for S3; its long-string twin is written for
  S2. Both are seeds now; both caught.
- K12b (the scan's direction between an object probe and a non-object item):
  no asymmetric group mixed an object with a System quantity. Added
  `{"value":0.0833333333333333,"code":"a"}` with `1 month` and
  `0.0833333333333333 year` with `{"value":1,"code":"mo"}`, both `=` true one
  way only (measured); caught.
- H10 (026: `moneyFields` without its JSON-number check): equivalent now,
  since every caller passes the pre-check, which checks the number first.

On 2026-11-19, a command meant for a scratch copy whose directory no longer
existed ran in the repo and reverted `types/object.go` to main; it was
restored from the A/B copy made after the second pass (the diff is again 346
lines, and the tests pass).

### Round 2 (Opus, 2026-11-19)

Mutations rerun before it (above). The reviewer fuzzed the pre-check against
the readers (400 k random objects, escaped keys, duplicates, long strings) and
`Equal`, the scan and the index against a reference that skips the pre-check:
no difference on valid JSON. Its mutants: M2 survived (R2c); M15 and M17
equivalent; the rest caught.

- **R2a, low, confirmed: malformed JSON the engine accepts.**
  `{"id":"x" "value":5,"currency":"USD"}` (no comma) against
  `{"value":5.0,"currency":"USD"}`: `=` true on main, false on the branch. The
  scanner reads a key only after `{` or `,`; `jsonparser.Get`, which the
  readers use, reads any string at depth 1 followed by `:`. Accepted: the
  scanner follows the readers' rule.
- **R2b, medium, confirmed: Quantities read again per probe.** A Quantity has
  no key, so each probe scans every item and reads each item's type again:
  n² parses where n would do (Quantities1K 0.26–0.42 s on main, 1.19–1.53 s
  on the branch, 3 M → 7 M allocs). Accepted: the index keeps each item's
  `typedRead`, read once, only for objects that pass the pre-check.
- **R2c, low, confirmed: mutant M2** (`slashes%2 == 0` → `slashes == 0`)
  survives: no seed holds a long string with `\\"`. Accepted: seed added.
- **R2d, low: stale comment** on `money()` (any escape passes). Accepted.

Fixes (2026-11-19): the scanner reads as a key any depth-1 string followed by
`:`, as `jsonparser` does (`TestKeyWithoutCommaIsReadAsJSONParserReadsIt`; the
fuzz target also runs on invalid input that `jsonparser.Get` reads as an
object, 120 s, no difference); the index keeps each object item's `typedRead`
(`reads []int32` into a compact `pool`, lazily, only for candidates); the
long-string seed, also in `TestScanOwnKeysAgreesWithEachKey`, which kills M2;
the `money()` comment. Interleaved medians against main (5 runs, scratchpad
`r2fix/table*.txt`): Quantities1K 122 → 151 ms, allocs 3.0 M → 4.0 M (each pair
compared as quantities); against the branch before R2b: 434 ms and 7.0 M →
151 ms and 4.0 M, every other benchmark within 0.95–1.01. Mutations before
round 3: `mutate027c.py` (38: S5 and S6 re-anchored, C1–C5 on the cache) and
the older sets.
Result (scratchpad `mut/history027r3*.txt`; the run stopped with the session
and 026, 022, 023 and 024 were rerun on 2026-11-29): all 38 of
`mutate027c.py` caught; besides the known equivalents (V10, K5, K9, S1, H10),
K6, K11 and K12a no longer match: K11 is C5 (caught), K12a was equivalent, K6
is re-anchored as K6b (`mutate027d.py`), caught. `make check` green
(2026-11-29).

### Round 3 (Opus, 2026-11-29): not converged

The reviewer found no defect in the index cache (12,000 random runs mixing
`AddIfAbsent` and `Contains` over 90 values with `indexFrom` 1, 2, 4 and 8,
against the scan and a pairwise reference). Its 24 mutants: 18 caught, 6
equivalent or cost-only.

- **R3a, medium, confirmed: Money set operations.** Interleaved, 6 runs
  (scratchpad `r3v/`): `DistinctMoneyDifferent1K` (same answer as main)
  281 → 464 µs, ×1.65, allocs 1,013 → 7,800; `DistinctMoneyEqualAmounts1K`
  ×1.79. The §6 record of +10% is stale: the pre-check and the walk added
  since round 1 cost more on Money. 74% of the allocations are `ReadDecimal`
  (`big.NewInt`) and `Coefficient().Text` in the key. The reviewer's prototype
  that keys a small-integer amount without `ReadDecimal`: 367 µs, 2,813
  allocs. Breaks the exit criterion of A10 (no benchmark more than 10% slower
  where the answer does not change).
- **R3b, low, confirmed: malformed JSON with an unmatched `]`.**
  `{"x"]"value":10,"currency":"USD"}` against `{"value":10.0,"currency":"USD"}`:
  `=` true on main, false on the branch. The scanner's depth drops to 0 and it
  misses the own `value`, as `EachKey` does (so the fuzz agrees), while
  `jsonparser.Get`, which the readers use, finds it. Navigation (`total.value`)
  gives `[]` on main too.
- Style (low): `containsScan`'s `case !read.may` and `case read.money`
  repeat `typedRead.equal`; `MoneyEqual` has no caller in the module.

Three rounds without convergence: stopped, per the process, for the user.

### Round 3 fixes (2026-11-29, the user chose to fix R3a and R3b and open a fourth round)

- **R3a.** A Money is read as JSON writes it, without copying it
  (`moneyFields` returns the amount's bytes and the currency, decoded only
  when it has an escape); an amount with an exponent is still validated by
  `ReadDecimal`. Two amounts compare by `sameAmount`: without an exponent,
  by sign, whole part without leading zeros and fraction without trailing
  zeros; with one, by `CompareDecimals` on `ReadDecimal`. The key writes an
  exponent-free amount from its text (`decimalText`). Under the threshold,
  the index's scan uses the per-item read the index keeps (`equalAt`), so a
  stored Money is read once, not once per probe; `Collection.Contains`
  keeps the stateless `containsScan`. Bucket hits use `equalAt` too.
  Interleaved, 6 runs (scratchpad `r4-summary.txt`): `DistinctMoneyDifferent1K`
  283 → 304 µs (×1.07), allocs 1,013 → 17; `DistinctMoneyEqualAmounts1K`
  271 → 296 µs (×1.09), allocs 1,013 → 3. Unchanged by these fixes and
  recorded as before: `Patients20` ×1.36, `Patients1K` ×1.11,
  `Identifiers1K` ×1.28, `Quantities1K` ×1.26. (Corrected in round 4, F2:
  the answers do not change in any of the four; all items are distinct.)
- **R3b.** The oracle of the byte walk is now what the readers use,
  `jsonparser.Get`, not `EachKey`; the fallback of `readOwnKeys` is
  `jsonparser.Get` too (`ownKeysByGet`). The walk tracks the kind of each
  open level (`brackets`, one bit per level, at most 64) and gives up on a
  close that is not its opening's (`{"x"]…`, `{[[{]]"value":0}}`, the latter
  found by the fuzz). `FuzzReadOwnKeysAgreesWithGet` (renamed) checks over
  any input that starts as an object that `readOwnKeys` and
  `mayBeQuantityOrMoney` never under-report `Get`, and that the walk agrees
  exactly on valid JSON; 10.3 M + 120 s runs clean. Two checks tried and
  dropped as having no effect (fuzzed 60 s each as mutants E13, E14, clean):
  content after the object's close, and an unclosed object; neither hides a
  key from `Get`, at most one comparison more.
- Style: `MoneyEqual` is exported API on main and stays; `containsScan`'s
  `!read.may` case avoids reading the item, so it stays.
- Tests: `TestMoneyAmountTextKeyIsTheDecimalKey` (text key against the
  decimal key, and `sameAmount` against `CompareDecimals` pairwise, exponents
  included), an escaped currency (`USD`), `TestUnmatchedCloseIsReadAsJSONParserReadsIt`.
- Mutations: new set `mut/mutate027e.py` (E1–E20 without E13/E14) and
  `mut/mutate027f.py` (older mutants re-anchored: C2b, C2c, C5b, W13c, S1b,
  S6b, W8b, W11b, M25b, M25c, H10b, K12c, K12d, K17b, K18b). E11 (exponent
  not validated) and E19 (bucket compares reversed: every keyed `=` is
  symmetric) are equivalent.
- Full mutations before round 4 (`mut/history027r4all.txt`, 48 min, then
  `mut/history027r4k*.txt`): all caught but the equivalents V10, K5, K9, S1,
  E11, E19 and H10b (as H10). With the index's own scan, set operations no
  longer reach `containsScan`, so K12b, K12c and K17 (its direction and
  `Equivalent`) survived: `checkSetOperations` now checks `Collection.Contains`
  against the reference, and the asymmetric groups check it on each ordered
  pair alone (with and without filler), where no identical value stands by;
  all caught. The 17 patterns not found are older mutants re-anchored in
  027d and 027f. make check green.

### Round 4 (Opus, independent, 2026-11-29): not converged

Opened by the user after round 3. The reviewer found the R3a and R3b fixes
sound: a randomized differential of the index against pairwise
`stored.Equal(value)` (`indexFrom` 1, 2, 3, 5, 32; 3,000 trials each over
1,640 values: Money in many spellings and currencies, escaped keys, calendar,
overflowing and typed quantities, malformed JSON) and the key against `=`
over every pair, clean; `sameAmount`/`decimalText` against `CompareDecimals`
on 405 random amounts plus extremes, exact; fuzz 5.9 M clean.

- **F1, medium, confirmed and fixed: non-object probes slower.** The index's
  scan built a 152-byte `objectProbe` and ran `equalAt` for every probe.
  Interleaved, 5 runs: `IndexThreshold/integer/n=24/scan` 798 → 1,269 ns
  (×1.59), string ×1.37–1.39. Fix: `scan` and `contains` compare a non-object
  probe directly; an object probe gets its typed read only from the first
  item not equal by JSON (`scanFrom`, probe on its stack). After
  (scratchpad `r4b-summary.txt`): scan ×1.00–1.16, index ×0.98–1.02, Money
  ×1.10/×1.06. `ExcludeOneFromMany` stays ×1.40: 12.8 → 17.9 ns, a fixed
  5 ns per call on a one-item exclude.
- **F2, medium, confirmed, open: objects with a nested `"value"`.** Answers
  do not change, cost over 10%: `DistinctPatients20` ×1.35,
  `DistinctPatients1K` ×1.13, `DistinctIdentifiers1K` ×1.32,
  `ObjectEqualityPlainCheck/LongPatientsDifferLate` ×1.58;
  `DistinctQuantities20` ×1.77 and `Quantities1K` ×1.29 compare by type and
  are the rule's cost. Cause: every pair unequal by JSON runs
  `equalByType`, and a nested `"value":` (an identifier's, a coding's)
  passes the first byte stage, so the walk runs. The reviewer's fix (skip
  the walk when no `"value"` is own, cached per object) needs a field in
  `ObjectValue` or a per-index cache: an architectural choice for the user.

- Mutations after F1 (`mut/history027r4f.txt`, `mut/history027r4g.txt`,
  new set `mut/mutate027g.py`: C4b, W15b, W15c, G1–G7, K12e): all caught but
  G3 and G4 (a keyed plain probe, String, Boolean, Integer or Decimal,
  reversed against its bucket or the unkeyed items: `=` between those is
  symmetric, as K12a since 022) and the earlier equivalents. K12d survived
  once F1 sent plain probes around `equalAt`: the asymmetric groups now also
  check each pair through `EqualityIndex.Contains` and with object filler,
  which reaches `scanFrom`; caught. make check green.

Four rounds without convergence: stopped for the user.

### F2 fix (2026-11-29, the user chose a per-object cache of the own-key read)

The user chose to cache, per object, the read of its own `"value"` and
`"currency"`. A new field would take `ObjectValue` from 128 to 144 allocated
bytes (+12.5% for every object navigation reads), so the answer goes in three
spare bits of `role` instead (`roleOwnKeysRead`, `roleOwnValueNumber`,
`roleOwnCurrency`). They are written only by an object that `keeps()`
(private or caching), the rule the object already follows for its type and
fields. A shared object is only read and reads its keys each time. An
evaluation marks its input private, and every object read from a private
object is private, so in an evaluation every object keeps the answer.
`ownKeys` replaces the two-stage read in `mayBeQuantityOrMoney` and in the
index key.

- Tests (`types/own_keys_cache_test.go`): a private object answers as the
  uncached read on two passes and keeps its root and Valueless flags; a
  shared object writes nothing; a caching object keeps the answer;
  concurrent reads of a shared object are clean under `-race`.
- Benchmarks, interleaved, 6 runs (scratchpad `f2-summary.txt`). New
  variants mark objects private: `DistinctPrivate*` build fresh objects every
  iteration (cold, as in one evaluation), and
  `LongPatientsDifferLatePrivate` compares two private objects again (warm).
  - Warm: `LongPatientsDifferLatePrivate` ×1.01 against main, down from ×1.58.
  - Cold: unchanged. `DistinctPrivatePatients20` is ×1.45,
    `Patients1K` ×1.10, `Identifiers1K` ×1.26. In `Distinct` each object's
    keys are read once or twice, so the cost left is that first read. A
    profile puts it at 21% of the branch's time, 75% of it in
    `stringEndAt`; it costs about 0.4 ns per byte of the object.
  - Shared objects (the earlier benchmarks) are unchanged, as designed.
- Mutations (`mut/mutate027h.py`, `mut/history027h.txt`): H1–H5 and H7–H9
  caught. H6 survives and is equivalent: it never reads the kept answer,
  which changes only the cost.
- make check green.

F2 is therefore fixed for objects compared more than once. Objects compared
once still pay one read of their own keys per object, the cost of the rule.

### Round 5 (Opus, independent, 2026-11-30): not converged

Opened by the user after the F2 fix. Full mutations rerun before it
(`mut/history027r5.txt`): 213 caught; survivors are the known equivalents
and H6. The reviewer found no wrong answer: a differential of the set
operations over private against shared objects (300 rounds × 2 passes),
0 differences. `go test -race ./types ./eval` is clean.

- **G1, high, confirmed: data race on `role`.** `role` is read by other
  goroutines: `Location` reads the root's, and `Parent` → `reread` copies any
  parent's. An object may still be private in a Context while another
  goroutine holds a child it handed over. A later evaluation on the same
  Context that reaches `ownKeys` on that object writes `role`. The reviewer's
  test (scratchpad `review027r5/zz_review_race_test.go`: `Patient.contact`
  handed to a goroutine that calls `Location`, while the same Context
  evaluates `Patient.contact | Patient`) reports `DATA RACE` here and passes
  on main. Leaving roots out is not enough, since `reread` reads any parent's
  `role`. The bits have to move to a byte only the owning goroutine touches.
- **G2, medium, confirmed: end to end, the first read still costs.**
  Through `Expression.Evaluate` over a Bundle of Patients (the reviewer's
  `zz_review_e2e_bench_test.go`, interleaved 5 runs, scratchpad
  `e2e-summary.txt`): 20 resources `distinct()` ×1.13 and `union` ×1.15,
  others ×1.02–1.05. Every evaluation reads fresh objects, so the cache
  helps only objects compared again. To be accepted with these numbers, or
  the first read made cheaper.

Five rounds without convergence: stopped for the user.

### G1 fix (2026-11-30, approved by the user)

The own-key bits leave `role`, which other goroutines read, for a byte only
the owning goroutine touches. `reads uint8` becomes `kept keptState`: the
field-read count in its low two bits (0–2, or `unindexed` = 3, which was
`math.MaxUint8`) behind `reads()`/`setReads()`, and the three own-key bits
above it. `role` is written again only when an object is created, as on
main. `ObjectValue` stays 128 bytes.

- Tests: `own_keys_race_test.go`
  (`TestContextRootKeepsNothingOthersRead`, from the reviewer's test plus
  `Parent` over a non-root parent the Context still holds). It reports
  `DATA RACE` on the round-5 code and passes now. In
  `types/own_keys_cache_test.go`, a private object no longer changes `role`;
  `TestOwnKeysAndFieldReadsShareKept` calls `ownKeys` before, between and
  after three field reads and checks the object is indexed and the bits are
  kept, without reading them again.
- Mutations (`mut/mutate027i.py`, `mut/history027i2.txt`): the H set
  re-anchored on `kept`, plus I1 (`setReads` clobbers the own keys), I2 (an
  own-key bit overlaps the count), I3 (`reads()` unmasked), I4 (bits written
  to `role` again). All caught but I-H6 (equivalent, cost only). I1 and I2
  survived until the test checked the bits without calling `ownKeys` again.
- Benchmarks (scratchpad `g1-summary.txt` and the `g1-e-*.txt`/`g1-t-*.txt`
  files, interleaved, 5 runs). The new code costs the same as the round-5
  code (×0.87–1.06, noise). Against main, `e2e/20` is ×0.95–1.06 in this run
  and ×1.12–1.20 in the run before it, so G2's size is within the machine's
  noise. Types: `DistinctPrivatePatients20` ×1.33, `Identifiers1K` ×1.23,
  `LongPatientsDifferLatePrivate` ×1.03.
- make check green.

### G2: a cheaper first read (2026-11-30, the user asked for the best and fastest within the standard)

Neither change alters an answer. Both are tested against the code they
replace.

- **`stringEndAt` reads 8 bytes at a time** (SWAR, standard library only:
  `encoding/binary`, `math/bits`). `quoteOrBackslash` marks the `"` and `\`
  bytes of a word, and only those are looked at one by one. A false mark
  would be read as an ordinary byte. Tests: `TestStringEndAtAgreesWithByteRead`
  (20,000 random strings over bytes a bit trick could confuse, 0x80 and
  `"`/`\` with the high bit set) and `FuzzStringEndAt` against a byte-by-byte
  reference.
- **The first stage searches for `value"` and checks the opening quote
  after.** `bytes.Index` skips to the pattern's first byte. A JSON has a
  quote every few bytes and few `v`s, so the old search for `"value"` stopped
  far more often. It finds the same occurrences. Tests:
  `TestMayHaveValueKeyAgreesWithTheQuoteSearch` (30,000 random inputs) and
  `FuzzMayHaveValueKey` against the old search.
- **Benchmarks** (interleaved, 5–6 runs, scratchpad `g2-summary.txt`):
  - Against main: `DistinctPatients1K` ×1.00, `DistinctIdentifiers1K`
    ×1.07–1.11, `DistinctPatients20` ×1.21–1.23, `LongPatientsDifferLate`
    (shared, cold) ×1.34, private warm ×1.00.
  - Against the round-5 code: 0.90–0.97.
  - End to end over a Bundle (the round-5 reviewer's benchmark): ×0.98–1.09,
    against ×1.13–1.15 before.
  - What is left is one read of each object's own keys.
- **Out of scope, a candidate for another increment:**
  `DistinctQuantities1K` is quadratic on main as well (116 ms). Quantity
  objects take no index key, since `=` converts units. A key from the UCUM
  canonical form would make it linear. That is a new feature with its own
  plan; this increment only keeps the cost the rule adds (×1.27).
- Mutations: `mut/mutate027j.py` (J1–J9) with the full sets,
  `mut/history027r6.txt`: 223 caught. J4 (the byte position from the bits
  off) survives and is equivalent: it lands before the marked byte, on one
  that is neither quote nor backslash, and reads on. The other survivors are
  the known equivalents and I-H6.

### Round 6 (Opus, independent, 2026-11-30): converged

No finding of medium or higher severity.

What the reviewer found sound:
- The `kept` packing: indexing happens at the same reads as on main; `role`
  is written only at construction; nothing across goroutines reads `kept`.
  `-race` over `.`, `./types` and `./eval` is clean, and the race test
  catches a write to `role` again.
- SWAR and the first stage: no difference from the old reads. Fuzz ran
  ~2 M executions each.
- A differential test of 4,000 random collections: objects private, caching
  or shared, warmed at random; `AddIfAbsent`, both `Contains`; `indexFrom` 32
  and 2; against `stored.Equal(v)`. 0 differences.
- End to end over Patients: ×0.99–1.10.

Low findings, all fixed or recorded:
- **The Quantity end-to-end cost was not in the plan.** I confirmed it
  (reviewer's `zz_review_e2e_q_bench_test.go`, interleaved 4 runs, scratchpad
  `eq-summary.txt`):
  - `Bundle.entry.resource.value.distinct()` over Observations: ×1.26 (20
    resources) and ×1.22 (200);
  - `referenceRange.high.distinct()`: ×1.15–1.18;
  - `code.distinct()`: ×1.00.

  This is the rule's cost: Quantity objects take no key, and each pair not
  equal by JSON compares as quantities, where main answered wrongly by
  JSON. Recorded in FP-31 with these numbers.
- **The mutant `unindexed` = `0b10` survived** (an object listed twice by
  `eachKey` would never index; cost only). `TestEachKeyIndexesOnTheThirdListing`
  now catches it.
- **The `ownKeys` comment said `role`.** It now says `kept`.
- **The new comments on `kept`, `keptState` and its accessors were in
  English.** They are in Spanish now.

## 9. Closing (2026-11-30)

- `make check` green.
- `make corpusdiff BASE=origin/main`: 0 answers differ over the R4, R4B and
  R5 examples (521,007, 308,577 and 360,675 evaluations).
- The battery `difftest/batteries/quantity-membership` is classified in its
  README (§7).
- Open, out of scope: FP-29 (`quantityTypes` written by hand), FP-30 (`=`
  against a unit of tiny scale), and FP-31 (an index key for quantities from
  the UCUM canonical form, the next candidate).

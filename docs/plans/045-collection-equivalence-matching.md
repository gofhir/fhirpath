# 045 — `~` between collections finds a pairing whenever one exists (FP-48)

## 1. Problem and prior review

`~` between collections of several items gives each left item the first unused
right item equivalent to it and never reconsiders. Equivalence of Decimals and
Quantities rounds to the less precise operand, so it is not transitive (`1.4 ~
1`, `1 ~ 0.6`, not `1.4 ~ 0.6`), and the first partner can be the wrong one:
`(1 'g' | 1.1 'g') ~ (1100 'mg' | 1.4 'g')` is false, and true with the left
items swapped.

**Specification.** 2.0.0 and 3.0.0 say the same: "If both operands are
collections with multiple items: Each item must be equivalent. Comparison is
not order dependent. Note that this implies that if the collections have a
different number of items to compare ... the result will be `false`." An answer
that changes with the order of the items contradicts it in both releases.

**References.** Probe `probe045` (13 expressions, R5, 46 s; scratchpad):

| Expression | here | fhirpath.js 5.2.0 | validator 6.10.2 | a pairing exists |
|---|---|---|---|---|
| `(1 'g' \| 1.1 'g') ~ (1100 'mg' \| 1.4 'g')` | false | false | true | yes |
| `(1.1 'g' \| 1 'g') ~ (1100 'mg' \| 1.4 'g')` | true | true | true | yes |
| `(1100 'mg' \| 1.4 'g') ~ (1 'g' \| 1.1 'g')` | false | false | true | yes |
| `(1 \| 1.4) ~ (1.4 \| 0.6)` | false | false | true | yes |
| `(1.4 \| 1) ~ (1.4 \| 0.6)` | true | true | true | yes |
| `(1 \| 1.4 \| 1.44) ~ (1.44 \| 1.4 \| 0.6)` | false | false | true | yes |
| `(1 \| 1.4) ~ (1.4 \| 7)` | false | false | **true** | no |
| `(1 \| 2) ~ (2 \| 1)`, `('a' \| 'b') ~ ('B' \| 'A')` | true | **false** | true | yes |

The references part ways, so the text decides (CONFORMANCE.md, "When 2.0.0 and
3.0.0 disagree", rule 1). Neither follows it: fhirpath.js answers false to
`(1 | 2) ~ (2 | 1)`; the validator accepts a right item, `7`, that nothing on
the left is equivalent to.

**Sites.** Five loops pair greedily: `equivalentIn` (`eval/operators.go`);
`pairInAnyOrder` and `pairItems` (`types/json_equivalent.go`, children without a
model); `typedPair.pairValues` and `typedPair.pairItems`
(`types/typed_equivalent.go`, children with one). The four nested ones first
pair items written alike, to avoid reading them.

**gofhir/server (frozen)** has no collection equivalence. Nothing to take.

## 2. Plan

### Decisions

- **D1 (the reading).** Two collections of equal size are equivalent when
  their items can be paired one to one, each pair equivalent: a perfect
  matching. "Each item must be equivalent" is read for the items of both
  sides, and each is used once, as "a different number of items ... `false`"
  counts them. Two weaker readings are rejected. The validator's, each left
  item has some equivalent, changes with the operands: `(1 | 1.4) ~ (1.4 |
  7)` is true there and `(1.4 | 7) ~ (1 | 1.4)` false (`probe045b`). Mutual
  coverage, each item on either side has some equivalent, satisfies the words
  but calls `1, 1, 2` and `1, 2, 2` "the same" collection, against the rule's
  opening sentence, "Returns `true` if the collections are the same"; the
  validator does so. Pinned false with `combine()`.
- **D2 (one routine).** A small internal package, `internal/pairing`, holds the
  matching, and the five sites call it with their own comparison
  `func(i, j int) bool`. The comparison keeps its direction, left against
  right: `~` is not symmetric for every pair (`273.1 'K' ~ 0 'Cel'` is false,
  the reverse true; plan 043), so the routine never swaps operands.
- **D3 (algorithm).** The greedy pass stays, as the fast path. When an item
  finds no free partner, an augmenting path is searched: breadth first, each
  right item visited once. No path means false at once: the search has reached
  more left items than right items they are equivalent to (Hall), which needs
  neither symmetry nor transitivity and holds from any starting pairs. A left
  item is compared only with right items not yet visited in the search, never
  with a full row, so a run of equal items costs one comparison each. What is
  compared is kept in two lazily allocated bit rows per left item (asked,
  equivalent), read a word at a time, so up to D5's row limit no search
  compares a pair another search compared.
- **D4 (alike first).** The nested sites keep pairing items written alike
  first; those pairs are a starting matching the search may undo, no longer a
  final one. An edge of the graph is "alike, where the site pairs alike, or
  equivalent", the same test in the first pass and in the search: two `null`
  places pair alike and are not equivalent to `valuesEquivalent`. Where the
  two sides are typed apart nothing is paired unread, as today. The
  comparisons keep their shortcuts, their side slots, one per index, and the
  caches of the evaluation.
- **D5 (bound).** Within one collection of n items:
  - nested sites, first: the alike pass, up to n² byte comparisons, as today;
  - greedy pass: at most n(n+1)/2 comparisons, as today (reversed input);
  - searches, n ≤ 16,384: rows are kept, so at most n² comparisons more, and
    n·⌈n/64⌉ words read per search. Rows take 16·n·⌈n/64⌉ bytes at worst: 25.1
    MB for 10,000 items (`MaxCollectionSize`'s default), 67.1 MB at the limit;
  - searches, n > 16,384: no rows, O(n) memory; a pair can be compared again
    by a later search, so up to n² comparisons per search. Only input built
    for it gets there: a repeat of over 16,384 decimals or quantities, each
    needing its own search. A failed search ends the comparison, so repeated
    strings never do.
  One constant decides, no accounting of bytes. Nested collections multiply,
  as they do today. Comparisons and row bytes are counted by tests; time is
  benchmarked (T5).
- **D6 (a missing edge, FP-49).** With a model, a Quantity that repeats inside
  another element is not compared as a quantity: `typedPair.pairValues` calls
  `objectsEq` with `quantity` false. R4 `Device.property.valueQuantity`, `[1 g]`
  against `[1000 mg]` inside two properties, is false in R4, R4B and R5, while
  the same lists navigated are true and so are the properties without a model
  (plan 034, FP-24, closed for the model-less reading only). "For complex
  types, equivalence requires all child properties to be equivalent,
  recursively". No pairing repairs an edge that is not there, so it is fixed
  here: **a repeat answers what the same value answers as a single child**
  (`objectsEq` with `quantity` true, known and unknown paths alike), with its
  slots. That is the whole rule; the single child's own answers do not move.
  Measured on R4 `Device.property` (repeat) and `extension.valueQuantity`
  (single child), today:

  | Pair | repeat today | single child = repeat after |
  |---|---|---|
  | `1 g`, `1000 mg`; other comparators; other sibling extensions | false | true |
  | code `mg`, code `Mg` | **true** | **false** |
  | no unit, ids `a` and `b` | false | false |
  | key `value` written `\u0076alue`, `1 g`, `1000 mg` | false | false |

  `mg` and `Mg` are milligram and megagram; read as strings they matched,
  ignoring case. So D6 also turns a wrong true into false. The last two rows
  part from the navigated values, true: the unitless one is pinned since plan
  034, the escaped key is recorded (FP-50), neither changed here.
  Plan 025 kept `quantity` false on purpose, as main answered then; that
  contract ended with FP-24.

### What changes

D1–D5: only false → true, where a pairing exists that the greedy pass missed.
D6: a repeated Quantity of a model type moves to the single child's answer,
either way: false → true where units convert, or equal quantities differ in
their ids, comparators or extensions; true → false where units differ only in
case; `!~` flips with it. A true answer is already a perfect
matching over the same edges, so D1–D5 leave it. Rows: those of §1 marked "yes" and false; nested children alike
(`{"q":[1 g, 1.1 g]}` against `{"q":[1100 mg, 1.4 g]}`; `mixedDecimalsFixture`,
`[1.0, 1.1]` against `[1.1, 1.2]`: `1.0 ~ 1.2` at 0 places and `1.1 ~ 1.1`).

Pins to migrate, each with its pairing written out:
`TestKnownDeviationGreedyPairingOfCollections`
(`conformance/quantity_equivalence_precision_test.go`) and the two
`mixedDecimalsFixture` rows of `conformance/typed_complex_equivalence_test.go`,
which had followed the references' false: both compare a repeating child in
order, already set aside in CONFORMANCE.md (#207).

### Unchanged

The equivalence of two single items, but for the repeats inside them; `=`, `|`, `distinct()`, `in`, `contains`,
`subsetOf()`, which rest on `=`; empty and unequal-length collections.

### Tests (expected values from the pairing found by hand)

- Lists are written with `combine()`, never `|`, which drops equal items and
  promises no order.
- **T1** (`conformance/`; R4, R4B, R5 and without a model): §1's rows and every
  permutation of both sides of each; chains that need a path longer than one
  swap (`1, 1.4, 1.44` against `1.41, 1.444, 0.6`: greedy takes `1`–`1.41`,
  `1.4`–`1.444`, and `1.44` displaces both: `1.44`–`1.444`, `1.4`–`1.41`,
  `1`–`0.6`); no pairing (`(1 | 1.4) ~
  (1.4 | 7)`, false in every order); duplicates with `combine()`, since `|`
  drops them; a non-symmetric pair in each direction; strings, dates, mixed
  types and FHIR elements as controls.
- **T2** nested: the same lists as children, untyped, typed, and typed on one
  side only; primitives with an element beside the value; objects that hold
  decimals; `[1, 1.4]` against `[1, 0.6]` at each nested site, where `1`–`1`,
  written alike, must be undone (`1`–`0.6`; `1.4`–`1`), including equal
  elements beside the values; D6's parent and child, in both directions,
  `273.1 K` and `0 Cel` among them, and every row of D6's table under `~`
  and `!~`, on a known path against a known and an unknown one.
- **T3 (property)**, `internal/pairing`: over every bipartite graph up to 4 × 4
  and random ones up to 7 × 7, the answer equals an exhaustive search over
  permutations; no pair is asked twice after the greedy pass; any starting
  matching gives the same answer; random directed, non-transitive relations.
  At the engine, `nqeCollectionEquivalent`, the exhaustive oracle already in
  `conformance/`, over lists of decimals and quantities, once its rounding is
  corrected: `nqeRound` rounds negative ties toward zero, so `-1 ~ -1.5` is
  true to it (`-1.5` is `-2` at 0 places, false). It takes the signed
  `qeRound`, and the pair is pinned.
- **T4 (battery)** `collection-equivalence`, R4 and R5, raw, `-jobs 2`:
  expected answers written before the run, differences classified. Includes
  the validator's swapped pair, for its finding.
- **T5 (cost):** benchmarks against main for 2, 100 and 10,000 items: same
  order, reversed, no pairing, repeated values, and decimals built to need
  many paths. Counted, not timed: 100 left items that share 99 right ones,
  99 paired beforehand, one right item out of reach: at most 199 comparisons
  counted from the start of the search, the greedy pass's own apart
  (full rows make 10,000). And with the row limit lowered by the test, the
  answers equal the exhaustive ones on both sides of it, and no row is
  allocated above it.

### Mutations

M1 no augmenting search. M2 the search undoes one pair only. M3 a right item
used twice (the validator's reading). M4 the comparison called with its
operands swapped. M5 alike pairs never undone. M6–M10 the greedy loop restored
at each of the five sites. M11 `quantity` false again in `pairValues` (D6). M12
the row limit ignored (killed by T5's allocation check). M13 full rows
compared (T5's 199). M14 D6 on the known path only, `unknownEq` left false.

### Records

FP-48 and FP-49 fixed; the `decimals.json` paragraph of the
`typed-complex-equivalence` battery's README and its expected answers;
`FuzzEquivalentJSON`'s symmetry assertion, narrowed to pairs without a
directional quantity; a JAVA entry (a right item with no equivalent accepted) and a JS
entry (order dependent), if not already recorded; CONFORMANCE.md rows on `~`
between quantities and between complex values. Release `fix:` with migration
notes.

### Exit criterion

The answer of `~` between collections is the same under every permutation of
either side, at the five sites, in R4, R4B, R5 and without a model; T1–T5
green; M1–M14 killed; `make check` green.

## 3. Adversarial round 1 (Codex)

| # | Finding | Resolution |
|---|---|---|
| 1 | High: with a model, repeated nested Quantities are not compared as quantities | Confirmed by probe, and wider than reported (`[1 g]` against `[1000 mg]` too): D6, FP-49 |
| 2 | High: the bound counted comparisons, not scans or bytes; full rows cost 10^8 comparisons on repeated strings | Accepted: D3 (unvisited only, word reads), D5 (memory budget), T5, M12, M13 |
| 3 | Medium: mutual coverage also fits the words; the validator's direction not measured | Accepted: D1 argues it from "the same"; measured (`probe045b`) |
| 4 | Medium: null pairs alike and is not equivalent; shortcuts, slots and caches must stay; `!~` reverses | Accepted: D4 |
| 5 | Medium: weak witnesses, `\|` drops items, two more pins | Accepted: T1–T3, records |

## 3b. Adversarial round 2 (Codex)

Round 1's 3 and 4 closed; the hand-derived rows recomputed, all hold.

| # | Finding | Resolution |
|---|---|---|
| 1 | High: D6 turns `mg` against `Mg` from true to false | Confirmed; the new answer is the right one. "What changes" corrected, pinned |
| 2 | High: D6 does not say whether the single child or navigation governs | The single child does; table measured, pinned; the escaped key recorded as FP-50 |
| 3 | High: the bounds held only with the rows kept | D5 restated with separate bounds; the byte budget replaced by one limit on n |
| 4 | Medium: M12 and M13 had no test that kills them | T5: 199 comparisons, lowered limit |

## 3c. Adversarial round 3 (Codex): did not converge

No high finding. Round 2's four resolutions close, with four medium and one
low corrections of detail, waiting for the user (no fourth round):

| # | Finding | Proposed change |
|---|---|---|
| F1 | Medium: FP-50's key is written with two backslashes in D6's table, another property | One backslash in the JSON fixture; assert repeat, single and navigated (false, false, true) |
| F2 | Medium: D5 omits the alike pass of the nested sites, up to n² byte comparisons before the greedy pass, as today; "no pair twice" holds only up to the row limit | State both |
| F3 | Medium: T5's 199 counts from the start of the search (200 with the greedy pass's failed check) | Say where the count starts |
| F4 | Medium: the oracle T3 reuses, `nqeCollectionEquivalent`, rounds negative ties toward zero: `-1 ~ -1.5` true, where half away from zero gives -2, false | Use the signed `qeRound` in it, and pin that pair |
| F5 | Low: "What changes" for D6 names conversion only; equal quantities with other ids change too | Describe it by the single-child rule |

## 4. User decision (2026-12-27)

Round 3 closed by the user without a fourth round: F1–F5 applied above, plan
approved, FP-49 included. FP-50's test asserts the three literal answers
(repeat false, single false, navigated true) with the key written with one
backslash in the JSON.

## 5. Implementation

### Existing assertions changed (recorded before the change)

All follow from D1–D4: `~` is true where a one-to-one pairing exists.

| Test | Row | Old | New | Pairing |
|---|---|---|---|---|
| `TestKnownDeviationGreedyPairingOfCollections` (renamed `TestCollectionPairingOfQuantitiesDoesNotDependOnOrder`) | `(1 'g' \| 1.1 'g') ~ (1100 'mg' \| 1.4 'g')` | false | true | `1 g`–`1.4 g` (0 places, 1 and 1), `1.1 g`–`1100 mg` (1.1 and 1.1) |
| the same | nested `x ~ z`, the same lists as children | false | true | the same |
| `typed_complex_equivalence_test.go`, `mixedDecimalsFixture` | `referenceRange[0].low ~ component[0].low`, `[1.0, 1.1]` against `[1.1, 1.2]` | false | true | `1.0`–`1.2` (0 places), `1.1`–`1.1` |
| the same | swapped | false | true | `1.1`–`1.1`, `1.2`–`1.0` |

Test code changed without moving an answer: the oracle `nqeEquivalent` rounds
with the signed `qeRound` (`nqeRound` is gone; `-1 ~ -1.5` is pinned false);
`FuzzEquivalentJSON` asserts symmetry only on pairs where one side writes no
`"value"`, so no directional quantity. The plan named one direction, `Cel`
against `K`; a fuzz run found another, `0 '7'` against `0 '0'`, the same on main
(FP-51, recorded).

### Battery `collection-equivalence`

38 rows (19 expressions, R4 and R5), raw, `-jobs 2`, fhirpath.js 5.2.0 and
validator 6.10.2. Expected answers written before the run
(`difftest/collection_equivalence_test.go`); this engine answered all of them.
8 rows agree across the three.

| Rows | Difference | Class |
|---|---|---|
| 21 | fhirpath.js alone: pairs in order (`(1 \| 2) ~ (2 \| 1)` false), and compares repeated Quantities inside an element as objects | JS-18, JS-12 |
| 4 | Java alone: `(1 \| 1.4) ~ (1.4 \| 7)` and `1,1,2` against `1,2,2` true | JAVA-33 |
| 4 | this engine alone: the decimal lists of `obs.json`, both ways; both references compare a repeating child in order | set aside, CONFORMANCE.md (#207) |
| 1 | this engine alone, R5: `mg` against `Mg` inside `Device.property`, both references true. R5 has `value[x]` 1..1 there (StructureDefinition 5.0.0), so the row writes an array where the model has one value; in R4, where it is 0..*, the validator answers false as here | not followed: milligram is no megagram; the validator's R5 reading not investigated |

### Cost (T5)

`BenchmarkCollectionEquivalence` (`conformance/collection_equivalence_bench_test.go`),
this branch against main (`git archive main`), medians of 6 runs (2 and 100
items) and 3 (10,000). Three sites: navigated collections, a repeating child
without a model and with R4's.

| Case | 2 items | 100 items | 10,000 items |
|---|---|---|---|
| same order | -0 to +4% | -1 to +5% | -1 to +7% (1.11 to 1.19 ms nested) |
| reversed, collections | 0% | 0% | -2% |
| reversed, nested and typed | -5 to +11% | -2 to +1% | +28% nested (132 to 169 ms), +16% typed |
| repeated values | -4 to +3% | -4 to +3% | +2 to +7% |
| no pairing | +4 to +13% | -6 to +6% | +1% |
| no pairing, repeated values | +8 to +32% (2.5 to 3.4 µs) | +6 to +19% | +19 to +22% (28 to 34 ms) |
| many paths (§6: remeasured) | 4 to 6 µs, +2 to +39% | 66–133 µs to 2.1–3.0 ms | 6 ms to 16 s (collections), 0.55 s to 41 s (nested), 0.57 s to 32 s (typed) |

Causes, over 10%:
- reversed, 10,000 nested: the pairing of items written alike is now one
  routine's, so each of the 5·10^7 byte comparisons goes through an indirect
  call (CPU profile: the same `writtenAlike` and `memequal`, plus the closure).
  Kept: one routine for five sites.
- no pairing: "false" is now proved by a search, which compares again and, for
  repeated values, keeps rows (33 MB at 10,000, within D5).
- many paths: main stopped at the first item without a free partner and
  answered false; the answer is now true, after about 5·10^7 comparisons at
  10,000 items (9 GB allocated in all on a collection, 24 GB nested, each
  comparison of two numbers costing what it already did). This is D5's bound.
  **The "many paths" figures first written here came from an invalid fixture**
  (block 0 wrote `01`, `01.4`, `00.6`, not JSON numbers, so items were dropped,
  and nothing at the nested sites needed a search): see §6.

While measuring: the search's queue was appended to a field of the matcher,
which made every caller's closures escape to the heap (7 allocations more for
2 items reversed); it is written by index now.

The 10 s are no new order of cost: `Equivalent` over 10,000 decimals against the
same ones reversed, as many comparisons, takes 5.7 s on main and 6.0 s here (one
run each).

### Mutations

M1–M14 applied one at a time to a copy in the scratchpad; all killed. M4 (the
operands swapped), M6–M11 and M14 by `conformance`; M12 (the row limit) and M13
(full rows) by `internal/pairing`; M1–M3 and M5 by both.

## 6. Code review round 1

| # | Finding | Fix |
|---|---|---|
| 1 | Medium: `objectsEq` read the Quantity shape of both objects for every pair; 100 telecoms against 100 made 10,100 reads | `sideSlot` keeps the Quantity, or that there is none (`shaped`), so each object is read once a side. `TestEquivalentInReadsEachShapeOnce` counts them (`typedPair.shapeReads`), for telecoms and quantities. `BenchmarkCollectionEquivalenceOfContacts`: main 0.58 ms, before 1.43 ms, after 0.65 ms (+12%, the slots are larger: 152 against 141 KB). Untyped against untyped inside a modelled element still reads per pair through `ObjectValue.Equivalent`, as on main |
| 2 | Medium: the `paths` benchmark fixture was invalid JSON and needed no search nested | `[k, k.4]` against `[k.41, (k-1).6]`, k >= 1: `k` pairs with `k.41` or `(k-1).6`, `k.4` with `k.41` only, no block reaches another, nothing is written alike. Every shape's item counts and answer are asserted before timing and at 2 and 100 by `TestCollectionEquivalenceBenchmarkShapes`. §5 remeasured |
| 3 | Medium: the fuzz guard skipped symmetry on any two texts writing `"value"`, and missed an escaped key | `directionalQuantities` reads both texts and skips only where a Quantity (or number) of one against one of the other answers by direction; seeds for `K`/`Cel`, `0 '7'`/`0 '0'`, the escaped key and strings under `value`. §1's gram lists with `273.1 K` left and `0 Cel` right pinned: false, and true swapped (`1100 mg`–`1.1 g`, `1.4 g`–`1 g`, `0 Cel`–`273.1 K`) |
| 4 | Low: the search without `alike` survived | `TestAnEdgeIsAlikeOrEquivalent`: disjoint relations against the exhaustive search over their union (M15) |
| 5 | Low: `\|` operands, R5 cardinality, English test comments | `combine()` in the battery and the pin test, same answers; 1..1; comments in Spanish |

M1–M15 and one mutant for each of fixes 1–3 (the shape read for every pair; an
invalid number in `paths`; a directional string comparison under `value`), in a
scratch copy: all killed. Fix 4 is M15; fix 5 changes no behaviour. The battery,
rerun with its rows rewritten, gave the same classes (8 agree; 5, 21 and 4).

**The worst case is no new order of cost.** 2,000 nested decimals, one run each
(n² comparisons; 10,000 items cost about 25 times more): the same values
reversed and written otherwise (`5.5` against `5.50`), which main also pairs
one by one, take 0.7 to 0.9 s on main and 1.1 to 1.2 s here; the `paths` lists
take 1.0 to 1.1 s here, where main answers a wrong false in 0.03 s.

## 7. Code review round 2

One medium in a test and three lows; no production defect.

| # | Finding | Fix |
|---|---|---|
| 1 | Medium: `directionalQuantities` asked production `Quantity.Equivalent` which asymmetry to excuse, so a `~` broken one way from mg to g passed the fuzz | The exceptions are a list over the units as written (`directionalUnits`): K with Cel, [degR] with [degF] (one step size, different zeros), and two different bare-integer units (FP-51). `TestEquivalentJSONIsSymmetricBetweenMasses` asserts `4 g` against `4040 mg` (true) and `4600 mg` (false) both ways. A 60 s fuzz run (8.6 million execs) found no other pair |
| 2 | Low: `typedPair.shapeReads` existed only for a test | Removed. `sideSlot.shaped` takes the reader (`readShape` in production); `TestASideSlotReadsAShapeOnce` counts one read in three calls, for a Quantity and for none. It replaces `TestEquivalentInReadsEachShapeOnce` and holds the cache, not the number of slots a comparison makes, which `BenchmarkCollectionEquivalenceOfContacts` shows |
| 3 | Low: the benchmark's answer check stops `paths` on main | Its comment says main answers false there, and that §5 ran a copy in main without the check |
| 4 | Low: comments of the fuzz helper in English | In Spanish |

Mutants, all killed in a scratch copy: `~` false from mg to g only (by the fuzz seeds, and
by the mass test), no cache, cache of positive answers only, never reading, and a string
comparison that depends on direction. M1–M15 are detected by `internal/pairing` and
conformance tests, and neither they nor the code they mutate changed.

## 8. Code review round 3 (Codex): did not converge

M1–M15 all killed; round 2's fixes 2–4 closed; the reader costs nothing
measurable (627.6 against 628.5 µs, same allocations). No finding in production
code. Two medium ones, waiting for the user (no fourth round):

| # | Finding | Proposed change |
|---|---|---|
| R1 | The fuzz's exceptions match units as spelled, so `273.1 'K{a}'` against `0 'Cel'`, `273.1 '1.K'` against `0 'Cel'` and `0 '0.g'` against `0 'g'` would fail it; each is directional on main too | Turn the list round: assert symmetry only between units of families known to be symmetric, and keep the three pairs as seeds |
| R2 | CONFORMANCE.md's row on `~` between complex values still says a child is typed as without a model | The rule the file already states elsewhere: with a model, by it (plan 025) |

The user closed round 3 without a fourth round (2026-12-27): R1 and R2 applied.

- **R1.** `symmetryExpected` replaces the exceptions: symmetry is asked where
  each unit of one side and each of the other are the same or both in a list of
  masses, lengths and `1`. The three pairs are seeds, and `TestSymmetryExpected`
  holds that the demand is not empty.
  It caught my first version, which asked almost nothing; the fuzz then found
  FP-51 written in a text that is no JSON, the same on main, so symmetry is asked
  of valid JSON only. 60 s of fuzzing after that, 6.9 million inputs: none.
- **R2.** The row states the model-aware rule and links its section.

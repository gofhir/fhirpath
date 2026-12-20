# 034 — A nested FHIR Quantity is equivalent the same way in every position and order, without a model (FP-24, FP-25)

The two findings come from plan 023's review and are recorded in
`docs/upstream-findings.md`:

- **FP-24:** `~` converts a nested Quantity's units when it is a single child,
  but not when it is an item of an array.
- **FP-25:** `~` between a nested number and a nested Quantity object works in
  one direction only.

This plan also closes FP-26, which 031 fixed.

## 1. Prior review (2026-12-18)

### Measured on main (dd8f7a4)

The rows below are probes without a model over `Basic` with
`x.a = {"value":1,"unit":"g"}`, `y.a = {"value":1000,"unit":"mg"}`,
`z.a = [{"value":1000,"unit":"mg"}]`, `z1.a = [{"value":1,"unit":"g"}]`,
`n.q = 1`, `m.q = {"value":1,"code":"1"}`, `na.q = [1]` and
`ma.q = [m.q]`. The last two columns give the results of the two directions,
`l ~ r` and `r ~ l`.

| row | pair | `l ~ r` | `r ~ l` | defect |
|---|---|---|---|---|
| 1 | x, y (single child against single child) | true | true | — |
| 2 | x, z1 (single child against array item) | true | true | — |
| 3 | z, z1 (array item against array item) | **false** | **false** | FP-24 |
| 4 | n, m (number against Quantity object) | true | **false** | FP-25 |
| 5 | na, ma | true | **false** | FP-25 |
| 6 | n, ma | true | **false** | FP-25 |
| 7 | `1 'B' ~ 14 '1'` | false | false | FP-26, fixed by 031 |

Rows 1-3 together break the rule CONFORMANCE.md states: "A Quantity inside a
complex value is equivalent as a quantity too, so the answer does not depend
on how deep it sits". The same reasoning applies to its position. Row 3 is a
pair the engine also gets wrong through transitivity: x ~ z1 and x ~ y are
both true, yet z ~ z1 is false.

**Unaffected cases.** At the top level, without a nesting object,
`m.q ~ 1`, `1 ~ m.q`, `m.q ~ 1.0` and `1.0 ~ m.q` are all true, so the
evaluator is already symmetric there. **With a model (R4, R4B, R5)** the whole
object is compared through its typed children (plan 025). Two extensions,
`valueQuantity` 1 g against 1000 mg, are true in both orders, and
`valueInteger` against `valueQuantity` is false in both orders, because the
JSON names differ. Only the comparison without a model,
`types/json_equivalent.go`, has the two defects.

### Where they come from

- **FP-25:** a single child is read with `jsonValue` and compared with
  `left.Equivalent(right)` (`valueEquivalent`).
  - `Integer.Equivalent(ObjectValue)` falls through to `Integer.Equal`, which
    converts the object with `AsQuantity`.
  - `ObjectValue.Equivalent(Integer)` returns false because the other side is
    not an object (`types/object.go`, `Equivalent`).
  - So the outcome depends on which side is asked.
- **FP-24:** `pairInAnyOrder` compares two array items that are objects with
  `equivalentObjects`, field by field. It never asks whether they are
  Quantities. A single child goes through `rawEquivalent`, then
  `ObjectValue.Equivalent`, then `typedQuantity`, which does ask.

### Other engines

fhirpath.js 5.2.0, without a model, reads no object as a Quantity. It answers
false to every row of the table, including rows 1 and 2, in both orders. This
engine's reading of an object as a Quantity by its fields, without a model, is
a deliberate decision of plans 023 and 026, recorded in CONFORMANCE.md.

The HL7 Java engine needs a model. With a model, nothing in this plan changes
the answers, so a three-engine battery does not apply. Rows with a model will
be pinned as controls in the tests.

`gofhir/server` (frozen) uses this library. There is nothing to take from it.

### Specification

- **FHIRPath 3.0.0, Equivalence:** "For complex types, equivalence requires all
  child properties to be equivalent, recursively."
- **FHIRPath 3.0.0, Quantity Equivalence:** a number against a quantity is a
  quantity of unit `'1'`; "the dimensions of each quantity must be the same,
  but not necessarily the unit".
- Equivalence is reflexive and symmetric by its definition ("are the same"),
  so neither order of the operands can change the answer.

## 2. Plan

**Rule.** Without a model, a value nested in a complex value is equivalent by
one reading, whichever side asks and wherever it sits, single child or array
item:

- An object that is a Quantity by its type (`typedQuantity`: its type, its
  unit, its code or its system, the rule that holds today) compares as a
  Quantity. That applies against another Quantity, against a number, and
  against a Quantity array item.
- An object that is not a Quantity compares as the object it is. Against a
  number it is not equivalent, in either order.
  - This narrows today's one direction, `1 ~ {"value":1}` nested (an
    adjudication), which converts through `Integer.Equal`. CONFORMANCE.md
    already says "an adjudication nested in a complex value compares as the
    object it is".

**Change, in `types/json_equivalent.go`.**

1. `valueEquivalent`, which compares nested values, converts each operand
   before asking. An `*ObjectValue` that `typedQuantity` reads becomes its
   Quantity, and any other `*ObjectValue` stays an object, so a number never
   reaches `Integer.Equal` with an object. The comparison is then made the
   same way from either side.
2. `pairInAnyOrder`, in its branch for two objects, first tries the
   Quantity reading. If both objects are typed Quantities, it compares them as
   Quantities. Otherwise it uses `equivalentObjects`, as today. An object
   against a number in an array goes through `valuesEquivalent`, and so
   through change 1.

`ObjectValue.Equivalent` at the top level does not change: the evaluator is
already symmetric there (§1). This change does not touch `=`, which compares
objects by their JSON, as CONFORMANCE.md documents.

**Tests (conformance, every mode: R4, R4B, R5 and without a model).**

- **T1:** `TestNestedQuantityEquivalenceWithoutAModel`. Without a model, it
  runs every pair from a set of positions in both orders. The positions are a
  single child, an array of one item, and an array of two items in either
  order. The values are 1 g, 1000 mg, 2 g, the number 1, `{"value":1,"code":"1"}`,
  `{"value":1}` (an adjudication) and `{"value":1,"unit":"cm"}`.
  - The expected answer comes from an oracle that reads the specification as
    recorded. Each value is a Quantity in grams, unit `'1'` or cm, or an
    adjudication or a number. Two values are equivalent when both are
    Quantities of the same dimension with equal value, or when both are
    numbers that are equal. An adjudication is equivalent only to one written
    alike. Arrays pair in any order and must have the same length.
  - Hand-written rows cite the sections above, including the seven rows of the
    §1 table.
- **T2:** `TestNestedQuantityEquivalenceIsSymmetric`. Every pair of T1, in
  both modes, must give the same raw result in both orders, with or without a
  model.
- **Controls with a model:** the extension rows of §1. Their answers do not
  change.

**Mutations, in a copy.**

- M1: undo change 1. T1 and T2 must fail on rows 4-6.
- M2: undo change 2. T1 must fail on row 3.
- M3: in the oracle, treat an adjudication as a Quantity. T1 must fail.
- M4: make `valueEquivalent` read only the left operand as a Quantity. T2 must
  fail.

**Docs.**

- CONFORMANCE.md: the nested-Quantity paragraph gains position, single child
  or array item, and the order of the operands, plus the adjudication against
  a number.
- `docs/upstream-findings.md`: close FP-24 and FP-25 with 034, and FP-26 with
  031.

**Exit criterion.** T1 and T2 pass in every mode, the controls with a model do
not change, M1-M4 make the tests fail, and `make check` passes.

**Out of scope.** Equality between objects (`=`), and choice elements whose
JSON names differ (`valueInteger` against `valueQuantity`, false in both
orders, a separate question).

**Dependencies.** None.

**Rule-5 exceptions.** None. No FHIR type is named; the reading is
`typedQuantity`'s, which plan 033 ties to the specification.

## 3. Implementation and mutations

**Code** (`types/json_equivalent.go`):

1. `valueEquivalent` reads each operand with `nestedQuantity` (an
   `*ObjectValue` that `typedQuantity` reads becomes its Quantity). If exactly
   one side is still an object, the answer is false, so a number never reaches
   `Integer.Equal` with an object.
2. `pairInAnyOrder` takes its per-item comparison from the new
   `itemsEquivalent` (extracted to keep `gocyclo` under its limit). Two objects
   that are both typed Quantities (`quantityItems`) compare as Quantities; any
   other pair of objects uses `equivalentObjects`, as before.
3. `types/object_equality_symmetry_test.go` pinned the FP-25 asymmetry
   (`{q:1} ~ {q:quantity}` true, the reverse false); it now expects true both
   ways.

`ObjectValue.Equivalent` at the top level and `=` are unchanged.

**Tests** (`conformance/nested_quantity_equivalence_test.go`): T1 (oracle over
7 values × 4 positions × 4 positions, both operand orders), T2 (symmetry with
and without a model), the seven rows of §1 by hand, and the controls with
R4, R4B and R5 (extension `valueQuantity` 1 g against 1000 mg true both ways,
`valueInteger` against `valueQuantity` false both ways). The oracle is code in
the test and never calls the engine. Single child against array of two is
false: a single child is a collection of one and lengths differ.

**Before the fix** (run on the unchanged production code): T1 failed in
single/single, single/array-of-one, array-of-one/single, array-of-one/array-of-one
and the four array-of-two combinations; T2 failed without a model; the
hand-written rows failed on `z ~ z1`, `z1 ~ z`, `m ~ n`, `ma ~ na`, `ma ~ n`,
`n ~ adj` and `na ~ adja`. The model controls passed before and after.
Also failing, which §1 did not list: a single-child Quantity against an array
item Quantity of another unit (`1 g` against `[1000 mg]`), the same family as
FP-24.

**Mutations**, in a scratch copy, tests `TestNestedQuantityEquivalence*`:

| mutant | result |
|---|---|
| M1 undo change 1 (`valueEquivalent` as before) | T1, T2 and the hand-written rows fail |
| M2 undo change 2 (`quantityItems` branch disabled) | T1 and the hand-written rows fail (`z ~ z1`) |
| M3 oracle reads an adjudication as a Quantity of unit `'1'` | T1 and T2 fail |
| M4 `valueEquivalent` reads only the left operand as a Quantity | T1, T2 and the hand-written rows fail |

Every mutant is killed.

### Symmetry, with one exception

Equivalence is symmetric by definition, and every nested pair above answers the
same in both orders, with one exception the text mandates: the tie rule of
Quantity Equivalence, "choose the unit of the operator's left argument", for a
pair with no conversion factor. `{"q":1.5 'Cel'} ~ {"q":274.6 'K'}` is true and
the reverse false, and a singleton array now carries the same answer as a single
child. It is pinned by hand rows (`cel ~ kel`, `cela ~ kela`) and by
`TestObjectEqualityKeepsTheDirectionsOfItsChildren`. Read the symmetry claims
in §2 and §3 with this exception.

### Code review round 1

| # | finding | resolution |
|---|---|---|
| H1 | A key written with an escape, `{"\u0076alue":1,"unit":"g"}`, was equivalent on main and false after the change: only one side read as a Quantity, and `valueEquivalent` refused an object against a Quantity | accepted, fixed: two objects compare as `ObjectValue.Equivalent` (as Quantities only when both are); an object against a non-object is a Quantity or false. Hand rows `e1`/`e2`, single child and array of one, both orders |
| H2 | Pairing in `pairInAnyOrder` is greedy, so nested Quantities can answer by order | rejected: the limit is documented in CONFORMANCE.md and the top level answers identically. Measured: `[1 g, 1.1 g]` against `[1.4 g, 1100 mg]` is true and against `[1100 mg, 1.4 g]` false, as `(1 'g' \| 1.1 'g') ~ (1.4 'g' \| 1100 'mg')` and its reverse at the top level. (The first example proposed, `[1100 mg, 1200 mg]`, measured false in both orders, so it is not used.) |
| H3 | A singleton array carries the left-unit tie (`Cel`/`K`) | rejected: the text mandates the tie; pinned as above |
| H4 | Three production mutants survived (`Equal` for `Equivalent` in arrays, a left Decimal rejected, a matched right item reused) | accepted: the oracle now rounds to the least precise operand (same unit; across units only exactly equal or at least one unit of the less granular apart, the rest left out), with values `1.1 g` and `1.0`; hand rows for `[1 g, 1 g]` against `[1000 mg, 2 g]` / `[1000 mg, 1000 mg]` and `[1 g]` against `[1.1 g]` |

### Mutations after round 1

Each applied alone in a scratch copy, tests `TestNestedQuantityEquivalence*`;
every one fails a test:

| mutant | failing tests |
|---|---|
| M1 undo change 1 | WithoutAModel, IsSymmetric, Headlines |
| M2 undo change 2 | WithoutAModel, Headlines |
| M3 oracle reads an adjudication as a Quantity | WithoutAModel, IsSymmetric |
| M4 only the left operand read as a Quantity | WithoutAModel, IsSymmetric, Headlines |
| M5 `Equal` for `Equivalent` in arrays | WithoutAModel, Headlines |
| M6 reject a left Decimal | WithoutAModel, IsSymmetric |
| M7 reuse a matched right item | Headlines |
| M8 revert fix 1 (escaped key) | Headlines |

### Code review round 2

| # | finding | resolution |
|---|---|---|
| R2-1 | Quantity recognition needed the literal `"value"`: nested `{"value":1,"unit":"g"} ~ {"\u0076alue":1000,"unit":"mg"}` was false in both orders (and `1 ~ {"\u0076alue":1,"code":"1"}` one way only) while the same objects at the top level are true | accepted: pre-existing on main nested, but it contradicts this plan's position promise. `mayHoldQuantity` (`types/object.go`) skips the Quantity reading only when the data holds no `"value"` and no backslash; `typedQuantity` and `quantityItems` both use it. Hand rows for escaped value and unit keys, single child and array of one, against a Quantity and against a number, both orders |
| R2-2 | The oracle rounded base-unit magnitudes and counted trailing zeroes | accepted: same-unit pairs compare the written values in their own unit, precision without trailing zeroes (3.0.0 Equivalence, decimals). Rows `1000 mg ~ 1400 mg` false, `1.0 g ~ 1.4 g` true |
| R2-3 | Cross-unit array pairs were skipped by the oracle, so two mutants survived (M9 `Equal` when the units differ, M10 whole-unit rounding) | accepted: `TestNestedQuantityEquivalenceFollowsTheTopLevel`, a metamorphic relation (nested, single child and array of one, equals the top-level `~` between the same literals, in the same order) over 1 g/1000 mg, 4 g/4040 mg, 1.1 g/1000 mg, 1 g/1400 mg, 2 g/1000 mg and 1 cm/10 mm, plus the literals `4 'g' ~ 4040 'mg'` true and `1.1 'g' ~ 1000 'mg'` false in both orders |
| R2-4 | CONFORMANCE.md stated operand order without the tie | accepted: qualified with `[1.5 'Cel'] ~ [274.6 'K']` |
| R2-5 | Row `n ~ x` used different child names (`q`, `a`), so it could not detect a dimension error | accepted: `nq ~ x` over `{"a":1}` |
| R2-6 | An English comment in `types/object_equality_symmetry_test.go` | accepted: in Spanish |

Mutations after round 2 (each alone, in a scratch copy; every one fails a test
except M8):

| mutant | failing tests |
|---|---|
| M1 undo change 1 | WithoutAModel, IsSymmetric, Headlines |
| M2 undo change 2 | WithoutAModel, Headlines, FollowsTheTopLevel |
| M3 oracle reads an adjudication as a Quantity | WithoutAModel, IsSymmetric |
| M4 only the left operand read as a Quantity | WithoutAModel, IsSymmetric, Headlines |
| M5 `Equal` for `Equivalent` in arrays | WithoutAModel, Headlines, FollowsTheTopLevel |
| M6 reject a left Decimal | WithoutAModel, IsSymmetric |
| M7 reuse a matched right item | Headlines |
| M8 revert round 1's fix 1 | survived after round 2; killed in round 3 by the `0` against `1e-1001` rows (see below) |
| M9 `Equal` when the units differ, in arrays | Headlines, FollowsTheTopLevel |
| M10 whole-unit rounding when the units differ, in arrays | Headlines, FollowsTheTopLevel |
| M11 revert `mayHoldQuantity` to `"value"` alone | Headlines |

### Code review round 3

Round 3 did not converge; on 2026-12-19 the user decided to apply these three
fixes and close without a fourth review round.

| # | finding | resolution |
|---|---|---|
| R3-1 | `mayHoldQuantity` accepted any backslash, so an escaped quote in a narrative `div` forced `Type()` inference on every pairing | fixed: it asks `hasValueLetterEscape` (a `\u00XX` escape of a letter of "value") instead. `BenchmarkEquivalentEscapedNarrative` (32 objects with an escaped `div`, ids reversed and in another case), `-benchmem -count=5`: round-2 code 340–380 µs/op (median 346), 175,931 B/op, 1212 allocs/op; fixed code 108–127 µs/op (median 111), 40,711 B/op, 156 allocs/op |
| R3-2 | M8 was not equivalent: `{"q":{"value":0,"unit":"g"}}` against `{"q":{"value":1e-1001,"unit":"g"}}` reads as a Quantity on one side only (the other exceeds the decimal digits), and child by child both values round to zero | fixed in the tests: rows `bx ~ by` and `by ~ bx`, true (FHIRPath 3.0.0 Equivalence, decimals: the precision of the least precise operand). M8 now dies |
| R3-3 | A mutant rejecting as Quantity any object with an escaped `\u0075nit` survived | fixed in the tests: `{"value":1,"unit":"g"}` against `{"value":1000,"\u0075nit":"mg"}`, single child and array of one, both orders, true. M12 dies |

Mutations after round 3 (each alone, in a scratch copy; M12 is the mutant of
R3-3): M1 `WithoutAModel`, `IsSymmetric`, `Headlines`; M2 `WithoutAModel`,
`Headlines`, `FollowsTheTopLevel`; M3 `WithoutAModel`, `IsSymmetric`; M4
`WithoutAModel`, `IsSymmetric`, `Headlines`; M5 `WithoutAModel`, `Headlines`,
`FollowsTheTopLevel`; M6 `WithoutAModel`, `IsSymmetric`, `Headlines`; M7, M8,
M11 and M12 `Headlines`; M9 and M10 `Headlines`, `FollowsTheTopLevel`. Every
mutant fails a test.

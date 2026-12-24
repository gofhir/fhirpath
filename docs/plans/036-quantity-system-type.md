# 036 — A FHIR Quantity is no System.Quantity to is() and as(), nor a System Quantity a FHIR.Quantity (FP-16)

Branch `fp16-quantity-system-type`.

## 1. Prior review (2026-12-23)

### The text

- **FHIRPath 3.0.0, Models:** "the type names within each model are prefixed
  (or namespaced) with the name of the model … The system types defined within
  FHIRPath directly are prefixed with the namespace `System`." A type specifier
  "can have qualifiers, e.g. `FHIR.Patient`, where the qualifier is the name of
  the model". `is` is true "if the type of the left operand is the type
  specified in the second operand, or a subclass thereof"; `as` returns the
  operand under the same condition.
- **FHIR's FHIRPath page** (R4 and R4B §2.9.1.2, R5 §2.1.9.1.2; pinned in
  `conformance/testdata/spec-cases/.spec/fhir-r4.txt`, `fhir-r4b.txt`,
  `fhir-r5.txt`): the conversion table ends with the row `FHIR.Quantity` →
  `System.Quantity (see below)`, and the conversion is explicit only for
  `is()`: `Patient.name.given.is(System.string).not()`. R4 and R4B add that
  `as()` "does not have such restrictions", R5 says it of `ofType()`. §2.9.1.3
  / §2.1.9.1.3 conditions the Quantity mapping on a UCUM code.
- Plan 018 (2026-11-03): for a FHIR primitive, the user chose reading 3 ("valid"
  means no error) with both references: `as()` with a System type answers as
  `is()`, empty, in every version. Plan 017: `ofType()` keeps a FHIR primitive
  by the conversion table of its version. 017 and 018 both left the Quantity row
  out (FP-16).

### This engine (main, 041d70c)

Measured with the R4, R4B and R5 models and without a model, the same in all
four:

| Expression | Here |
|---|---|
| `Observation.value.is(System.Quantity)`, `value is System.Quantity` (valueQuantity) | true |
| `Observation.value.as(System.Quantity)`, `value as System.Quantity` | the Quantity |
| `Observation.value.ofType(System.Quantity)` | the Quantity |
| `Condition.onset.is(System.Quantity)` / `.as` / `.ofType` (onsetAge) | false / [] / [] |
| `(5 'mg').is(FHIR.Quantity)`, `(5 'mg') is FHIR.Quantity` | true |
| `(5 'mg').as(FHIR.Quantity)`, `.ofType(FHIR.Quantity)` | `5 'mg'` |
| `Observation.value.is(System.quantity)` / `.as(...)` | false / [] |

The cause is `TypeMatchesWithModel` (`eval/evaluator.go` ~2857): the FHIR-vs-System
guard applies to primitives only ("A complex type such as Quantity is spelled
the same in both namespaces, and an Age is still a Quantity"), and the bare
names then compare equal. An Age escapes only because its type name is `Age`.

### The references

Battery `difftest/batteries/quantity-type-operators` (132 cases, R4 and R5
models, fhirpath.js 5.2.0 and the HL7 validator 6.10.2, run 2026-12-23,
`make three-engine BATTERY=batteries/quantity-type-operators/battery.tsv
DIFFTEST_ARGS="-jobs 2 -v"`): 48 agree, 30 this engine alone, 16 fhirpath.js
alone, 38 Java alone (most of those 38 are Java's text form `5.4 'mg'` for a
FHIR Quantity, not an answer).

- **Both references, R4 and R5, on `Observation.value`,
  `referenceRange.low`, a component's valueQuantity with a UCUM code and one in
  a local unit with no system:** `x is System.Quantity` false,
  `x.as(System.Quantity)` and `x as System.Quantity` empty.
- **`x.is(System.Quantity)` (function form):** fhirpath.js false, Java true.
  Java's operator answers false for the same item: Java is not coherent with
  itself (as in 018, `value is DateTime` false and `value.is(DateTime)` true).
- **`(5 'mg') is FHIR.Quantity`:** both false. Function form `.is(FHIR.Quantity)`:
  fhirpath.js false, Java true (the same incoherence). `.as(FHIR.Quantity)`
  and `.ofType(FHIR.Quantity)`: fhirpath.js empty, Java keeps.
- **`x.ofType(System.Quantity)` on a FHIR Quantity:** fhirpath.js keeps it (UCUM
  or not), Java drops it (JAVA-17's pattern). On an Age, all three drop it.
- **Unqualified `Quantity`**, both directions: all three answer true / keep.
- **`System.quantity`** (lower case): both references raise an error; this
  engine answers false / empty.

### gofhir/server

It uses this library (v1.14.0) with no type rule of its own. Nothing to take.

## 2. Plan

### Decisions

- **D1 (is/as, FHIR to System):** an item read from the resource as a FHIR
  complex type (an `ObjectValue`: Quantity, Age, Duration, …) is no type of the
  System namespace. `is(System.X)`, `is System.X`, `as(System.X)`, `as System.X`
  answer false / empty for it, in every version and without a model. This is
  what both references answer for the operator forms, and what fhirpath.js
  answers for all of them; it is 018's reading carried to the table's last row.
- **D2 (System to FHIR):** a System value (a quantity literal, a computed
  quantity, `toQuantity()`) is no type of the FHIR namespace.
  `is(FHIR.Quantity)`, `is FHIR.Quantity`, `as(FHIR.Quantity)`,
  `ofType(FHIR.Quantity)` (and any other `FHIR.`-qualified name) answer false /
  empty. ValueTypeMatches already says this of a System primitive ("'abc' is a
  System.String and not a FHIR.string"); this extends it to a System Quantity.
  Both references answer it for the operator; fhirpath.js for all forms.
- **D3 (ofType(System.Quantity) left as it is, out of scope; round 1, A1,
  A2):** today it keeps an item whose type name is `Quantity` and drops its
  specializations: with a model, a UCUM Age or Duration is dropped and a
  Quantity in a local unit kept. Without a model it depends on the route, not
  the JSON (round 2, B1, measured): `Condition.onset` over `onsetAge` keeps the
  type `Age` from the choice key and is dropped; `expectedSupplyDuration`
  with the same JSON is inferred `Quantity` and kept. That is fhirpath.js's answer for Quantity
  and all three references' for Age, but no text establishes it: the mapping
  is conditioned on a UCUM code and `ofType()` takes subclasses. It is a
  compatibility answer, not a spec-derived one. 036 does not change it and adds
  no table row (so no hand-written Quantity row, no rule-5 question). It is
  logged as **FP-35** for its own increment, with the choice between the
  text's reading (UCUM Quantity and its specializations), Java's (none) and
  today's. The D1 guard goes in the is()/as() paths only, so ofType's answer
  stays byte-for-byte; a test pins today's ofType answers as a known state
  (`TestOfTypeSystemQuantityIsKnownState`, labelled policy-derived).
- **Guard placement (round 2, B2):** `isAnyType` keeps precedence, so
  `System.Any` is every item. D1 goes in `ValueTypeMatches` (is) and
  `castCollection` (as, both forms) before the shared `castMatches`, which
  `ofTypeMatches` also reaches, so ofType's answer to `System.` names does not
  change. D2 goes where it also reaches ofType, so `ofType(FHIR.Quantity)` on a
  System value changes.
- **D4 (unchanged):** unqualified `Quantity`, `Any`, `System.Any` (every item;
  round 1, A4), `System.quantity` (017's D4d), `type()`. D1 and D2 apply only
  to names written with an explicit `System.` or `FHIR.` qualifier.

### Visible change

R4, R4B, R5 and no model: `x.is(System.Quantity)`, `x is System.Quantity`,
`x.as(System.Quantity)`, `x as System.Quantity` on a FHIR Quantity become false /
empty; `q.is(FHIR.Quantity)`, `q is FHIR.Quantity`, `q.as(FHIR.Quantity)`,
`q as FHIR.Quantity`, `q.ofType(FHIR.Quantity)` on a System quantity become false / empty. CONFORMANCE.md says
so; the commit message carries it into the release-please CHANGELOG.

### Tests (step 5)

Each row is labelled by where its expected value comes from: **ref** (both
references agree, or fhirpath.js where Java contradicts its own operator, from
the battery), **text** (the cited sentence decides) or **policy** (a known state
pinned on purpose). None comes from running this engine.

- **T1** `conformance/quantity_system_type_test.go`, R4, R4B, R5 and without a
  model, with separate expectations without a model (round 1, A3):
  - Items: `Observation.value`, `referenceRange.low`, a UCUM and a local-unit
    component, the expression `Condition.onset` over an `onsetAge` fixture and
    `expectedSupplyDuration` carrying the
    **same JSON** (A3), a Distance and a Count where the version has one,
    `Extension.valueQuantity`, a contained Observation's value reached by
    `children()` and `descendants()` (A7), Range bounds and Ratio parts with a
    value only (A3).
  - Literals and computed values, each first asserted to be one System
    Quantity (A5): `5 'mg'`, `1 year`, `(2 'mg' * 3)`,
    `'5 \'mg\''.toQuantity()`, `42.toQuantity()`, and
    `Observation.value.toQuantity()` (the same source item, System namespace).
  - Type names, each separately (A4): `System.Quantity`, `FHIR.Quantity`,
    `Quantity`, `Any`, `System.Any`, `System.quantity`, `SYSTEM.Quantity`.
  - Forms: `is()`, `is`, `as()`, `as`, `ofType()`.
  - Kept items keep their provenance (A7): after `ofType(...)` and `as(...)`,
    `type().namespace`, `id` and `extension` of the item are those of the input.
- **T1b** (cardinality, A6, B6): empty input; a FHIR Quantity combined
  with a literal by `combine()`, its count asserted to be two first, under `as(System.Quantity)` and `as(FHIR.Quantity)`: an error in
  R5, a filter in R4, R4B and without a model, and the survivor's namespace
  asserted.
- **T1c** (public callers, A7, B3, B4): the registry's
  `funcs.Get("as"/"is"/"ofType")` called directly, with positive controls in
  both namespaces (a FHIR Quantity kept by `FHIR.Quantity`, a System quantity
  kept by `System.Quantity`) beside the negatives. `Analyze` returns only an
  error, so for the `where(... is System.Quantity)` and
  `select(as(FHIR.Quantity))` chains T1c asserts that they analyze without error
  and then evaluates them against a fixture to assert the survivors.
- **T2** (corpus, `corpusdiff`, pinned example packages R4, R4B, R5): every
  element a snapshot declares `Quantity` or one of its specializations (read
  from the package's StructureDefinitions, not from `item.Type()`, A3), in every
  example: `is(System.Quantity)` false, `as(System.Quantity)` empty,
  `is(FHIR.Quantity)` true, `is(Quantity)` true (A8). A floor per release **and
  per declared type** present in the corpus (A8).
- **T3** (metamorphic): `x is T` = `x.is(T)`, `x as T` = `x.as(T)`,
  `x.as(T).exists()` = `x.is(T)` over the T1 Quantity singletons only (A6, B6),
  `x.ofType(T)` ⊇ `x.as(T)`.
- The battery gains R4B where `battery.go` allows it, and the Duration and
  local-unit specialization rows; CONFORMANCE.md lists the rows not followed.

### Mutations (step 7)

Each records the assertion that fails.

- M1: drop D1's guard → T1, T2.
- M2: drop D2's guard → T1.
- M3: D1's guard also in ofType's path → `TestOfTypeSystemQuantityIsKnownState`.
- M4: D1/D2 applied to unqualified `Quantity` → T1, T2 (`is(Quantity)`).
- M5: D2 applied to `System.`-qualified names → T1 and the positive spec case
  `REQ-CONVERSIONS-011-a` (`spec-cases/conversions.xml`); the official
  `System.Quantity` cases are negative and do not catch it (B5).
- M6: `Any`/`System.Any` routed through D1 → T1.
- M7: T2 skips one populated specialization (Age) → its per-type floor. The
  floors are pinned per release and type in the test, independent of the
  traversal, and a type missing from the count reads as zero (B5).
- M8: the registry's namespace guard bypassed while qualified-name matching is
  kept → T1c's cross-namespace negative (a System quantity cast by the
  registry's `as` to `FHIR.Quantity` is empty) (C2).
- M10: the registry's `as` back to its exact name comparison
  (`funcs/aggregate.go`) → T1c's same-namespace positives (C2).
- M9: the R5 singleton check moved after the filter → T1b.

### Docs

CONFORMANCE.md (a section beside 017's and 018's; "Measured, and not
followed" rows), CHANGELOG, `docs/upstream-findings.md` (FP-16 closed by 036;
FP-35 opened (D3); JAVA-22: the `is` operator and `.is()` disagree on a
qualified type, measured on Quantity and on 018's DateTime; JS-14:
`ofType(System.Quantity)` keeps a Quantity but not an Age).

### Exit criterion

T1, T1b, T1c, T2, T3 pass; M1–M10 make them fail; the battery's "this engine alone"
group is empty except the rows D4 keeps on purpose; `make check` passes.

### Out of scope

- `ofType(System.Quantity)` (D3, FP-35).
- Unqualified names resolving model-first ("the context-specific model is
  searched first", FHIRPath 3.0.0): all three answer true both ways.
- `System.quantity` erroring as both references do.

### Dependencies and rule-5 exceptions

None. No type name is written by hand: D1 and D2 are namespace rules
(a complex FHIR item against `System.`, a System value against `FHIR.`).

## 3. Adversarial round 1 (Codex, 2026-12-23)

Eight findings. Verified by a probe where cheap.

- **A1 (high), accepted:** D3 presented a compatibility answer as the text's.
  D3 now leaves ofType untouched and opens FP-35.
- **A2 (high), accepted, moot:** the table row would have been hand-written and
  `primitiveConvertsTo` accepts `Quantity` by name. No row is added (D3).
- **A3 (high), accepted, measured:** without a model an `expectedSupplyDuration`
  with a unit types `Quantity`, so `is(System.Quantity)` is true there and with
  a model `Duration`, false. T1 has separate no-model expectations; T2 reads
  declared types from the packages.
- **A4 (high), accepted:** `Any`, `System.Any` and bare `Quantity` stay outside
  D1/D2; each spelling tested separately (D4, T1).
- **A5 (high), accepted, measured:** `'5 mg'.toQuantity()` is empty;
  `'5 \'mg\''.toQuantity()` is `5 'mg'`. T1 asserts each control is one System
  Quantity first.
- **A6 (medium), accepted:** T1b, and T3 restricted to singletons.
- **A7 (medium), accepted:** T1c, provenance, extensions and contained items.
- **A8 (medium), accepted:** unqualified assertions in T2, per-type floors, M7,
  and the failing assertion per mutant.

## 3b. Adversarial round 2 (Codex, 2026-12-23)

A1, A2, A4–A8 hold. Six findings:

- **B1 (high), accepted, measured:** without a model `Condition.onset` keeps
  `Age` from the choice key (dropped by ofType), while `expectedSupplyDuration`
  with the same JSON is `Quantity` (kept). D3 and T1 pin both routes.
- **B2 (medium), accepted:** guard placement and `System.Any` precedence
  stated; `q as FHIR.Quantity` added to the visible change.
- **B3 (medium), accepted:** T1c analyzes and then evaluates.
- **B4 (medium), accepted:** registry positive controls; M8 redefined.
- **B5 (medium), accepted:** M5 names its positive witness; M7's floors are
  independent of the traversal.
- **B6 (low), accepted:** T3 over the T1 Quantity singletons; T1b's count
  asserted.

## 3c. Adversarial round 3 (Codex, 2026-12-23) — did not converge

B2, B3, B5 closed. Two mediums remain, both confirmed against the plan text;
per the three-round cap, the user decides:

- **C1 (medium):** T1 names the expression `Condition.onsetAge`, which without a
  model reads the key directly and infers `Quantity`; B1's route is the
  expression `Condition.onset` over the key `onsetAge`. Proposed fix: T1 uses
  `Condition.onset` with an `onsetAge` fixture and asserts
  `ofType(System.Quantity).count()` 0 there and 1 for `expectedSupplyDuration`
  with identical JSON.
- **C2 (medium):** M8's witness is wrong: bypassing the namespace guard while
  keeping qualified-name matching leaves the same-namespace positives passing;
  the cross-namespace negative (a System quantity cast by the registry to
  `FHIR.Quantity` is empty) catches it. The positives catch a different
  regression (the registry's `as` back to its exact comparison,
  `funcs/aggregate.go:354`). Proposed fix: M8 with the negative as witness, and
  M10 (exact comparison restored) with the positives.

**Decision (2026-12-24):** the user approved the plan with C1 and C2 applied as
proposed, without a fourth round. In T1, the no-model route asserts
`Condition.onset.ofType(System.Quantity).count()` 0 over `onsetAge` and
`expectedSupplyDuration.ofType(System.Quantity).count()` 1 with identical JSON.

## 4. Implementation and mutations (2026-12-24)

### Files

- `eval/evaluator.go`: D1 `fhirItemAsSystemType` (a complex `ObjectValue` against a
  `System.`-qualified name, `isAnyType` outside) in `ValueTypeMatches` and in the
  new `castItemMatches`, which `castCollection` and the exported
  `(*Context).CastMatches` share; D2 `systemQuantityAsFHIRType` (a
  `types.Quantity` against a `FHIR.`-qualified name) in `ValueTypeMatches` and in
  `castMatches`, so `ofType()` reaches it and D1 stays out of `ofType()`.
- `funcs/aggregate.go`: the registry's `as` calls `ctx.CastMatches` (it compared
  `item.Type() == typeName`).
- Tests: `conformance/quantity_system_type_test.go` (T1, T1b, T1c, T3, provenance,
  `TestOfTypeSystemQuantityIsKnownState`), `corpusdiff/quantity_system_type_test.go` (T2).
- Battery: `difftest/batteries/quantity-type-operators/battery.tsv` gains 52 rows
  over `medreq.json` (Duration, identical JSON to the `onsetAge`) and
  `medreq-local.json` (a Duration in a local unit); the three-engine comparison
  has not been run for them.
- Docs: CONFORMANCE.md (section, four "Measured, and not followed" rows),
  `docs/upstream-findings.md` (FP-16 closed, FP-35, JAVA-22, JS-14).

Deviations: no Distance or Count item in T1 (no fixture version declares one on a
path the T1 fixtures reach; T2 carries a floor only for the types the examples
hold, Quantity, Age and Duration). The battery stays at R4/R5, as `battery.go`
allows no R4B. For `System.quantity` on a System quantity the engine answers
false (the plan only measured the FHIR item); pinned as policy, D4.

### Mutations

Each run in a copy of the repo (`scratchpad/mut036`), targeted tests only.

| Mutant | Fails | Killed |
|---|---|---|
| M1 D1 guard dropped | T1 `TestFHIRQuantityIsNoSystemQuantity`, T1b, T1c; T2 (`select($this.as(System.Quantity))` = 1) | yes |
| M2 D2 guard dropped | `TestSystemQuantityIsNoFHIRQuantity`, T1b, T1c | yes |
| M3 D1 also in ofType's path | `TestOfTypeSystemQuantityIsKnownState` | yes |
| M4 D1/D2 on unqualified `Quantity` | T1 (both), provenance, T3, `TestSpecCases`; T2 (`is(Quantity)` = 0) | yes |
| M5 D2 on `System.`-qualified names | T1 System side, T1b, T1c, provenance, `REQ-CONVERSIONS-011-a` to `-e` | yes |
| M6 `Any` routed through D1 | `TestFHIRQuantityIsNoSystemQuantity` (`as(Any)`, `as(System.Any)`) | yes |
| M7 T2 skips Age | T2 per-type floor (`0 Age items, want at least 4`) | yes |
| M8 registry namespace guard bypassed | T1c: FHIR item `as(System.Quantity)` and System item `as(FHIR.Quantity)` kept | yes |
| M9 R5 singleton check after the filter | T1b (no error in R5) | yes |
| M10 registry `as` back to exact comparison | T1c positive controls | yes |

No mutant survived.

### Verified by the orchestrator (2026-12-24)

- `make check`: rc=0, lint 0 issues in the three modules, every package ok.
- Battery after the change (184 cases, `make three-engine
  BATTERY=batteries/quantity-type-operators/battery.tsv DIFFTEST_ARGS="-jobs 2 -v"`):
  126 agree; this engine alone differs only on `System.quantity` with `as()` and
  `ofType()` (both references error; kept by D4); fhirpath.js alone on
  `is(System.quantity)` (its error); Java alone on its function-form `.is()`,
  its `ofType(System.Quantity)` (D3), `type().namespace` and its text form of
  a FHIR Quantity. Every Duration and local-unit row agrees across the three.

### Code review round 1

| # | Finding | Decision |
|---|---|---|
| 1 | The registry's `as` filtered without the R5 singleton rule | accepted: `(*Context).CheckAsSingleton` (nil-safe, exported), used by the evaluator's `checkAsSingleton` and by `fnAs` before filtering. T1b calls `funcs.Get("as")` with the mixed input: the singleton error in R5, one item of the requested namespace in R4, R4B and without a model |
| 2 | `*types.Quantity` pointers not handled by D2 | rejected: no System value is handled by pointer anywhere; `types.SystemValue` switches on value types only, and `NewQuantity` yields values |
| 3 | T2 derived its expectations from the evaluator, and missed embedded resources and datatypes | accepted: T2 walks the source JSON against the StructureDefinitions of the package (resources, datatypes, backbones, contentReference, embedded resources: Bundle.entry.resource, contained, Parameters), resolving choice keys by suffix. The per-release and per-type counts (R4 1815/35/36, R4B 1863/35/37, R5 1969/35/40 for Quantity/Age/Duration) are compared with the floors before anything is evaluated; each place is then evaluated as a root typed with its declared type. About 4 s for the three releases |
| 4 | T1 had no Distance or Count | accepted: `Parameters.parameter.value` with `valueDistance` and `valueCount` joins the T1 matrix (measured: typed Distance and Count from the choice key in all four modes) |
| 5 | The registry test checked loosely | accepted: exact cardinality first, `is` must be one Boolean of the expected value, empty input checked without a panic, and a kept item must equal the input and keep its Go type (the namespace) |
| 6 | CHANGELOG and docs language | rejected: CHANGELOG.md is generated by release-please from commit messages, and the project's docs are in English by convention. §2 "Visible change" now says the commit message carries it |

Mutations rerun in a fresh copy. M1-M10 as above (T2 now fails M1 with
`$this.is(System.Quantity) = [true]`, M4 with `is(Quantity) = [false]`, M7 with
`0 Age places, want at least 35`); new:

| Mutant | Fails | Killed |
|---|---|---|
| M11 `fnAs` without the singleton check | T1b registry: no singleton error in R5 | yes |
| M12 T2's JSON walk ignores embedded resources | T2 floors (`501 Quantity places, want at least 1815`, `4 Age places, want at least 35`) | yes |

M1-M12 all killed.

### Code review round 2

| # | Finding | Decision |
|---|---|---|
| 1 | T2 evaluated each place as a typed root and bypassed navigation (a mutant dropping `origin` survived) | accepted: the independent JSON walk now records each place's indexed FHIRPath from the resource root (`Observation.component[0].value.origin`, choice keys by their base name, embedded resources by their path such as `Bundle.entry[3].resource.value`), and the checks run on that path over the original document with the version's model, after asserting it reaches exactly one item |
| 2 | The 3 MiB `maxResource` skip left out the large Bundles | accepted: every example is read, one at a time, with `jsonparser` (zero-copy; the module was already in the graph, so `corpusdiff/go.mod` only loses its `// indirect` mark). Floors re-pinned: R4 Quantity 1822 (as the reviewer said), Age 35, Duration 36; R4B 1870, 35, 37; R5 1976, 35, 40. Cost: 5.1 s and 127 MB maximum resident for the three releases (compiled test binary, `/usr/bin/time -l`) |
| 3 | The walk discarded `_x` keys | accepted: `_x` objects (and arrays of them, by index) are walked as an `Element` under the primitive's path, reached as `x.extension`; regression `TestQuantityWalkReachesPrimitiveMetadata` over `Patient._birthDate.extension[0].valueQuantity` (R4) finds one Quantity at `Patient.birthDate.extension[0].value` and checks it |

Mutations M1-M12 rerun in a fresh copy, all killed (T2 now fails M1 on
`(ActivityDefinition.useContext[0].value.low).is(System.Quantity) = [true]`);
new:

| Mutant | Fails | Killed |
|---|---|---|
| M13 `navigateMember` returns empty for `origin` | T2: `Observation.component[0].value.origin (declared Quantity) reaches [0] items, want [1]` | yes |
| M14 the walk ignores `_x` keys | `TestQuantityWalkReachesPrimitiveMetadata`: `places [], want [Patient.birthDate.extension[0].value]` | yes |

M1-M14 all killed.

### Code review round 3 (Codex, 2026-12-24) — converged

The three round-2 fixes are closed, each verified by a mutant of the
reviewer's: `Bundle.entry` indices shifted by one fails on
`Bundle.entry[8].resource.referenceRange[0].low` (zero items); the 3 MiB
cutoff reinstated fails the R4 floor (1,815 against 1,822); a `_given` fixture
with a leading null metadata slot finds and checks one Quantity at
`Patient.name[0].given[1].extension[0].value`. Quantity tests 5.86 s, 120.4 MiB
peak RSS. No medium-or-higher finding remains.

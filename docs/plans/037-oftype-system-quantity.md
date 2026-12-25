# 037 — ofType(System.Quantity) keeps no FHIR item, as the R6 build clarifies (FP-35)

Branch `fp35-oftype-system-quantity`.

## 1. Prior review (2026-12-24)

### The text

- **FHIRPath 3.0.0, ofType():** "Returns a collection that contains all items
  in the input collection that are of the given type or a subclass thereof."
- **FHIR's FHIRPath page** (R4 and R4B §2.9.1.2, R5 §2.1.9.1.2; pinned in
  `conformance/testdata/spec-cases/.spec/`): the automatic conversion table
  ends with the row `FHIR.Quantity` → `System.Quantity (see below)`. The
  conversion is explicit only for `is()`. R5 adds that "ofType() does not have
  such restrictions - both of the following are valid:
  `Patient.name.given.ofType(FHIR.string)`, `…ofType(System.string)`". R4 and
  R4B say it of as().
- **§2.9.1.3 / §2.1.9.1.3:** "The Mapping from FHIR Quantity to FHIRPath
  System.Quantity can only be applied if the FHIR Quantity has a UCUM code -
  i.e. a system of http://unitsofmeasure.org, and a code is present."
- **Packages** (R4 4.0.1, R5 5.0.0 core): Age, Duration, Distance and Count are
  `complex-type`, `derivation: specialization`, `baseDefinition` Quantity.
  SimpleQuantity and MoneyQuantity are `constraint` profiles of Quantity, which
  the models type as Quantity.
- No StructureDefinition constraint in the R4, R4B or R5 core packages uses
  `System.Quantity` in `is`, `as` or `ofType` (searched 2026-12-24).

Plan 017 applied the table to `ofType()` in every version (FHIRPath's own
definition of ofType() plus the table) and returns the FHIR item itself (017
D5). Plan 036 kept `ofType(System.Quantity)` out of scope (D3) and opened FP-35.

### This engine (main, e472eba)

`ofType(System.Quantity)` keeps an item whose type name is `Quantity`, by a
bare-name match, and drops its specializations. Pinned as policy by
`TestOfTypeSystemQuantityIsKnownState` (036). With a model: a UCUM Quantity
and a local-unit Quantity are kept; a UCUM Age or Duration dropped. Without a
model: by route (an Age reached through `onsetAge` dropped, a Duration read
directly inferred Quantity and kept). Meanwhile `=` already reads a UCUM Age
as a System.Quantity: `Condition.onset = 40 years` is true in R4, R4B, R5 and
without a model.

### The references

Battery `difftest/batteries/quantity-type-operators` (036), with each
version's model (the battery path has no model-free mode: G1; no reference
was measured without a model):

| Item | fhirpath.js 5.2.0 | HL7 Java 6.10.2 |
|---|---|---|
| FHIR Quantity, UCUM | kept | dropped |
| FHIR Quantity, local unit | kept | dropped |
| Age / Duration, UCUM or local (with a model) | dropped | dropped |

Both references answer `is(Quantity)` true on the same Age: their ofType
appears to match the type name, not the hierarchy FHIRPath defines.

### What the current FHIR build says (R6 CI build, 2026-12-24)

HL7 resolved the ambiguity in the source of the next release
(`HL7/fhir` `source/fhirpath.html` at 842b5d9296e9b1eeda2a728795ac50099cd3f62f,
sha256 9b2bffc17aff24bfd1aaf02f2be5fb5741ff367ebb96c0cac5ded7a1f6f2fcc7):

- FHIR-53948, "Clarification in Using FHIR Types in Expressions" (commit
  30103d30072e, 2026-11-12): the engine converts "to FHIRPath types when the
  function or operator requires a system primitive type. This implicit
  conversion will use the following mapping:" (the table, Quantity row
  unchanged), and a FHIR primitive "will implicitly use the internal value
  (fhirpath primitive type) if a function or operator is defined as requiring a
  specific fhirpath primitive type".
- Commit f9c7a1c1ab3a (2026-11-13): the sentence "ofType() does not have such
  restrictions - both of the following are valid" stays, with its examples now
  annotated: `Patient.name.given.ofType(FHIR.string)   // returns all the given
  names (as they are fhir strings)`, `Patient.name.given.ofType(System.String)
  // {} ; returns the empty set, as these are not System.String values`.
  "Valid" means no error, plan 018's reading 3.
- FHIR-53950 (commit 074baf9c3312, 2026-11-12): the Quantity mapping needs "a
  valid code present" and the UCUM system or "the FHIRPath calendar system
  (http://hl7.org/fhirpath/CodeSystem/calendar-units)". Out of 037's scope
  (affects `=`), recorded for its own increment.

A type filter requires no System type, so no conversion applies:
`ofType(System.Quantity)` over a FHIR Quantity is empty, whatever its units or
type. This is the HL7 Java engine's answer; fhirpath.js keeps a FHIR Quantity.
The build is not yet published. Its change log lists FHIR-53948 under
"Compatible, Substantive Changes", but that log is against 6.0.0-ballot5, so
it says nothing about R4/R4B/R5 (G2). For R4, R4B and R5, E1 is a **reading
choice**: the same sentence 018 read as "valid" meaning no error (reading 3,
with both references, for `as()`), the reading the R6 editors wrote down, and
the HL7 Java engine's answer; not an HL7 ruling on those releases. R6 also
says "only concrete core types are allowed as an argument" for ofType(), in
tension with its own System example; recorded, no effect on E1.

### Decision (2026-12-24, the user)

Reorient 037 to the R6 clarification. The general rule, recorded in the
project's working rules: the text decides where it is explicit, even against
two agreeing references; references decide only where the text is silent or
ambiguous, and the current build of the specification is checked before
deciding or reporting. Applying the same clarification to 017 (`ofType(System.X)`
over FHIR primitives keeps them today) is a reversal of a recorded decision and
goes to its own increment.

## 2. Plan

### Decisions

- **E1 (rule):** `ofType(System.Quantity)` (and `System.quantity`, 017's
  D4d) keeps no FHIR item: a FHIR Quantity or any type derived from it, in any
  unit, is not a System.Quantity value. R4, R4B, R5 and no model alike. System
  quantities (literals, computed, `toQuantity()`) are kept as today.
- **E2 (consistency):** `is`, `as` and `ofType` now give the same answer for a
  FHIR Quantity asked as `System.Quantity` (036 D1 for is/as). Unqualified
  `Quantity` and `FHIR.Quantity` unchanged (every FHIR Quantity and its
  specializations; a System quantity under `FHIR.Quantity` stays dropped, 036
  D2). `Any`/`System.Any` unchanged.
- **E3 (no new name):** a namespace rule, as 036's D1: a FHIR complex item is
  no System type. No FHIR type name in production code; no table row.
- **E4 (pin the build text):** `SPEC_SOURCES` gains `fhir-r6-build`, the
  commit-addressed raw URL
  `https://raw.githubusercontent.com/HL7/fhir/842b5d9296e9b1eeda2a728795ac50099cd3f62f/source/fhirpath.html`
  with the sha256 of its downloaded bytes (the script hashes before stripping
  tags, `scripts/spec-sources.py`). Note: it is the page's source, with
  build-time includes; the quoted sentences are verified present in it.
- **E5 (CONFORMANCE.md rule 1), moved to its own increment (round 2, F3):**
  the rewrite needs a release-selection order (2.0.0/3.0.0/build), a fallback
  when the text is ambiguous and the references split with neither reading
  decisive, the precedence of the named validator exceptions, and a check
  against the decisions recorded under the old rule (`power()`, pat-1, bdl-4).
  037 cites the user's decision in its own CONFORMANCE.md section only.
- **E7 (017 pinned, round 2, F4):** until 017's own increment, the
  inconsistency is deliberate and pinned: `given.ofType(System.String)` keeps
  its FHIR item (017 D1/D5) while `value.ofType(System.Quantity)` is empty, in
  every mode; CONFORMANCE.md says so. E1 reuses 036's explicit-namespace object
  guard (`fhirItemAsSystemType`) after the primitive branch in `ofTypeMatches`,
  so `Any`/`System.Any`, bare `Quantity` and primitives are untouched.
- **E6 (records):** FP-35 closed by 037. JS-14 rewritten: fhirpath.js keeps a
  FHIR Quantity under `ofType(System.Quantity)`, where the R6 editors' reading and
  the HL7 Java engine drop it: a divergence from the reading chosen, not a
  defect against R4/R5.
  JAVA-17 annotated: the R6 build reads the sentence as Java does; withdrawn as
  a defect once 017 is reviewed. JAVA-22 stands. The fhirpath.js issue stays a
  draft until R6 is published or the user decides otherwise.

- **E8 (difftest, G1):** the battery path refuses `-model=false` (and any
  model flag it cannot honour) with an error instead of ignoring it, with a
  test in `difftest/`.

### Visible change

R4, R4B, R5 and no model: `ofType(System.Quantity)` over a FHIR Quantity (any
unit) is now empty; it kept one before.

### Tests (step 5)

Expected values from the R6 build text (cited by name `fhir-r6-build`) and the
R4/R5 sentence it clarifies:

- **T1** `conformance/oftype_system_quantity_test.go`, R4, R4B, R5 and no
  model: Quantity (UCUM, local unit, other system, no code), Age by
  `Condition.onset` over `onsetAge`, Duration (`expectedSupplyDuration`, the
  same JSON), Distance and Count (`Parameters.parameter.value`), a
  SimpleQuantity (`referenceRange.low`), a MoneyQuantity with an ISO 4217
  currency. Spellings `System.Quantity`, `System.quantity`, `SYSTEM.Quantity`,
  `Quantity`, `FHIR.Quantity`, `Any`, `System.Any`. System quantities
  (`5 'mg'`, `'5 \'mg\''.toQuantity()`, `Observation.value.toQuantity()`,
  each first asserted to be one System quantity) kept by `System.Quantity`.
  A mixed collection (FHIR Quantity, Age, literal, a duplicate literal): exactly
  the literals survive, in order.
- **T1c (F5):** the registry's `ofType` (`funcs.Get`) with its own expected
  outputs (not the evaluator's); scoped `where(...)`/`select(...)` chains with
  distinguishable survivors (by `id`), analyzed with a model and then evaluated
  (`Analyze` strips the namespace and reports nothing without a model).
- **T1d (E7):** `Patient.name.given.ofType(System.String)` keeps its FHIR
  items while `Observation.value.ofType(System.Quantity)` is empty, in R4, R4B,
  R5 and no model; no-model controls for the choice-key Age and the
  shape-inferred Duration kept separate.
- `TestOfTypeSystemQuantityIsKnownState` (036) is replaced by T1.
- **T2** (corpus, extends 036's test): every place the independent JSON walk
  finds, navigated from the root and asserted to reach one item first:
  `ofType(System.Quantity)` empty, `ofType(FHIR.Quantity)` one item.
- **T3** (metamorphic): over FHIR items, `x.ofType(System.Quantity)` =
  `x.where($this.is(System.Quantity))` = `x.as(System.Quantity)` for
  singletons; over System quantities, `ofType(System.Quantity)` keeps them.
- A spec-source test asserts each quoted R6 sentence is in the pinned build
  text, matched on the normalized rendered text the spec-source script
  produces, each excerpt copied from that rendered text (G5); it runs in CI's spec-sources job (`.github/workflows/ci.yml`
  selector) and fails on a missing text under `SPEC_SOURCES_REQUIRED=1`
  (round 2, F6).

### Mutations (step 7)

Each restores or breaks production code, and an unchanged test must fail
(round 2, F5):

- N1: restore the old bare-name fallback for `System.Quantity` (FHIR Quantity
  kept again) → T1, T2.
- N2: E1 applied to System quantities → T1 (literals kept by
  `System.Quantity`).
- N3a: E1 applied to unqualified `Quantity` → T1. N3b: E1 applied to
  `FHIR.Quantity` → T1, T2 (G4).
- N4: `System.quantity` admits a FHIR item (lowercase bypasses E1 and
  matches) → T1 (G4).
- N5: `System.Any` routed through E1 → T1.
- N6: the registry's `ofType` (`funcs/filtering.go`) bypasses
  `ctx.OfTypeMatches` with the old bare-name match → T1c (G4).
- N7: E1 extended to primitives (017 reversed by accident) → T1d.
- N8: a lost navigation step in `navigateMember` → T2's path-count assertion.

### Docs

CONFORMANCE.md: the ofType section for System.Quantity citing FHIR-53948 and
the build text, with the user's decision rule (rule 1 itself is E5's
increment); "Measured, and not followed" row for
fhirpath.js. `docs/upstream-findings.md` (E6). Plan §5: the draft fhirpath.js
issue (not published).

### Exit criterion

T1, T1c, T1d, T2, T3 and the spec-source test pass; N1–N8 make them fail;
in the battery (with models), the canonical
`System.Quantity` rows over FHIR items differ only from fhirpath.js, and the
controls keep their recorded divergences (Java keeps `(5 'mg').ofType(FHIR.Quantity)`;
both references error on `System.quantity`) (round 2, F2); `make check` passes.

### Out of scope

- 017 (primitives under `ofType(System.X)`), its own increment (E7 pins it).
- The rule-1 rewrite (E5), its own increment.
- FHIR-53950 (the calendar-units system and "valid code" in the Quantity
  mapping, affecting `=`), its own increment.
- The `=` divergence for local units.

### Dependencies and rule-5 exceptions

None.

## 3. Adversarial round 1 (Codex, 2026-12-24) on the first draft

The first draft (E1: keep a FHIR Quantity or a derived type with a UCUM code)
drew seven findings. Finding 1 (high) showed the published text explicit only
for primitives and ambiguous for Quantity; looking for the editors' reading
found the R6 build's clarification above, which replaced the draft. Of the
rest: 2 (MoneyQuantity, SimpleQuantity profiles) carried into T1's fixtures;
3 (value boundaries) and 4 (model hierarchy over the hand list) no longer apply
(E1 keeps no FHIR item); 5 (T3 contradicting the System literal) fixed in T3;
6 (T2 independence, path-count assertion) carried into T2 and N7; 7 (tie-break
on silent text, named validator exceptions) carried into E5.

## 3b. Adversarial round 2 (Codex, 2026-12-24) on the rewritten plan

- **F1 (high), accepted, verified:** the build's change log classes
  FHIR-53948 as "Compatible, Substantive": E1 is a reading choice for
  R4/R4B/R5, labelled so; JS-14 qualified as a divergence.
- **F2 (high), accepted:** exit criterion gated on the canonical rows, the
  controls' divergences enumerated.
- **F3 (high), accepted:** the rule-1 rewrite needs more than 037 can carry;
  moved to its own increment (E5).
- **F4 (medium), accepted:** E7 and T1d pin the 017 inconsistency.
- **F5 (medium), accepted:** mutations rewritten to break production code
  against unchanged tests; registry and chains with independent expectations.
- **F6 (medium), accepted:** the spec-source test matches normalized text and
  runs in CI.

## 3c. Adversarial round 3 (Codex, 2026-12-24) — did not converge

F4 closed. Pending, each with the proposed fix (the user decides; no fourth
round):

- **G1 (high), verified:** `difftest` never passes `-model` to `runBattery`
  (`main.go:78`; `battery.go:74` gives every row its version's model), so the
  "without a model" run of `oftype.tsv` reported in this session measured the
  models again: there is no reference measurement without a model. Fix: §1
  drops that claim; the three-engine comparison is with models only; no model
  is covered by T1/T1d; the battery path refuses `-model=false` with an error
  instead of ignoring it (a small difftest fix, with a test).
- **G2 (medium):** the change log's baseline is 6.0.0-ballot5, not R5: the
  "Compatible" label says nothing about R4/R4B/R5. Fix: §1 and E6 drop the
  inference; E1 rests on 018's reading 3 for the same sentence, the R6
  editors' reading and the Java engine.
- **G3 (medium):** the Docs section still asks for rule 1 rewritten. Fix:
  delete it; only 037's own CONFORMANCE.md section.
- **G4 (medium):** N4 survives (`matchesSystemType`'s exact-case lookup already
  rejects `quantity`); N3 escapes T2 for bare `Quantity`; N6 must bypass
  `ctx.OfTypeMatches` in `funcs/filtering.go`. Fix: N4 admits the lowercase
  FHIR item; N3's expected failures split (T1 for bare `Quantity`, T2 for
  `FHIR.Quantity`); N6 as stated.
- **G5 (medium):** two quotations fail normalized matching (`FHIRPath`
  capitalized; spaces inside the calendar URL's parentheses after `to_text`).
  Fix: copy both excerpts from the rendered text.

**Decision (2026-12-24):** the user approved the plan with G1–G5 applied as
proposed, without a fourth round.

## 4. Implementation and mutations

### Files

- `eval/evaluator.go`: `ofTypeMatches` reuses 036's `fhirItemAsSystemType` after
  the primitive branch (E1, E7). `funcs/filtering.go` is unchanged: the registry's
  `ofType` already calls `ctx.OfTypeMatches`.
- `conformance/testdata/spec-cases/SPEC_SOURCES`: `fhir-r6-build` (E4; `make
  spec-sources` downloads it and the hash matches).
- `conformance/oftype_system_quantity_test.go` (new): T1
  (`TestOfTypeSystemQuantityKeepsNoFHIRItem`), T1c
  (`TestRegistryOfTypeKeepsNoFHIRQuantity`), T1d
  (`TestOfTypeSystemQuantityLeaves017Alone`), T3
  (`TestOfTypeSystemQuantityIsMetamorphic`) and the spec-source test
  (`TestOfTypeSystemQuantityBuildExcerpts`, excerpts copied from the rendered
  `.spec/fhir-r6-build.txt`, G5), wired into CI's spec-sources step
  (`.github/workflows/ci.yml`).
- `conformance/quantity_system_type_test.go`: 036's
  `TestOfTypeSystemQuantityIsKnownState` removed, replaced by T1; `ofType` is now
  asserted for `System.Quantity` in `fhirItemExpectations`.
- `conformance/oftype_system_type_test.go`: 017's unchanged-answers pin for
  `Observation.value.ofType(System.Quantity)` now `0` (it pinned FP-35's state).
- `corpusdiff/quantity_system_type_test.go`: T2 adds `ofType(System.Quantity)` empty
  and `ofType(FHIR.Quantity)` one item at every place, after the path-count
  assertion.
- `difftest/main.go`, `difftest/battery_test.go`: E8, `-battery` refuses
  `-model=false` (`checkBatteryFlags`), tested as a function and through the
  command line.
- Docs: `CONFORMANCE.md`, `docs/upstream-findings.md` (FP-35 closed, JS-14
  rewritten, JAVA-17 annotated).

### Mutations

Run in a copy (`scratchpad/mut037`), targeted tests only, each restored from the
real tree; the unchanged tests fail:

| Mutant | Failing test (first failure) | Result |
|---|---|---|
| N1 old bare-name fallback (guard removed) | T1 `Quantity, UCUM: ...ofType(System.Quantity) = [1], want [0]`; T2 r4 `ActivityDefinition.useContext[0].value.low ... = [1], want [0]` | killed |
| N2 E1 on System quantities | T1 `literal: (5 'mg').ofType(System.Quantity).count() = [0], want [1]` | killed |
| N3a E1 on unqualified `Quantity` | T1 `ofType(Quantity) = [0], want [1]` | killed |
| N3b E1 on `FHIR.Quantity` | T1 `ofType(FHIR.Quantity) = [0], want [1]`; T2 r4 | killed |
| N4 `System.quantity` admits a FHIR item | T1 `ofType(System.quantity) = [1], want [0]` | killed |
| N5 `System.Any` routed through E1 | T1 `ofType(System.Any) = [0], want [1]` | killed |
| N6 registry bypasses `ctx.OfTypeMatches` | T1c `registry ofType: FHIR Quantity, System.Quantity: 1 items, want 0` | killed |
| N7 E1 extended to primitives | T1d `Patient.name.given.ofType(System.String).count() = [0], want [3]` | killed |
| N8 a lost navigation step in `navigateMember` | T2 r4 `... reaches [0] items, want [1]` | killed |
| N9 (extra) E8's `checkBatteryFlags` call removed from `main` | `TestABatteryRefusesModelFalse` command-line half | killed |

No survivor.

### Code review round 1 (2026-12-24)

Five findings, all accepted:

1. **T1 ordering (medium).** `5, 7, 5` is a palindrome (a reversing `ofType`
   survived) and `combine()` guarantees no order (and this engine refuses
   `preserveOrder`). Now the mixed collection comes from
   `Observation.component.select(iif(...))`, whose order is the components', and
   the expected result is the non-palindromic `[5 'mg', 5 'mg', 7 'mg']`; T1c also
   calls the registry's `ofType` with that multi-item input.
2. **T1c scope (medium).** Fixtures where only some components contribute a System
   quantity: `where(...)` asserts exact ids (`[ucum, other]`, `[local, nocode,
   money]`) and `select(...)` exact projected values (`[7 'mg', 7 'mg']`, `[1, 3,
   4]`).
3. **R6 excerpts (medium).** The test asserts the complete rendered Quantity
   condition (valid code, UCUM system, calendar system) and
   `Patient.id is System.String`.
4. **E8 test (low).** The positive CLI control requires a non-zero exit and the
   missing battery's path in the diagnostic; the new comments in `difftest` are in
   Spanish.
5. **Docs (low).** CONFORMANCE.md, FP-35, JS-14 and the draft issue state what R6
   says explicitly (the primitive example, the narrowed conversion clause), say the
   Quantity rule is inferred (the chosen reading), narrow the draft title to
   Quantity, separate fhirpath.js's observed behaviour from the inferred rule, and
   note that R6 keeps `Patient.id is System.String`. 036's test comment no longer
   attributes the function-form `.is()` to both references (JAVA-22).

Mutations rerun in a fresh copy (`scratchpad/mut037b`), N1–N9 killed as before, and:

| Mutant | Failing test | Result |
|---|---|---|
| N10a evaluator `ofType` reverses its result | T1 `mixed.ofType(System.Quantity) = [7 'mg', 5 'mg', 5 'mg']` | killed |
| N10b registry `ofType` reverses its result | T1c `registry ofType ... of the mixed input kept [7 'mg', 5 'mg', 5 'mg']` | killed (survived the first, single-item T1c) |
| N11a `where` evaluates every predicate against the first item | T1c exact ids | killed |
| N11b `select` evaluates every projection against the first item | T1c exact values | killed |
| N12 battery returns early when models are on | `TestABatteryRefusesModelFalse` (positive control) | killed |

### Battery (step 7, 2026-12-24)

`make three-engine BATTERY=batteries/quantity-type-operators/battery.tsv
DIFFTEST_ARGS="-jobs 2 -v"` (184 cases, with each version's model; fhirpath.js
5.2.0, validator 6.10.2; 11 min 34 s): **126 agree; 4 this engine alone differs
(Java = fhirpath.js); 12 fhirpath.js alone differs (this engine = Java); 42 Java
alone differs (this engine = fhirpath.js).** Exit criterion's battery clause:

- the ten canonical `System.Quantity` rows over FHIR items (`Observation.value`,
  `referenceRange.low`, `component[0]`, `component[1]`, `component.value.count()`,
  each in 4.0.1 and 5.0.0) are all in the "fhirpath.js alone differs" group: this
  engine and Java answer empty, fhirpath.js keeps the item;
- the 4 "this engine alone" rows are `Observation.value.as(System.quantity)` and
  `.ofType(System.quantity)`, where both references raise an error (recorded
  control); the other two "fhirpath.js alone" rows are
  `Observation.value.is(System.quantity)`, fhirpath.js erroring;
- `(5 'mg').ofType(FHIR.Quantity)` (Java keeps it) and
  `(5 'mg').ofType(System.Quantity)` / `(5 'mg').type().namespace` (Java answers
  FHIR) stay in the Java-alone group, as recorded.

## 5. Draft issue for fhirpath.js (NOT published)

Held until R6 is published or the user decides otherwise (E6). It states what it
is: a divergence from the reading in the R6 build, not a defect against the
published R4 or R5 text.

> **Title:** `ofType(System.Quantity)` keeps a FHIR Quantity, unlike `is()` and `as()` and the HL7 Java engine
>
> fhirpath.js 5.2.0, `--model r4` and `r5`:
>
> ```
> Observation.value.ofType(System.Quantity)            // the valueQuantity, kept
> Observation.value.is(System.Quantity)                // false
> Observation.value.as(System.Quantity)                // {}
> ```
>
> `is()` and `as()` already treat a FHIR Quantity as no System.Quantity;
> `ofType()` keeps it, so the three disagree on one question.
>
> The current build of FHIR's FHIRPath page (`HL7/fhir`, `source/fhirpath.html`
> at 842b5d9296e9b1eeda2a728795ac50099cd3f62f; FHIR-53948, "Clarification in
> Using FHIR Types in Expressions") keeps the sentence "ofType() does not have
> such restrictions - both of the following are valid" and annotates its
> examples: `Patient.name.given.ofType(FHIR.string)` "returns all the given
> names (as they are fhir strings)", `Patient.name.given.ofType(System.String)`
> "{} ; returns the empty set, as these are not System.String values". The
> implicit FHIR-to-System conversion applies only "when the function or
> operator requires a system primitive type". The build states the primitive
> case; it does not state the Quantity case. Reading a type filter over a FHIR
> Quantity the same way (it requires no System type) is an inference, the reading
> this project chose. The HL7 Java engine (validator 6.10.2) drops a FHIR
> Quantity under `ofType(System.Quantity)`; the behaviour above is what we
> observed in fhirpath.js on R4 and R5.
>
> This is a divergence from an inferred reading, not a defect against R4 or R5,
> whose text does not say what `ofType(System.Quantity)` does over a FHIR
> Quantity.
> The build is not yet published. An Age is dropped by fhirpath.js with a model
> already, so the fix would make the Quantity answer as the Age does.
>
> Measured with `difftest/batteries/quantity-type-operators` in
> github.com/gofhir/fhirpath (plan 037).

### Widened to primitives by plan 038 (2026-12-24, still NOT published)

The same divergence holds for FHIR primitives, which the build states
explicitly, so the draft above widens to them; the status is unchanged (held until
R6 is published or the user decides). The title becomes **`ofType(System.X)`
keeps FHIR items (primitives, and a Quantity), unlike `is()`, `as()` and the HL7
Java engine**, and this block is added after the Quantity example:

> ```
> Patient.name.given.ofType(System.String)       // the given names, kept
> Patient.name.given.is(System.String)           // false
> Patient.name.given.as(System.String)           // {}
> Patient.birthDate.ofType(System.DateTime)      // the date, kept by the conversion table
> ```
>
> The R6 build annotates exactly this example,
> `Patient.name.given.ofType(System.String) // {} ; returns the empty set, as
> these are not System.String values` (FHIR-53948, commit f9c7a1c), and the HL7
> Java engine answers so. R5's sentence ("both of the following are valid") states
> no result, so this is a divergence from the R6 reading, not a defect against R4
> or R5. Measured with `difftest/batteries/oftype-system-type` (620 rows) in
> github.com/gofhir/fhirpath (plan 038).

### Code review round 2 (Codex, 2026-12-24)

Fixes 1–5 of round 1 closed, each re-checked with its round-1 mutant. One
medium: T1c's registry ordering compared the output with the input after the
call, and every survivor preceded every rejected item, so reversing in place
(`input[:0]`) and returning `input[:len(result)]` both passed. Fixed by the
orchestrator: the FHIR items are interleaved with the literals (survivors at
input positions 0, 2, 4) and the output is compared with the literal sequence
`[5 'mg', 5 'mg', 7 'mg']`, then by identity with items 0, 2, 4. Both mutants
(reversal, prefix) now fail `TestRegistryOfTypeKeepsNoFHIRQuantity`; `make
check` green.

### Code review round 3 (Codex, 2026-12-24) — converged

The round-2 medium is closed: both mutants (in-place reversal, input prefix)
fail the mixed-input assertion in R4, R4B, R5 and without a model. No
medium-or-higher finding remains.

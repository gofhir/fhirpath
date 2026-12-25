# 038 — ofType() of a FHIR primitive by a System type, after the R6 clarification (017 reviewed)

Branch `oftype-primitive-system-type-r6`. Reviews plan 017 under the rule the
user set on 2026-12-24 (the text decides where it is explicit, even against two
agreeing references; the references decide only where it is silent or
ambiguous; the current build of the specification is read before deciding or
reporting). Follows 037, which applied the same clarification to
`ofType(System.Quantity)` and pinned the resulting inconsistency with 017
(037 E7, `TestOfTypeSystemQuantityLeaves017Alone`).

## 1. Prior review

### The text

- **FHIRPath 3.0.0** defines `ofType()` and `is` with the same words: `ofType`
  "Returns a collection that contains all items in the input collection that
  are of the given type or a subclass thereof" (`fhirpath-3.0.0.txt:1096`);
  `is` "returns `true` if the type of the left operand is the type specified in
  the second operand, or a subclass thereof" (`:3790`).
- **R4 and R4B** (fhirpath.html §2.9.1.2) say nothing of `ofType()`; the
  exception sentence is about `as()` (SPEC-9).
- **R5** (§2.1.9.1.2): "The evaluation engine will automatically convert the
  value of FHIR types representing primitives to FHIRPath types when they are
  used in expressions according to the following mapping"; the primary
  exception is `is()`; "Note that ofType() does not have such restrictions -
  both of the following are valid: `Patient.name.given.ofType(FHIR.string);`
  `Patient.name.given.ofType(System.string);`". The text states no result for
  the second example: "valid" may mean "keeps the given names" (017's reading)
  or "raises no error" (018's reading 3, for `as()`). **Ambiguous.**
- **R6 build** (`HL7/fhir` `source/fhirpath.html` at
  842b5d9296e9b1eeda2a728795ac50099cd3f62f, pinned as `fhir-r6-build` by 037):
  - FHIR-53948 (commit 30103d30072e): the engine converts "to FHIRPath types
    when the function or operator requires a system primitive type".
  - Commit f9c7a1c1ab3a: the same sentence, with the examples annotated:
    `Patient.name.given.ofType(FHIR.string)   // returns all the given names (as they are fhir strings)`
    and `Patient.name.given.ofType(System.String) // {} ; returns the empty set, as these are not System.String values`.
  - It keeps `Patient.id is System.String` and `(Patient.id is FHIR.id).not`
    (R6 types Resource.id as a System.String); see "Out of scope".
  - The change log's baseline is 6.0.0-ballot5: it says nothing about R4, R4B
    or R5 (037 G2).

So the R6 editors resolved R5's ambiguous sentence the way 018 read the R4
sentence for `as()`: valid means no error, and a FHIR primitive is not a value
of a System type. For R4, R4B and R5 this is a **reading choice** (the text is
ambiguous), the same one 018 made for `as()` and 037 for
`ofType(System.Quantity)`, with the HL7 Java engine; not an HL7 ruling on
those releases.

### What this engine does today (probe, 2026-12-24, main at 83b12b4)

With a model (R4, R4B and R5 alike unless noted):

| Expression | `ofType` | `is` | `as` |
|---|---|---|---|
| `name.given` (string) `System.String` | `[Ann]` | false | `[]` |
| `name.given` `String` (unqualified) | `[Ann]` | false | — |
| `gender` (code) `System.String` | `[female]` | — | — |
| `active` (boolean) `System.Boolean` | `[true]` | — | — |
| `birthDate` (date) `System.DateTime` / `System.Date` | `[1980-01-02]` / `[]` | — / false | — |
| R5 `valueInteger64` `System.Long` | `[5]` (R4/R4B `[]`) | — | — |
| `name.id` (Element.id) `System.String` | `[n1]` | R4 true, R4B/R5 false | — |
| `Patient.id` `System.String` | `[p1]` | R4 true, R4B/R5 false | — |
| `given.getValue()` `System.String` | `[Ann]` | — | — |
| `given` `System.Any` | `[Ann]` | true | — |
| `gender` with only extensions `System.String` | `[]` | false | — |

So `ofType(System.X)` is the only type operator that keeps a FHIR primitive by
a System type: `is` and `as` (018) and `ofType(System.Quantity)` (037) do not.

Without a model: a plain element is typed by its JSON (`String`, `Date`...),
and `is`, `as` and `ofType` all keep it by that System name (017 D6);
`birthDate.is(System.Date)` true, `ofType(System.Date)` `[1980-01-02]`. A choice
carries its FHIR type from its key, and there they split: over `valueDate`,
`is(System.DateTime)` false, `is(FHIR.date)` true, `as(System.DateTime)` `[]`,
but `ofType(System.DateTime)` keeps it, by the table.

### References (017's battery `oftype-system-type`, 620 cases)

The HL7 validator 6.10.2 keeps no FHIR primitive by a System type (JAVA-17),
the R6 reading; it also errs on unqualified System names (`ofType(String)`)
and on `System.string`. fhirpath.js 5.2.0 keeps them by the table, as this
engine does today (no fhirpath.js-alone row in 017).

### gofhir/server and the platform

- `gofhir/server` (fhirpath v1.14.0) translates `ofType` to SQL for choice
  elements with FHIR type names only (`internal/sqlfhir/postgres/path.go`);
  no System type. Nothing to take.
- No repository under `~/projects/personal/opensource` other than this one
  uses `ofType`/`as`/`is` with a `System.` name in code or data (searched
  2026-12-24); `models/*/fhirpath_model.go` mention `is(System.String)` in a
  comment.
- No expression in the pinned core packages (R4, R4B, R5 core and examples)
  uses a type operator with a `System.` name.

### Impact measured in a scratch copy (the change of §2 applied, 2026-12-24)

16 tests fail, all pinning 017's table answers: `conformance`
(`TestOfTypeSystemType*` ×10, `TestSystemTypedElementsTakeTheirFHIRType`
on `family.ofType(System.String)`, 037's `TestOfTypeSystemQuantityLeaves017Alone`,
and `TestTheSuitesAnswerAlikeUnderTheDecimalLibrarysSettings`, which re-runs
those), the root package (`TestOfTypeFunction`, `TestOfTypePolymorphic`:
`value.ofType(DateTime)`, `ofType(Time)`, `ofType(String)` on choices,
`TestAPrimitivesValueIsNotAChild`: `name.descendants().ofType(System.String)`),
and `funcs` (`TestFilteringFunctions`). The official HL7 suites and the spec
cases do not change. corpusdiff's System-type tests pass (19 s, 0.56 GB RSS).

**User-visible change:** an expression such as `value.ofType(DateTime)` or
`given.ofType(String)` (unqualified capitalized names, which name System types)
over FHIR data stops keeping the FHIR primitives. It keeps only System values
(literals, results of functions such as `getValue()`, `toString()`) and
elements the model types as a System type.

## 2. Plan

### Decisions

- **H1 (rule):** with a model, `ofType(T)`, T a System type other than
  `System.Any`, keeps a FHIR primitive only when the type the engine gives it is
  that System type — the type `is(T)` reads. The conversion table is no longer
  consulted: a type filter requires no System type, so no conversion applies
  (FHIR-53948), and a FHIR primitive "is not a System.String value" (R6,
  f9c7a1c). Every version, R4, R4B and R5, and the registry
  (`funcs.Get("ofType")`, 017 D7) alike.
- **H2 (items the model types as a System type):** answered as `is()` answers
  them, by the type the engine gives them: with a model that implements
  `FHIRTypes` (gofhir/models), by `structuredefinition-fhir-type`, as
  CONFORMANCE.md "Resource.id, Element.id and Extension.url" records (the
  validator's reading): R4 `Patient.id.ofType(System.String)` keeps it, R4B
  and R5 drop it. This changes R4B/R5's answer from today's (017 D4b kept it
  by name). The R6 `Patient.id is System.String` example is out of scope (see
  below); `ofType` follows whatever `is` answers.
- **H3 (no model):** a plain element keeps today's answer (017 D6: typed by its
  JSON as a System type, kept by that name, as `is()` does). A choice, whose
  FHIR type its key names, is a FHIR primitive of that type: `ofType(System.X)`
  drops it, as `is(System.X)` is false. This changes
  `valueDate.ofType(System.DateTime)` from kept to empty; CONFORMANCE.md's
  no-model table is updated.
- **H4 (unchanged):** `System.Any` and `Any` keep every item; a primitive with
  only extensions is dropped under `System.X` (017 D4c); 017 D4d's spelling
  (namespace exact, name in any case: `System.string` is System.String;
  `SYSTEM.String` an error with a model); `ofType` with a FHIR name;
  System values (literals, `getValue()`); complex types (037).
- **H5 (the tables):** `primitiveConvertsTo` goes; `ofTypeMatches` loses its
  `r5` parameter. The tables (`primitiveConversion`) and the exported
  `eval.PrimitiveConversion` stay, with `conformance/conversion_table_test.go`
  holding them to each version's text: they are the specification's mapping,
  part of the v1 API, and removing an exported function is a breaking change.
  Their doc says no type operator reads them since 038.
- **H6 (records):**
  - CONFORMANCE.md: the 017 section ("ofType() of a FHIR primitive by the
    System type it converts to") rewritten: the R6 reading, a reading choice
    for R4/R4B/R5, the user-visible change; the no-model table; 037's E7
    paragraph on the inconsistency removed; a "Measured, and not followed" row
    for fhirpath.js.
  - `docs/upstream-findings.md`: JAVA-17 withdrawn as a defect for the
    System-type answers (R6 reads the sentence as Java does); its error on an
    unqualified System name (`ofType(String)`) and on `System.string` stays
    open, reworded. JS-15 (new): fhirpath.js keeps FHIR primitives under
    `ofType(System.X)` by the table; a divergence from the chosen reading, not
    a defect against the published R5 text. SPEC-9 annotated: R6 resolves
    "valid" as no error.
  - Plan 017 §7 gets a one-line pointer to 038 (history kept).
  - 037's draft fhirpath.js issue (§5) widened to primitives, still
    unpublished until R6 is published or the user decides.

### Out of scope

- `is()` and `as()` (unchanged), including the R6 example
  `Patient.id is System.String` / `(Patient.id is FHIR.id).not`, which
  contradicts this engine's and the validator's R5 answer by
  `structuredefinition-fhir-type`: R6's own Resource.id typing decides it, and
  R6 is not a published version here. Recorded as SPEC-10 for review when R6
  is published.
- `is()` without a model being case-sensitive on the System name
  (`given.is(System.string)` false, `is(System.String)` true): recorded, own
  increment if wanted.
- FHIR-53950 (Quantity mapping), the CONFORMANCE.md rule-1 rewrite: their own
  increments.

### Exit criterion

1. With a model, in R4, R4B and R5, `ofType(System.X)` (X any System type but
   Any) over every FHIR primitive the corpus holds is empty unless the
   element's model type is a System type, and equals
   `where($this is System.X)` for every item.
2. The 017 battery (620 cases) re-run: no row where the validator alone
   differs because it drops a FHIR primitive by a System type; the remaining
   validator-alone rows are its errors on unqualified/lowercase System names
   (JAVA-17's open part); fhirpath.js alone on every row where it keeps a FHIR
   primitive by the table; every other row classified.
3. The 037 inconsistency pin replaced by a consistency test: primitives and
   Quantities under `System.` names answer alike.
4. `make check` green; corpusdiff's System-type tests green.

### Tests (step 5)

Expected values come from the R6 annotation and the definitions above, not from
running the engine.

- **T1 (matrix, conformance):** each FHIR primitive type the R4/R4B/R5 models
  hold (boolean, string, code, id, uri, url, canonical, oid, uuid, markdown,
  base64Binary, integer, unsignedInt, positiveInt, integer64 (R5), decimal,
  date, dateTime, instant, time), read from a fixture, × every System type
  name (`System.Boolean`, `String`, `Integer`, `Long`, `Decimal`, `Date`,
  `DateTime`, `Time`, `Quantity`), qualified, unqualified capitalized and
  `System.lowercase` → empty; `System.Any`/`Any` → kept; the same element
  `.getValue().ofType(System.X)` keeps the System value for the rows no
  version disputes (string, code → String; boolean → Boolean; integer →
  Integer; decimal → Decimal; R5 "getValue() : System.[type]"), and the
  temporal rows (date, dateTime, instant → DateTime in R4 and R5 alike, A5). Four modes (R4, R4B, R5, no model)
  with the no-model expectations of H3. Cites R6 f9c7a1c and 3.0.0.
- **T1b (System-typed elements):** `Patient.id`, `name.id`, `Extension.url`
  per version, expected from `is()`'s documented answers (CONFORMANCE.md
  table) and the definitions' `structuredefinition-fhir-type` read from the
  pinned packages, not from the engine.
- **T1c (registry and chains):** `funcs.Get("ofType")` with mixed inputs
  (FHIR primitives interleaved with System literals, exact sequence),
  `where`/`select` with partial contributions (exact ids/values), as 037's
  round-2 lessons.
- **T2 (corpus, corpusdiff):** walk every R4/R4B/R5 example against the
  StructureDefinitions (037's walker); for each primitive element whose
  declared type code is a FHIR primitive (not `http://hl7.org/fhirpath/System.*`),
  `ofType(System.X)` is empty for every X; floors on the count per version.
- **T3 (metamorphic):** over the T2 items, `ofType(System.X).count()` =
  `where($this is System.X).count()` for every X, and the same over the union
  with System literals.
- **T4 (consistency, replaces 037 E7's pin):** a FHIR string, date, Quantity
  and Age under their System names: `is`, `as`, `ofType` answer alike.
- The 16 tests of the impact list rewritten to the new expectations, each
  citing R6 f9c7a1c; none deleted without replacement.
- Excerpt test (037's `TestOfTypeSystemQuantityBuildExcerpts`) already pins
  the f9c7a1c annotation; extended to the R5 "both of the following are valid"
  sentence so a text change fails it.

### Mutations (step 7)

- M1: the table branch restored (017) → T1, T2, T3.
- M2: every FHIR primitive kept under a System name (EqualFold skipped) → T1.
- M3: System-typed elements dropped too (R4 `Patient.id`) → T1b.
- M4: R4B/R5 System-typed elements kept by name (017 D4b) → T1b.
- M5: no-model plain elements dropped → T1 (no-model mode).
- M6: no-model choices kept by key → T1 (no-model mode).
- M7: valueless primitives kept → T1.
- M8: `System.Any` drops primitives → T1.
- M9: the registry keeps its own branch (diverges from the evaluator) → T1c.
- M10: T2's walker skips primitives under `_x` metadata / the floor removed →
  T2 must fail on a short walk.
- M11: `getValue()` returns the FHIR primitive → T1.

### Dependencies

None new.

## 3. Adversarial round 1 (Codex, 2026-12-24)

Each finding verified with a probe in the scratch copy before deciding.

- **A1 (high), accepted — the R5 reading.** R5 shows a *valid and false*
  `is(System.string)` right before "ofType() does not have such restrictions",
  so "valid" alone does not separate the readings, and R5's definitions (value
  conversion; `ofType` filtering by the item's type) do not settle it either.
  R5 states no result: ambiguous. The references split (Java drops, fhirpath.js
  keeps), so under the project rule neither decides, unlike 018 where both
  agreed. Applying R6's explicit answer to R4/R4B/R5 is a **project
  tie-break**, recorded per release: R4/R4B say nothing of `ofType()` (and
  restrict its argument, `fhir-r4.txt:147-148`); R5 is ambiguous; R6 explicit.
  **Needs the user's decision before 017 is reversed** (§4).
- **A2 (high), accepted — spelling.** Verified: with a model,
  `Patient.id.is(System.string)` is false and `ofType(System.string)` `[p]`.
  H1/H2 now say: the System name is canonicalized first (017 D4d: namespace
  exact, name in any case), and the item is kept when its type is that
  canonical System type. "As `is()` reads the type", not "as `is()` answers the
  spelling". T1b covers `Patient.id`, a datatype id, a backbone id and
  `Extension.url` per version and per path, each expected from that path's
  `structuredefinition-fhir-type` in the pinned packages, with and without
  `FHIRTypes`.
- **A3 (high), accepted — no-model navigation.** Verified: without a model,
  `extension.first().value` over `valueCode` is typed `code` (key), while
  `extension.valueCode` is typed `String` (JSON); `is(System.String)` false /
  true. H3 specified for both paths: `.value` → dropped, `.valueCode` → kept
  (unchanged); plus metadata-only choices, `Any`, and `descendants()` with and
  without a model, exact survivors.
- **A4 (high), accepted — release impact.** v1.16.7's changelog announced
  017 (#258). Searches now include bare names (`ofType(String)`,
  `ofType(DateTime)`...) across the platform; CONFORMANCE.md and the PR get
  migration notes (`value.ofType(FHIR.dateTime)` / `ofType(dateTime)` for a
  dateTime choice; `given.select(getValue())` or `toString()` for System
  values). **The semver choice (`fix:` vs a breaking `!`) is the user's** (§4).
- **A5 (medium), accepted — T1 expectations.** Verified: bare `Long` is a type
  error with a model; T1 tests `System.Long` qualified, bare `Long` as the
  error it is, and proves the R5 `integer64` input exists. Bare `Quantity`
  keeps FHIR Quantities (037) and is excluded from the "bare System name" rows.
  The primitive list is derived from the pinned StructureDefinitions
  (including `xhtml`). Corrected: R4 and R5 both map date/dateTime/instant to
  DateTime (`fhir-r4.txt:76`, `fhir-r5.txt:85`); the `getValue()` controls
  include the temporal rows.
- **A6 (medium), accepted — vacuous exits.** T2/T3 assert singleton
  reachability per place, non-skipped runs (`SPEC_SOURCES_REQUIRED`-style
  failure when packages are missing), per-type floors, and independent
  expected identities; M10 = a deliberately short walk. Exit criterion 2
  classifies each battery triple per spelling and version (e.g.
  `battery.tsv:100-101`: empty / value / error) instead of "fhirpath.js alone".
- **A7 (medium), accepted — static typing and registry.** `analyze.go`
  strips `System.` (480-483, 534-537): tests on the analyzed type downstream of
  `ofType(System.String)` over literals and FHIR choices; singleton `is`/`as`
  pinned independently in T4; the registry's argument validation difference
  (`funcs/filtering.go:164-175` vs `eval/evaluator.go:1645`) recorded and
  tested for the names T1 uses.
- **A8 (low), accepted — the exported table.** Kept through v1, its text
  comparison retained, its doc limited to the pinned releases; not deprecated
  (it is the specification's mapping, still correct as data).

## 3b. Adversarial round 2 (Codex, 2026-12-24)

All five accepted; B1 and B5 verified by probe (R4, R5, no model).

- **B1 (high) — `getValue()`'s temporal type.** `birthDate.getValue().type().name`
  is `Date`, and `meta.lastUpdated.getValue()` `DateTime`: `getValue()` exposes
  the stored System value, which the conversion table does not describe. A5's
  temporal control is replaced: `birthDate.getValue()` survives
  `ofType(System.Date)` and drops under `ofType(System.DateTime)`; separate
  controls for `dateTime` and `instant` (→ DateTime). The table/`getValue()`
  difference for `date` is recorded in CONFORMANCE.md, no change (out of scope).
- **B2 (medium) — T1b's oracle without `FHIRTypes`.** With a base `Model`
  wrapper (no `FHIRTypes`), R5 `Patient.id` and `Extension.url` are
  System.String (`is` true). T1b's expectation per mode: with `FHIRTypes`, the
  path's `structuredefinition-fhir-type`; without it, the declared type code
  (`http://hl7.org/fhirpath/System.String` → kept). Exit criterion 1 and T3
  compare against `is()` with the **canonical** spelling (`System.String`),
  never the lowercase one.
- **B3 (medium) — downstream analysis.** Specified and pinned before touching
  the shared `specifiedType` helper: `Analyze` rejects
  `'a'.ofType(System.String).id` (a System String has no `id`) and accepts R4
  `Patient.id.ofType(System.string).id` (the kept primitive's metadata id). If
  `Analyze` accepts the first today, that is recorded as a known gap with its
  test, not widened here.
- **B4 (medium) — corpus coverage and battery.** T2 includes System-coded
  paths (R5 `Patient.id`, whose effective type is `id`) with T1b's per-path
  oracle and exact survivors. Exit criterion 2 now reads: every battery row is
  classified per triple (engine / fhirpath.js / validator), spelling and
  version, with each class named in plan §5; no row left unclassified.
- **B5 (medium) — migration notes.** `given.toString()` raises
  `SingletonExpectedError` on two names. Notes give `given.select(getValue())`
  or `given.select(toString())` for collections; bare `toString()` only for a
  singleton.

## 3c. Adversarial round 3 (Codex, 2026-12-24): did not converge

B2 and B5 closed. Three medium findings remain, each with a proposed fix;
no fourth round (project rule), the user decides.

- **C1 — T1 still says DateTime for `getValue()`.** T1's sentence and A5 keep
  the temporal rows under DateTime, against B1. Fix: T1's `getValue()`
  controls follow B1 (`birthDate.getValue()` kept by `System.Date`, dropped
  by `System.DateTime`; `dateTime`/`instant` kept by `System.DateTime`),
  grounded in the existing `birthDate.value is System.Date` contract
  (`navigation_primitive_test.go:419`) and `getValue()` returning that value;
  A5's sentence corrected.
- **C2 — B3's analyzer test is conditional and confounded.** An R4 probe shows
  `Analyze` accepts both expressions today. Fix: both inputs with
  `System.String` (the lowercase spelling tested separately); the literal's
  rejection recorded as an expected failure (known gap, own increment); the
  R4 primitive's `.id` accepted; A7's FHIR-choice case kept.
- **C3 — B4's battery exit can pass a wrong engine.** Classifying every
  observed triple lets a restored 017 still classify. Fix: before the run,
  the expected engine answer for each of the 620 rows is derived from H1–H4
  (a column written from the rules, not from a run) and all 620 must match;
  differences of the references are classified separately.

## 4. The user's decisions (2026-12-24)

- **A1:** apply R6's explicit answer to R4, R4B and R5 as the project's
  tie-break (the text is ambiguous and the references split), reversing 017.
- **A4:** released as `fix:` with migration notes in CONFORMANCE.md and the
  PR, as 017, 018, 036 and 037 were; no breaking marker.
- **Plan approved** with C1–C3 applied as written in §3c (no fourth round).
  Where §2's text and §3/§3b/§3c differ, the later section governs.

## 5. Implementation and validation

### Implementation (Sonnet, 2026-12-24)

- `eval/evaluator.go`: `ofTypeMatches` keeps a FHIR primitive under a System type
  (not Any) only when `item.Type() == system` (System name canonicalized first);
  `primitiveConvertsTo` and the `r5` parameter gone; `primitiveConversion` and
  `eval.PrimitiveConversion` kept, docs say no type operator reads them. The
  `IsValueless` early return became dead (a valueless primitive's type is its
  FHIR type or Object, never a System type: probed, no case changes) and was
  removed; D4c's test still holds.
- Tests rewritten (each citing R6 f9c7a1c, none deleted without replacement):
  `conformance/oftype_system_type_test.go` (choice and plain matrices, spec
  examples, mixed collection, kept-item extensions, integer64, System-typed
  elements per path per version with and without `FHIRTypes` (T1b: oracle read
  from the pinned packages: Resource.id and HumanName.id string in R4, id in
  R4B/R5; contact.id string; Extension.url uri), spelling, no model incl. A3),
  `system_typed_test.go`, `oftype_system_quantity_test.go` (E7 pin removed, R5
  sentence added to the excerpts test), root `TestOfTypeFunction`,
  `TestOfTypePolymorphic`, `TestAPrimitivesValueIsNotAChild`, funcs
  `TestFilteringFunctions`.
- New: `conformance/oftype_primitive_system_type_test.go` (getValue controls per
  B1/C1, T4 consistency, T1c registry with interleaved items and where/select,
  analyzer cases with the `'a'.ofType(System.String).id` gap logged, migration
  replacements); `corpusdiff/oftype_primitive_system_type_test.go` (T2/T3: walker
  generalised in `quantity_system_type_test.go` with a leaf visitor, floors per
  version and kind from the packages, metadata places, System-coded places by
  their fhir-type oracle, sampling: 1 per file and kind, 150 per kind);
  `difftest/oftype_system_type_battery_test.go` with `expected.tsv` and
  `expected.py` in the battery dir.
- Records: CONFORMANCE.md, `docs/upstream-findings.md` (JAVA-17 reworded, JS-15,
  SPEC-9 annotated, SPEC-10), plan 017 §7 pointer, plan 037 §5 widened. CHANGELOG
  untouched.
- Durations: T2/T3 corpus test 12.9 s, 0.56 GB RSS (measured first at two places
  per file: 97 s, so cut); conformance new tests under 0.2 s.

### Battery (exit criterion 2, C3)

`expected.tsv` (620 rows) was written from H1-H4 by `expected.py` before the run;
the engine matches all 620 (`TestTheOfTypeSystemTypeBatteryAnswersAsTheRulesSay`).
Three-engine run (fhirpath.js 5.2.0, validator 6.10.2, `-jobs 2`, output in the
scratchpad): 307 agree, 313 differ, classified:

| n | engine / fhirpath.js / validator | Class |
|---|---|---|
| 206 | empty / empty / error | the validator rejects the unqualified System names (148, bare `Date` included) and the qualified `System.Date` (58) (JAVA-17, open part) |
| 51 | empty / value / empty | fhirpath.js keeps by the table (JS-15) |
| 25 | empty / error / error | `System.string` (R5's example): 017 D4d, unchanged |
| 21 | empty / value / error | unqualified name: fhirpath.js keeps, validator rejects |
| 3 | value / error / error | R4 `Patient.id.ofType(System.string)`: kept by name here |
| 3 | value / value / empty or error | R4 `Patient.id.ofType(System.String)`, `Patient.id.ofType(String)`, `Patient.name.id.ofType(System.String)`: the validator drops (2) or rejects (1) them (JAVA-17 note), H2 follows `is()` |
| 2 | value / empty / value | valueless `birthDate.ofType(date)`: fhirpath.js drops; rendering differs from the validator's `[null]` |
| 2 | 1 or 0 / 4 / 0 | `descendants().ofType(System.String).count()` |

No row where the validator alone drops a FHIR primitive the model types as a
FHIR primitive; its R4 drops of `Patient.id` and `Patient.name.id` are the System-typed element of H2.

### Mutations (fresh copy, targeted tests, each restored from the original text)

| # | Mutant | Killed by |
|---|---|---|
| M1 | table branch restored | root, funcs, conformance GetValue, battery, corpusdiff |
| M2 | every primitive kept | root, funcs, conformance, battery, corpusdiff |
| M3 | System-typed elements dropped (with a model) | conformance T1b, battery |
| M4 | `id` kept by name (017 D4b) | conformance (choice, T1b), battery, corpusdiff |
| M5 | no-model plain elements dropped | root, conformance T4 |
| M6 | no-model choices kept by the R4 table | root, funcs, conformance choice |
| M7 | valueless primitives kept | conformance D4c, battery |
| M8 | System.Any drops primitives | funcs, conformance registry |
| M9 | registry keeps its own branch | funcs, conformance T1c |
| M10 | T2 walker skips `_x` metadata | corpusdiff (meta floor and sample) |
| M11 | `getValue()` returns the primitive | conformance GetValue |
| M12 | System name not canonicalized | conformance (T1b, GetValue), battery |
| M13 | EqualFold instead of exact type | root, funcs, conformance, battery, corpusdiff |

13 of 13 killed. First M7 (as planned) survived and exposed the dead
`IsValueless` branch (removed, M7 redefined); first M9 did not compile and was
rewritten; M3 as first written overlapped M5 and was narrowed to System-typed
elements with a model.

### Code review round 1 (Codex): findings and changes

| # | Finding | Change |
|---|---|---|
| 1 | medium: without the `IsValueless` guard, a valueless `NewObjectValueWithType(..., "String")` passed with `WithVariable` was kept by `%v.ofType(String)` (count 1) and dropped by `ofType(System.String)` (0), in seven modes and in the registry | The guard is back in `ofTypeMatches`, before the FHIR-primitive branch (valued primitives keep exact equality). `TestOfTypeSystemTypeAValuelessTypedObjectIsDropped`: no model and R4/R4B/R5 with and without `FHIRTypes`, expression and registry, `String`, `System.String`, `System.string` drop it and `System.Any` keeps it |
| 2 | medium: the matrix lacked qualified Quantity (a mutant keeping markdown as `System.Quantity` survived) | `Quantity` added to `systemTypeOrder` (so `System.Quantity` and `System.quantity` run in every conformance matrix; bare `Quantity` keeps its FHIR meaning) and to the corpus `primitiveSystemTypes`; `TestOfTypeSystemTypeBareLong` (A5: evaluator error with a model; A7: registry keeps nothing) |
| 3 | medium: the corpus floors counted enumerated places, not evaluated ones; a cap of 1 still passed; missing packages skipped every version | `primitiveEvaluatedFloors` per version and kind (plus `primitiveMetaEvaluatedFloor`) on evaluated places; `FHIRPATH_CORPUS_REQUIRED=1` (set by `make check`) fails instead of skipping when a package is unavailable; `FHIRPATH_CORPUS_EXHAUSTIVE=1` evaluates every place (base checks); each sampled place also runs with a literal of each System type mixed in, checking the survivor count, the `where($this is ...)` twin and that the literal is the last survivor |
| 4 | medium: the battery test checked only cardinality (`p1` replaced by `wrong` passed) | `expected.py` derives `empty`, `kept:v1\|v2` (ordered, from the fixtures) and `error:type`; the test compares the values (objects as JSON) and tells a type error from any other failure |
| 5 | medium: reference classification misattributed rows (the 206 Java errors are not all unqualified: `System.Date`, `System.Long`, `System.Any`, `System.STRING`, `name.id`) | Reclassified by spelling and observed triple in CONFORMANCE.md, JAVA-17 and the Battery section above; SPEC-9 stays specific to `ofType`; SPEC-10 cites R6's `Resource.id` apart: no R6 package is pinned, so that part is not checked and is stated so |
| 6 | low: the Analyze gap (C2) was only logged | `TestAnalyzeAfterOfTypeSystemString` fails if the gap closes unnoticed (an unexpected pass of a rejection) and has a control (`ofType(code).nonexistent` rejected, so lost type information is detected) |
| 7 | low: `given.getValue()` is empty for several names; comments in English | `given.select(getValue())` in CONFORMANCE.md; the comments added by this plan are in Spanish, identifiers and spec quotes in English |

Reclassification of the 313 differing battery rows (this engine / fhirpath.js / validator): 206 empty/empty/error (unqualified names 148, `System.Date` 58); 51 empty/value/empty (JS-15); 21 empty/value/error (20 unqualified, `System.Long` 1); 25 empty/error/error (`System.string` 23, `System.STRING` 2); 3 value/error/error (R4 `Patient.id.ofType(System.string)` 1, `System.Any` 2); 3 R4 rows (`Patient.id.ofType(System.String)`, `Patient.id.ofType(String)`, `Patient.name.id.ofType(System.String)`); 2 valueless `birthDate.ofType(date)`; 2 `descendants()` counts.

Mutations of the round (fresh copy, same driver; the first failing step is shown):

| Mutant | Killed by |
|---|---|
| M1-M6, M8-M13 (as above) | killed again with the new tests (root, funcs, conformance, corpusdiff) |
| M7 valueless typed ObjectValue kept (guard returns true) | `TestOfTypeSystemTypeAValuelessTypedObjectIsDropped` |
| M14 markdown kept as `System.Quantity` | conformance matrix (`System.Quantity` rows) |
| M15 corpus sample total cap of 1 | corpusdiff evaluated floors |
| M16 battery expected `n1` replaced by `wrong` | `TestTheOfTypeSystemTypeBatteryAnswersAsTheRulesSay` |

16 of 16 killed.

Exhaustive corpus run (`FHIRPATH_CORPUS_EXHAUSTIVE=1 FHIRPATH_CORPUS_REQUIRED=1`, once, with a `make check` and the mutation round running beside it, so the times are an upper bound): every place of the pinned examples evaluated with the base checks (count 1, the sum over the System types and its `where($this is ...)` twin, the literal union, the FHIR-name control); the per-type mixed checks run on the sample only. PASS in 6,079 s (r4 3,114 s, r4b 1,043 s, r5 1,922 s), peak RSS 0.57 GB. The default run (sample of one place per file and 150 per kind) takes about 20 s and 0.57 GB; `make check` runs it with `FHIRPATH_CORPUS_REQUIRED=1`. `make check`: rc 0, lint 0 issues.

### Code review round 2 (Codex): findings and changes

| # | Finding | Change |
|---|---|---|
| 1 | medium: the corpus walker never reported a primitive that has only its `_x` (R4 `ActivityDefinition-administer-zika-virus-exposure-assessment.json`, `timing.event[0]`: count 1, no value, zero visits) | `placeVisitor.valueless`: each `_x` item with no value in `x` at its position (absent, or null in an array) is reported once, never when `x` has a value there. The test evaluates it in sampled and exhaustive modes (`checkValuelessPlace`: count 1; every `ofType(System.X)` and `where($this is System.X)`, X not Any, gives 0 by H4; `System.Any` and the declared FHIR name give 1) and holds floors for found and evaluated places (R4 21 / 15, R4B 9 / 9, R5 10 / 10) |
| 2 | low: `TestOfTypeSystemTypeKeepsTheItemOrNothing` took the engine's own answer as expected, so a keep-every-primitive mutant survived | It asserts `[]` and count 0 for every System type, from the rule H1 |
| 3 | low: three rows called "`Patient.id` rows" (one is `Patient.name.id`); the 148 unqualified rows omitted bare `Date` | Reworded (`Patient.id.ofType(System.String)`, `Patient.id.ofType(String)`, `Patient.name.id.ofType(System.String)`) in the plan, CONFORMANCE.md and JAVA-17; `Date` added to the list (148 + 58 `System.Date` = 206) |
| 4 | low: English comments in `expected.py` | Translated to Spanish; `expected.tsv` regenerates byte for byte |

Mutations (fresh copy; M1-M16 as before, all killed again; the first failing step is shown by the driver): M10 now removes the `_x` descent in the new walker (killed by the corpus floors). **M17** the walker skips metadata-only primitives: killed by the corpus test (the valueless floors). **M18** keep every primitive: killed by root and funcs tests, and alone by `TestOfTypeSystemTypeKeepsTheItemOrNothing`. 18 of 18 killed. The exhaustive corpus mode was not rerun (it took 6,079 s in round 1).

### Code review round 3 (Codex): findings and changes

Round 3 did not converge. The user decided on 2026-12-25 to fix the findings without a fourth round.

| # | Finding | Change |
|---|---|---|
| 1 | medium: the exhaustive corpus check compared the aggregate `count["valueless"]` with `sampled["valueless"]`, never incremented, so `FHIRPATH_CORPUS_EXHAUSTIVE=1` always failed falsely | The comparison is the pure function `exhaustiveGaps(count, sampled)`, which skips the aggregates `meta` and `valueless` (the `valueless:*` kinds are compared one by one). `TestExhaustiveGaps`: complete coverage gives no gaps, one missing `valueless:dateTime` gives one, one missing plain string place gives one. The full exhaustive mode was not rerun |
| 2 | low: the plan table and JAVA-17 called the three R4 rows `Patient.id`; the 206 row called all of them unqualified | Named by expression; the 206 row is split (148 unqualified incl. bare `Date`, 58 `System.Date`) |
| 3 | low: English comments in `expected.py` | Translated; the header strings it writes into `expected.tsv` stay as they are, and `expected.tsv` regenerates byte for byte |

Mutations: M15, M16 and M17 killed again; **M19** (the exhaustive comparison counts the aggregate key again) is killed by `TestExhaustiveGaps`. 4 of 4 killed.

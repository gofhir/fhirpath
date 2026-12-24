# 035 — The hand-written abstract resource types tied to the specification (FP-18)

Branch `fp18-abstract-resource-types-from-spec`, from main 69a106b.

## 1. Prior review (2026-12-20)

### What the code does

`types.IsAbstractResourceType` (`types/object.go`) is a hand-written switch:
`Resource`, `DomainResource`, `CanonicalResource`, `MetadataResource`. It is
exported, and every caller passes it a type the model declares for an element
(`TypeOf`):

- `types/object.go`: child order (`ChildElements`), `jsonValueToFHIRValueWithType`
  (an object under such a type is read by its `resourceType`), `fieldTyping.placed`.
- `types/typed_equivalent.go`: `stateKey`, `stateType`.
- `eval/evaluator.go`: whether children are placed at the element path.

The question it answers: is the declared type one whose instance names its own
type in `resourceType`, so that the declared type is only a base?

### Measured in the pinned core packages

A probe over every non-logical StructureDefinition (`abstract`, `kind`,
`derivation`) and every snapshot element's type codes:

| version | abstract, kind resource | abstract, complex type | abstract types declared by an element (Resource counts every non-logical snapshot, profiles included, as T1 measures; the other two columns were counted without profiles) |
|---|---|---|---|
| R4 4.0.1 | Resource, DomainResource | Element, BackboneElement | Resource (190), Element (14), BackboneElement (459) |
| R4B 4.3.0 | Resource, DomainResource | Element, BackboneElement, DataType | Resource (180), Element (13), BackboneElement (483) |
| R5 5.0.0 | Resource, DomainResource, CanonicalResource, MetadataResource | Base, Element, BackboneElement, BackboneType, DataType, PrimitiveType | Resource (279), Element (17), BackboneElement (613) |

So:

- The list equals the union of the abstract **resource** types over the three
  versions. In R4 and R4B, CanonicalResource and MetadataResource do not exist,
  and no element declares them, so the extra names answer nothing wrong.
- FP-18's description ("R4B adds DataType, R5 five more") counts abstract
  complex types. Those must stay out: an element typed `Element` or
  `BackboneElement` defines its own children, and its instance has no
  `resourceType`. Reading them as abstract resources would break navigation.
- Only `Resource` is ever declared by an element, in all three versions.

**Conclusion:** not a behaviour bug. As with FP-29 (plan 033), the defect is a
rule-5 one: a list of FHIR names written by hand with no test tying it to the
specification.

### Could it come from the model?

The fhirpath `AbstractTypes` interface (`model.go`, `IsAbstract`) exists for
this, but the gofhir models v2.10.0, and v2.11.0 too, do not implement it
(MOD-1, gofhir/models#90, already reported). Even with it, `IsAbstract` alone
would also say true for Element and BackboneElement. The answer would need
`IsAbstract(T)` and T being a resource. Taking it from the model is left for
when MOD-1 is fixed; no workaround here.

### Specification

- StructureDefinition.abstract: "Whether structure this definition describes is
  abstract or not - that is, whether the structure is not intended to be
  instantiated."
- Resource, in each version: "Every resource has a resourceType" and an element
  typed Resource holds an instance of a concrete resource
  (`DomainResource.contained`, `Bundle.entry.resource`).

### Other engines

Not applicable: an internal typing decision with no observable answer that
differs. `gofhir/server` (frozen) has nothing to take.

## 2. Plan

**No change in behaviour.** The list stays, documented as a rule-5 exception and
tied to the packages and to the models by tests, as in plan 033.

**Tests.**

- **T1** `corpusdiff/abstract_resource_types_test.go`,
  `TestAbstractResourceTypesAreTheSpecifications` (pinned packages, skipped if
  they can't be fetched). For each version:
  - Oracle: StructureDefinitions with `abstract: true`, `kind: resource` and
    `derivation: specialization`.
  - `IsAbstractResourceType(N)` must be true for each oracle name, and false for
    every other non-logical StructureDefinition name: resources, complex types
    (the abstract ones, Element, BackboneElement, DataType, Base…, included),
    primitives and profiles.
  - The names the function reports that the version lacks (the union minus this
    version's set) must be declared by no snapshot element of that version.
  - Guards: the oracle holds Resource and DomainResource, and in R5
    CanonicalResource and MetadataResource; the negative set holds Element and
    BackboneElement (and DataType from R4B on).
- **T2** `conformance/abstract_resource_types_test.go`,
  `TestAbstractResourceTypesFollowTheModels` (CI, R4, R4B, R5 models). Over the
  universe 033's T2 walks (reuse its walk), a type the function reports must be
  `Resource` or a subtype of it (`IsSubtype`), and no concrete resource from
  `AllResourceTypes()` may be reported. Every element the walk finds whose
  declared type the function reports must be declared `Resource`.

**Mutations, in a copy.**

- M1: drop DomainResource from the switch → T1 fails.
- M2: add Element → T1 fails.
- M3: add a concrete resource (Bundle) → T1 and T2 fail.
- M4: the oracle ignores `kind` (counts Element) → T1 fails.
- M5: the oracle ignores `abstract` → T1 fails.

**Docs.**

- `types/object.go`: a Spanish comment on the function pointing to the tests.
- CONFORMANCE.md: a "**A rule-5 exception.**" paragraph beside 033's.
- `docs/upstream-findings.md`: FP-18 closed by 035, not a behaviour bug, with
  the corrected reading (abstract complex types are not resources); MOD-1 still
  open in v2.11.0.

**Exit criterion.** T1 and T2 pass, M1–M5 make them fail, `make check` passes.

**Out of scope.** Taking the answer from the model (waits for MOD-1).

**Dependencies.** None. **Rule-5 exceptions.** This one, documented and tied by
tests.

## 3. Implementation and mutations

**Written.** `corpusdiff/abstract_resource_types_test.go`
(`TestAbstractResourceTypesAreTheSpecifications`), `conformance/abstract_resource_types_test.go`
(`TestAbstractResourceTypesFollowTheModels`, reusing `modelTypeUniverse` unchanged),
a Spanish comment on `IsAbstractResourceType`, the CONFORMANCE.md rule-5
paragraph, FP-18 and MOD-1 rows in `docs/upstream-findings.md`.

**Deviation from §2.** The oracle takes `derivation != "constraint"`, not
`derivation == "specialization"`: Resource, the root, declares no `derivation`
in R4 and R4B (the first run failed on it). A profile is what `constraint`
excludes.

**Observed (T1, run with -v, packages reached, not skipped).**

| version | types checked | oracle | reported but absent here |
|---|---|---|---|
| r4 | 650 | DomainResource, Resource | CanonicalResource, MetadataResource |
| r4b | 647 | DomainResource, Resource | CanonicalResource, MetadataResource |
| r5 | 297 | CanonicalResource, DomainResource, MetadataResource, Resource | none |

None of the absent names is declared by an element of its version.

**Observed (T2).** r4: 210 types, 3 abstract resources reported, 4299 elements
(143 declare Resource); r4b: 204, 2, 4242 (138); r5: 230, 4, 4999 (156).

**Mutations (scratch copy, `build` symlinked).**

| mutant | T1 | T2 |
|---|---|---|
| M1 drop DomainResource | fails (3 subtests) | fails |
| M2 add Element | fails | fails |
| M3 add Bundle | fails | fails |
| M4 oracle ignores `kind` | fails | n/a (oracle is T1's) |
| M5 oracle ignores `abstract` | fails | n/a |

No mutant survived.

### Code review round 1

Codex left three mediums and a low; all accepted and applied.

1. **T2 checked only direct children.** A model whose
   `TypeOf("Bundle.entry.resource")` said DomainResource still passed. T2 now
   walks every path (children of every universe type and of every nested
   backbone, `ResolvePath` for contentReference, visited set) and checks each
   declared and choice type; it also requires `Bundle.entry.resource` to be
   `Resource`. Paths walked: r4 7621, r4b 7716, r5 9471; elements declaring
   Resource: 146, 141, 159. **M6** (a wrapper whose TypeOf of that path says
   DomainResource, R4) fails T2.
2. **T1 skipped logical definitions, ignored JSON errors, read only the
   snapshot.** A decode error is now `t.Fatalf`. Logical definitions (FiveWs...)
   enter the negative set (a logical model is not an instance element, so its
   elements do not count as declared). One exception, by construction:
   MetadataResource exists in R4 as a logical definition only, and the list
   reports it for R5, so for a name that is an oracle name in another version the
   logical definition is covered by the union check (no element of this version
   declares it) instead of the direct one. The declared registry reads snapshot
   and differential of every non-logical definition. **Measured:** logical
   models declare Resource in R4 (the only one of the four names), nothing in
   R4B and R5; none declares CanonicalResource, MetadataResource or
   DomainResource. **M7** (FiveWs in the switch) fails T1; **M8**
   (CanonicalResource injected in a differential-only Patient) fails T1.
3. **Guards did not fail closed.** T1 now requires the versions checked to be
   exactly r4, r4b, r5, and for each version a non-empty registry that holds
   Resource and at least one Resource element; the count is logged. **M9**
   (drop R5) and **M10** (registry disabled) fail T1.
4. **Docs.** Resource element counts in §1 are now 190/180/279 (every non-logical
   snapshot, as T1 measures; they were 147/142/162 without profiles).
   MetadataResource exists in R4 only as a logical definition. CONFORMANCE.md now
   states exactly what T1 covers.

**Mutations re-run:** M1-M10 all fail; M4, M5, M7-M10 are T1-only by design
(oracle, logical set, registry, versions), M6 is T2-only.

### Code review round 2

Codex left five mediums; all accepted and applied.

1. **T2 lacked 033's quantity seeds.** An R4 wrapper returning DomainResource for
   `TypeOf("SimpleQuantity.value")` passed. The seeds now come from one helper,
   `walkSeeds` (`conformance/quantity_types_test.go`), used by both
   `TestQuantityTypesFollowTheModels` and T2. Universe: r4 212, r4b 206, r5 232
   types (it was 210/204/230); paths walked 7637/7732/9487. **M11** fails T2.
2. **The nested-path guard queried the model apart from the walk.** The walk now
   records the declared types it saw at each path, and the guard reads that
   record for `Bundle.entry.resource`. **M12** (drop `queue = append(queue,
   path)`) and **M13** (no children for `Bundle.entry`) fail T2.
3. **T2 accepted a model map without R5.** It now requires exactly r4, r4b, r5.
   **M14** fails T2.
4. **T1 skipped a definition without url.** It now fails (`t.Fatalf` with the
   file name) on a StructureDefinition missing url, name or kind. **M15** (the
   cached R4 Patient replaced by `{}`) fails T1.
5. **`""` in the switch passed.** Both tests assert
   `IsAbstractResourceType("")` is false (an unknown `TypeOf` is `""`). **M16**
   fails both.

**Mutations re-run:** M1-M16 all fail (T1 or T2 as in round 1; M16 both).

### Code review round 3

Round 3 did not converge. On 2026-12-20 the user decided to apply items 1-3,
reject item 4, and close without a fourth round.

| # | Finding | Resolution |
|---|---|---|
| 1 | T2 checked `ChoiceTypes("Observation.value")` but not `TypeOf` of the concrete variant path navigation uses (`Observation.valueQuantity`) | Applied: for each choice path the walk sees, it also checks `TypeOf(path + UpperFirst(variant))`, records it and walks it (paths walked: r4 8624, r4b 8765, r5 10842) |
| 2 | The version guards accepted a duplicated input under another label | Applied. T1 reads each label's `package.json` (name and version must be hl7.fhir.r4.core 4.0.1, r4b.core 4.3.0, r5.core 5.0.0) and the three directories must differ. T2 fingerprints each model by `HasType` of MedicinalProduct (R4 only), Citation (R4B and R5) and Transport (R5 only); the models expose no version accessor |
| 3 | A case-insensitive implementation passed | Applied: both tests assert the lower and upper case forms of the four names are false |
| 4 | A missing pin skips T1 whole | **Rejected** by the user: `TestEveryPackageComparedIsPinned` already catches an unpinned package in the full run and in `make check` |

**Mutations (scratch copy), all fail.**

| mutant | T1 | T2 |
|---|---|---|
| M1 drop DomainResource; M2 add Element; M3 add Bundle | fails | fails |
| M4 oracle ignores `kind`; M5 oracle ignores `abstract` | fails | n/a |
| M6 `Bundle.entry.resource` wrapper | n/a | fails |
| M7 FiveWs in the switch; M8 differential-only injection; M9 drop R5 (T1); M10 registry off | fails | n/a |
| M11 `SimpleQuantity.value`; M12 no queue append; M13 `Bundle.entry` without children | n/a | fails |
| M14 drop R5 from T2 | n/a | fails |
| M15 Patient SD `{}` | fails | n/a |
| M16 `""` in the switch; M20 ToLower and lowercase cases | fails | fails |
| M17 `Observation.valueQuantity` wrapper | n/a | fails |
| M18 R4B package under r4 | fails | n/a |
| M19 R4B model under r5 | n/a | fails |

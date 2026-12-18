# 033 — The Quantity types checked against the specification (FP-29)

FP-29 (`docs/upstream-findings.md`, from plan 026's adversarial round, A6):
`quantityTypes` (`types/object.go`) names Quantity and the six types that
derive from it by hand, where the specification's type ancestry could tell
them (charter rule 5).

## 1. Prior review (2026-12-10)

### Where the list is used

`quantityTypes` decides whether an object a model (or a caller) typed is a
FHIR Quantity, and so converts to a System.Quantity. Three readers use it:

- `ObjectValue.typedQuantity` (`types/object.go`): `~` between two objects.
- `ObjectValue.quantityValue` (`types/object.go`): `AsQuantity`, and through
  it `=`, the order operators, `|`, `in`, `contains` and `distinct()`.
- `types/collection.go`: whether an object with a value past the bound, or
  with no value, still counts as a quantity.

Objects get their type through six routes: `TypedChildren`, `GetCollectionWithType`,
`GetChoiceCollectionWithType`, `ReadRootWithType`, `funcs/fhir.go`,
`funcs/reflection.go`, and the public `NewObjectValueWithType`, which a
caller can use without any model. The `types` package holds no model.

### What the specification says

The FHIR page maps `FHIR.Quantity` to `System.Quantity` (R4, R4B and R5 pinned
texts, "FHIR.Quantity / System.Quantity (see below)"). A type that
specializes or constrains Quantity is a Quantity.

### Measured: the packages, the models and the list agree

Probe 1. The closure of `baseDefinition` up to
`http://hl7.org/fhir/StructureDefinition/Quantity`, over every
StructureDefinition in the pinned core packages (`hl7.fhir.r4.core` 4.0.1,
`hl7.fhir.r4b.core` 4.3.0, `hl7.fhir.r5.core` 5.0.0, the corpusdiff cache,
SHA-256 as in plan 004). The same seven names come out in all three versions:

| name | type | derivation |
|---|---|---|
| Quantity | Quantity | specialization |
| Age, Count, Distance, Duration | itself | specialization |
| SimpleQuantity, MoneyQuantity | Quantity | constraint |

Probe 2. With `models/{r4,r4b,r5}` v2.10.0, `IsSubtype(t, "Quantity")` is
true for these seven names and false for Money, Range and Element.
`ParentType` gives Quantity for the six.

The hand-written list is exactly this set in every version. **FP-29 is not a
behaviour bug.** What is missing is the rule-5 check that keeps the list tied
to the specification.

### Options

1. **Keep the list and check it against the packages (recommended).** This
   follows plan 017 D3 (`PrimitiveConversion`, recorded in CONFORMANCE.md as a
   rule-5 exception). A test derives the set from the pinned core packages and
   checks the list against it through the public API. The list stays because:
   - the `types` package is model-free by design;
   - `NewObjectValueWithType` is public and works without a model.
2. **Read it from the model at run time.** This would thread `IsSubtype` into
   `types` through the six typing routes, and still leave the model-free
   constructor needing a fallback. It changes nothing for the official models
   (probe 2). It would only help a custom model that adds its own Quantity
   profile. That is an architectural change for no measured gain, so it is
   discarded. It is recorded as a possible follow-up if such a model appears.

`gofhir/server` (frozen) has no Quantity typing of its own: its FHIRPath
adapter uses this library. Nothing to take.

## 2. Plan

**Scope:** tests and documentation only. No production change beyond the
comment on `quantityTypes`, which will point to the test and the exception.

**Tests**

**T1:** `corpusdiff/quantity_types_test.go`, `TestQuantityTypesAreTheSpecifications`.
It runs for R4, R4B and R5 against the pinned core packages, and fetches or
skips them as `TestCoreConstraintsAnalyze` does. Steps:

1. Read every StructureDefinition whose kind is not `logical`.
2. Compute the `baseDefinition` closure to Quantity. That set is the oracle.
3. For each complex-type name N in the package, build
   `types.NewObjectValueWithType({"value":1,"unit":"mg","system":"http://unitsofmeasure.org","code":"mg"}, N)`.
4. Require `AsQuantity` to succeed if and only if N is in the oracle set.
   This uses only the public API, and catches a name too many or one missing.
5. Also require the version's model to answer `IsSubtype(N, "Quantity")` the
   same way, so a model that drifts from its package fails too.
6. Guard: require the oracle set to be non-empty and to contain `Quantity`.

**T2:** the same check in conformance, which CI runs. The core packages are
not there, so T2 asserts the three models: for every name in T1's oracle,
`IsSubtype` is true and `AsQuantity` succeeds. For Money, Range, Ratio,
Coding, SampledData and Element it is false, and `AsQuantity` fails.

Expected values come from the packages (T1) and from the probe table above,
not from running the engine.

**Mutations, run in a scratch copy**

- M1: remove `Count` from `quantityTypes`. T1 and T2 must fail.
- M2: add `Money`. T1 and T2 must fail.
- M3: make the oracle's closure stop one step early, so it keeps only direct
  children. T1's guard or its comparison must fail; if neither does, the
  guard is too weak.

**Docs**

- CONFORMANCE.md: a rule-5 exception paragraph, next to the
  `PrimitiveConversion` one. It names the list, the reason it stays, and T1.
- `docs/upstream-findings.md`: close FP-29.
- This plan.

**Exit criterion:** T1 and T2 green in R4, R4B and R5; M1 and M2 killed;
M3 killed or the guard hardened; `make check` green.

**Out of scope:** option 2 above; FP-6.

**New dependencies:** none.

## 3. Implementation

Files: `corpusdiff/quantity_types_test.go` (T1),
`conformance/quantity_types_test.go` (T2), a comment on `quantityTypes`
(`types/object.go`), CONFORMANCE.md (rule-5 exception), `docs/upstream-findings.md`
(FP-29 closed).

T1 per version (every non-logical StructureDefinition in the package: resources,
primitive types, complex types, profiles; the oracle is the same seven names
everywhere: Age, Count, Distance, Duration, MoneyQuantity, Quantity,
SimpleQuantity):

| version | names checked | resource | primitive-type | complex-type |
|---|---|---|---|---|
| r4 | 650 | 191 | 20 | 439 |
| r4b | 647 | 183 | 20 | 444 |
| r5 | 297 | 225 | 21 | 51 |

T2: the type universe of each model, walked from its resources through
`ChildElements`/`TypeOf`/`ChoiceTypes` (plus the seven quantity names as seeds,
since SimpleQuantity and MoneyQuantity are profiles no element declares):
r4 209, r4b 204, r5 224 types, in about 10 ms. Each must agree between
`IsSubtype(T, "Quantity")` and `AsQuantity` on a typed object.

Mutations, in a scratch copy:

| mutation | T1 | T2 |
|---|---|---|
| M1 remove `Count` from `quantityTypes` | killed | killed |
| M2 add `Money` | killed | killed |
| M3 closure without the chain walk (T1 only) | killed by the guard | n/a |

## 4. Code review round 1

**R1 (medium).** T1 checked only `complex-type` names, so adding `"Patient"` to
`quantityTypes` left T1 and T2 green. Fix: T1 checks every non-logical
StructureDefinition name in the package; the per-kind counts stay in the log.

**R2 (medium).** T2 used a fixed list of six negative names, so adding
`"HumanName"` stayed green. Fix: the universe comes from each model (breadth-first
walk from `AllResourceTypes()`, with cycle guard and `ResolvePath`); the fixed
negative list is gone and the seven positive names remain only as a guard, with
HumanName, Money, Patient and at least 100 types.

Mutations in a scratch copy, all with T1 and T2 failing: add `Patient`, add
`HumanName`, add `Money`, remove `Count`.

## 5. Code review round 2

**R3 (medium).** The T2 walk missed ancestor types the model declares (Element,
DomainResource...): adding `"Element"` to `quantityTypes` left T2 green. Fix:
every collected type also enqueues its `ParentType`, so the chain up to `""`
(Element, BackboneElement, DomainResource, Resource, DataType, Base where the
version has them) joins the universe.

**R4 (medium).** Dropping the `ChoiceTypes` enqueue left T2 green (SampledData,
oid, uuid fell out). Fix: the guard list now has one name per route: Patient
(resources), HumanName and Money (element types), SampledData, oid and uuid
(only through `ChoiceTypes`), Element and DomainResource (only through
`ParentType`), plus the seven quantity names; each is commented in the test.

Mutations in a scratch copy, T2 failing in all: add `Element`, add
`DomainResource`, add `Patient`, add `HumanName`, add `Money`, remove `Count`,
drop the `ChoiceTypes` enqueue, drop the `ParentType` enqueue.

New universe sizes: r4 211, r4b 206, r5 230 types (was 209, 204, 224).

## 6. Code review round 3

**R5 (medium, reproduced).** The T2 walk missed declared abstract types that no
element or ancestry chain reaches: `MetadataResource` (declared in R4 and R5,
not R4B) and `CanonicalResource` (R5 only). Adding either to `quantityTypes`
left T2 green; T1 caught it.

Decision (user, 2026-12-18): option 1. Fix: T2 seeds the walk with those two
names when the model declares them (`HasType`) and the guard requires each
declared one in the universe. The models expose no type-enumeration API, so the
list is the abstract types the walk cannot reach; T1 stays the exhaustive check
over every type in the packages. CONFORMANCE.md rule 5 now describes T2 and T1
accordingly.

Mutations in a scratch copy, T2 failing in all: add `MetadataResource` (r4,
r5), add `CanonicalResource` (r5), remove the new seeding (guard), add
`Element`, `Patient`, `HumanName`, `Money`, remove `Count`, drop the
`ChoiceTypes` enqueue, drop the `ParentType` enqueue. Per the 3-round cap no
fourth round is opened; the fix was verified by mutation instead.

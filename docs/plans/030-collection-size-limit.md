# 030: where `WithMaxCollectionSize` applies (#242)

## 1. Prior review (2026-12-02)

**Documentation.** `options-and-context.md` (EN and ES) says the option caps "any
intermediate collection". `options.go` says "output collection size". Default:
10,000.

**Specification.** The limit is the engine's own; no FHIRPath text governs it.

**gofhir/server (frozen).** It does not use the option.

**Consumers.** go-validator sets 10,000 (`pkg/constraint/constraint.go:398`).
go-searchindex raised its default to 1,000,000, since 10,000 left `patient`
unindexed for Synthea Provenance with up to 16,326 `target`
(`extractor.go:50-55`, user decision 2026-10-18).

**Measured on 12380da** (scratchpad `probe030/limit.txt`, `grow.txt`), limit 2
over three components:

| Checked: error | Not checked: all items returned |
|---|---|
| `where()`, `select()`, `repeat()`, `repeatAll()`, `aggregate()` | navigation, `children()`, `descendants()`, `\|`, `union()`, `combine()`, `split()`, `toChars()`, `distinct()`, `sort()`, `trace()`, and predicates `all()`, `exists(criteria)` |

- **Growth past the resource.** With limit 10 over a 42-node document,
  `descendants()` chained 1 to 4 times gives 42, 441, 2,870 and 13,300 items,
  with no error. `descendants().descendants()` is the example the
  documentation uses for a pathological expression.
- **Default limit over a Provenance with 16,326 targets.** `Provenance.target`,
  `.target.reference`, `.target.exists()` and `descendants().count()` answer;
  `target.where(true)` is an error. Checking navigation at the default would
  turn the first four into errors.

## 2. Decision D1 (the user's)

- **A.** Check every collection, navigation included, as the issue proposes.
  It matches the documentation, and breaks callers at the default limit,
  go-validator among them, on valid resources.
- **B (recommended).** Check what can outgrow the resource and is not checked:
  `descendants()`, `children()`, `|`, `union()`, `combine()`, `split()` and
  `toChars()`. Plain navigation stays unchecked: over items that do not
  repeat, a step yields at most what the resource holds. Over repeated items
  (`descendants().descendants().x`) it can yield more, which the check on the
  step before bounds only in part; to settle in step 2. The documentation says so. `descendants()` on a
  resource of more than 10,000 nodes becomes an error at the default, so the
  increment measures the official examples first.
- **C.** Document what the engine does, and change no behavior.

**The user chose B (2026-12-02).**

## 3. What B breaks (measured 2026-12-02 on 12380da)

The functions B would check appear in official invariants that run on every
resource or element:

| Invariant | Expression (R4 unless noted) |
|---|---|
| `ele-1` (every element) | `hasValue() or (children().count() > id.count())` |
| `dom-3` (every DomainResource with `contained`) | `%resource.descendants().reference \| %resource.descendants().as(canonical) \| …` |
| `csd-1` (CodeSystem) | `concept.code.combine($this.descendants().concept.code).isDistinct()`; R5: `%resource.concept.descendants()` |
| `que-2` (Questionnaire) | `descendants().linkId.isDistinct()` |

Official resources (R4, R4B and R5 examples and core packages) with more than
10,000 descendants: 28 Bundles plus 6 CapabilityStatements, 4 CodeSystems
(`dicom-dcim`, 13,860), 3 ImplementationGuides (`ig-r4.json`, whose
`manifest` has 40,938 children), 6 StructureDefinitions
(`ExplanationOfBenefit`, 10,026 to 12,806), 2 ValueSets and 4 R5
Questionnaires (12,754 to 25,351). Today, at the default limit, `csd-1` on
`dicom-dcim`, `que-2` on the four Questionnaires and `ele-1` on the IG's
`manifest` answer. With B as listed, each becomes an error.
(Scratchpad `probe030/m/corpus.txt`, `probe030/inv/inv.txt`.)

**Navigation over repeated items is not bounded by B either.** At the
default limit, `Bundle.entry.select(%resource).entry.count()` over a Bundle of
n entries answers n² with no error: 4,000,000 items in 564 ms for n = 2,000.
`select()` checks its own output (n items); the step after it multiplies.

## 4. Proposal: B with the resource as floor (B′, for the user)

What grows a collection beyond the input is repetition: navigation over
distinct nodes yields at most every node once, and `split()` and `toChars()`
yield at most one item per character. So a collection larger than the input
document must repeat something. B′:

- An item count above `max(limit, size of the input)` is an error, where the
  size is the bytes of the root's JSON (every node and character takes at
  least one, and the engine already holds them).
- It is checked where B checks and also where navigation builds its output,
  closing the n² hole above.
- The existing checks in `where()`, `select()`, `repeat()`, `repeatAll()` and
  `aggregate()` keep the plain limit, so nothing that errors today stops
  erroring. (Open to review: whether they should take the floor too, which
  would make `Provenance.target.where(true)` answer.)

Under B′, `ele-1`, `csd-1`, `que-2` and `dom-3` answer on every official
resource, as today (no item count reaches the byte size), and
`descendants().descendants()` and the n² navigation error. To confirm by
measurement in the tests.

The documentation then says: the limit bounds how far a collection can grow
beyond the input, not the size of the input itself.

**The user chose B′ (2026-12-02)**, and the plan's adversarial round waits
for Codex (no quota until 2026-12-04).

## 5. Plan

### Scope (revised after adversarial round 1, §6)

1. **The floor.** Two sizes of the input, computed together by one scan of
   the raw `Data()` bytes (read only, so safe on shared roots, and it does
   not load a Document's cached objects), at most once per evaluation and only
   when a count first passes the limit:
   - **nodes**: every JSON value that is not an array (objects, array items,
     field values, `null` included; a `_x` element counts apart from its
     primitive, which only overcounts), the root included, `resourceType`
     excluded, over the root and the caller's variables (`SetVariable`, which is how
     go-validator passes `%resource` and `%rootResource`,
     `pkg/constraint/constraint.go:381-407`). It bounds sites that yield
     nodes. Official examples run 22 to 97 bytes per node, so a byte floor
     would let a 10 MB Bundle build 1.59 M items (R1-F1).
   - **bytes**: the JSON bytes of the same, for `split()` and `toChars()`,
     which yield one item per character at most.
   Variables made by `defineVariable()` do not count: an expression must not
   raise its own floor. The cache is installed at evaluation start by one helper
   that also starts the clock, called from both entry points that call
   `startClock` today (`plan.go:603`, `evaluator.go:702`), as a pointer the copies `WithThis` makes
   share; it lives one evaluation, so a `SetVariable` between evaluations is
   always seen. A context without a cache (one never started) computes the
   floor on demand; the floor is never taken as 0. A primitive root counts
   its `_x` element too.
2. **One check, two thresholds.** `CheckCollectionSize` keeps the plain limit
   for its current callers. A new check errors only when
   `len > max(limit, floor)`. A limit of 0 or below disables both, as today.
3. **Where the new check runs**, before or while building, so nothing is
   built past the bound:
   - `descendants()`: inside the walk, as each child is appended;
   - `children()`: after each input item;
   - `combine()`: on `len(c)+len(other)` before allocating. The threshold
     is `max(limit, nodes)`, or `max(limit, nodes, bytes)` when either
     operand alone is above `max(limit, nodes)`: such an operand can only
     come from `split()`/`toChars()` (or a `|` holding their output), which
     bytes already bound (R2-2, R3-1). Chained `defineVariable` doubling
     (393,216 items in 17 steps on main) still errs at the first step past
     the floor, and no chain exceeds `max(limit, nodes, bytes)`;
   - `split()`: on `strings.Count(str, sep)+1` before splitting (empty
     separator: rune count), against bytes;
   - `toChars()`: on the rune count, against bytes;
   - navigation: `navigateMember` returns an error as well, after each input
     item; its callers are `plan.go:97`, `evaluator.go:888` and the public
     `Context.Member`. `Member` keeps its signature and stays unchecked
     (public API); a new `Context.MemberChecked` returns the error, and
     `extension(url)` and `getExtensionValue()` (`funcs/fhir.go:472,511`)
     move to it.
   `|` and `union()` are not checked: they deduplicate, so their output never
   exceeds the distinct items of operands that are already bounded (R1-F6).
4. **`EnforceCollectionLimit`**, which truncates and has no caller in this
   repo, is left as is (public API).
5. **Documentation**, EN and ES: `options-and-context.md`, `performance.md`,
   `api-reference/options.md`, the `options.go` comment and `CHANGELOG.md`.
   They say exactly:
   - `where()` checks its input; `select()` its input and output; `repeat()`
     and `repeatAll()` each level; `aggregate()` `$total` between steps;
   - elsewhere the limit bounds growth beyond the input's nodes (characters
     for `split()` and `toChars()`), not its size;
   - the default of 10,000 applies to the `*WithOptions` calls;
     `Evaluate` and `Document.Evaluate` set no limit;
   - what it does not bound: strings built in an expression, and time
     (`descendants().all(descendants().exists())` stays quadratic; the
     timeout bounds it);
   - items from outside the input (`resolve()`, `elementDefinition()`) do not
     raise the floor (R1-F5).
   The example that navigates `Bundle.entry.resource` with a limit of 500 is
   rewritten.

### Out of scope

- Applying the floor to the five functions that check today (would relax
  `Provenance.target.where(true)`, which errors today). Recorded for review.
- `distinct()`, `sort()`, `trace()`, `intersect()`, `exclude()`, `tail()`,
  `skip()`, `take()`, `ofType()`: their output is never larger than their
  input.
- `repeat()` already checks per level; `defineVariable()` does not build.

### Exit criterion (revised, §6)

- Each site's unit tests at limit 2 (floor stated per case) pass over R4,
  R4B and R5, with the model and with no model.
- **No change on valid input:** over the official resources with more than
  10,000 nodes (R4, R4B, R5 examples and core packages, section 3; only they
  can reach the floor), every invariant of the resource's StructureDefinition
  is evaluated at each element it applies to, as go-validator does (element
  as root, `%resource` and `%rootResource` as variables), and `ele-1` at every
  element. At the default limit each answers exactly what main answers. A
  command in the repo reproduces it; its cost is measured before adoption.
  The mutant "floor from the root only" is killed by the unit test with the
  floor from `%resource`, not by this run (R2-1). Differences from a run with no limit are listed and measured
  (the plain-limit functions already differ there).
- **Growth errors:** an expression errors when its count passes
  `max(limit, nodes)`. Pinned on a real Bundle: `Bundle.entry.select(%resource)
  .entry` over Bundle-valuesets (1,261 entries, so 1,590,121 items, far above
  its node count under the rule of item 1, which the test computes) errors, and
  chained `descendants()` errors once it passes the node count.
- `make check` green; `corpusdiff` against main shows no differences;
  `make bench-corpus` before and after within noise.

### Tests (step 5, written before the code)

- **Unit, per site** (`funcs`, `eval`): limit 2 over a three-item input,
  at `limit+1` and `floor+1`, with the floor from the root, from `%resource`
  as a variable, and from a root built with `NewContextForRoot`. Expected
  values come from the rule, not from running the code.
- **Boundary:** exactly `max(limit, floor)` items answers; one more errors.
  Limit 0 never errors.
- **Growth cases:** chained `descendants()` (1 to 4), `x.combine(x)` doubled
  repeatedly through `defineVariable`, `id.toChars().combine('x')` over a
  `Basic` with a ten-character id at limit 2 (answers 11 items), `select(%resource)` then navigation, `split('')` and
  `toChars()` over a long string, `|` of two large navigations.
- **Corpus** (`corpusdiff`, own test, run without `-short`): the run of the
  exit criterion. Scope: the official resources over 10,000 nodes and the
  resources nested in them (Bundle entries and `contained`, each with
  `%resource` set to itself and `%rootResource` to the container, as
  go-validator does). Elements are walked with the version's model (choice
  types and `contentReference` resolved through it); the model is on. Every
  answer at the default limit equals main's; differences from no limit are
  listed. Its time, including the floor scans per element (R3-6), is measured
  before adoption.
- **No-change check:** the five functions that check today answer and error
  exactly as before (rows from `probe030/limit.txt` pinned).
- **Memory:** a benchmark of the n² navigation that asserts the error and
  reports allocations, so a check placed after building shows up.

No reference engine has this option; fhirpath.js and Java are not compared.
The specification does not govern it, so no ADR.

### Mutations (step 7)

Remove the check at each site; use `limit` in place of `max(limit, floor)`;
bytes in place of nodes; floor from the root only (killed by the unit test
with the floor from `%resource`); `defineVariable` counted in the floor;
cache kept across evaluations (killed by evaluating, calling `SetVariable`
with a larger `%resource`, and evaluating again); `combine()` without the
bytes branch (killed by `id.toChars().combine('x')`); check after building (killed by a unit
test with `testing.AllocsPerRun` or a byte ceiling, not by a benchmark);
off by one (`>=`). Each must fail a test. "Remove the check" survives the
corpus by construction; unit tests kill it.

### Dependencies

None.

## 6. Adversarial round 1 (2026-12-03)

Reviewer: an independent Opus agent, by the user's decision (Codex has no
quota until 2026-12-04). It received the plan, the charter and paths only.

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| F1 | high | A byte floor lets real inputs grow quadratically: Bundle-valuesets (10.3 MB, 1,261 entries) builds 1.59 M items without error; the 2,000-entry probe used 16-byte entries | **Accepted, verified** (`review030/ratio.py`: 22.5 to 97 bytes per node). Floor is the node count for node sites, bytes only for `split()`/`toChars()`; exit criterion pinned on Bundle-valuesets |
| F2 | high | `navigateMember` cannot return an error; public `Member` and `extension(url)` sit on it | **Accepted.** `MemberChecked`; `Member` unchanged |
| F3 | med. | The indexer is no navigation site (`applyIndex` yields at most one item) | **Accepted, verified** (`plan.go:488-506`) |
| F4 | med. | Cache per context unspecified; contexts are copied by value; `SetVariable` after caching; `defineVariable` could inflate the floor | **Accepted.** Shared pointer, cleared by `SetVariable`; `defineVariable` excluded |
| F5 | med. | `resolve()`/`elementDefinition()` items are outside the floor: false errors | **Accepted as a known limit**, tested and documented; the floor does not follow resolution |
| F6 | med. | Checking `\|` on `len(left)+len(right)` errs on `a \| a`; union never amplifies | **Accepted.** `\|` and `union()` dropped from the sites |
| F7 | med. | No corpus test evaluates invariants in go-validator's shape; several mutants survive the planned oracles | **Accepted.** go-validator-shaped corpus test; unit tests for the rest |
| F8 | med. | "Identical to no limit" conflicts with the kept plain limit | **Accepted.** Compare against main; list no-limit differences |
| F9 | med. | Probe evidence missing | **Rejected:** `probe030/limit.txt`, `grow.txt` and `m/corpus.txt` exist. Its rows are pinned as tests anyway |
| F10 | low | Docs overstate the existing checks; `Evaluate` sets no limit; negative limit | **Accepted, verified** (`expression.go:22`; `maxSize > 0`) |
| F11 | low | Bytes vs runes; strings built in an expression and time are unbounded | **Accepted.** Bytes; documented |
| F12 | low | No hot-path performance criterion | **Accepted.** `bench-corpus` in the exit criterion |

## 7. Adversarial round 2 (2026-12-03)

Same kind of reviewer (Opus, fresh agent). Round 1's accepted findings were
checked as resolved; F9's rejection holds. Measured: chained
`defineVariable(… %x.combine(%x))` gives 393,216 items in 5.9 ms on main.

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| R2-1 | med. | Only R5 `exs-19..21` use `%resource` with a growth function, on tiny examples: the validator-shaped corpus cannot kill "floor from root only"; building it over 22k resources is costly | **Accepted.** Unit test kills the mutant; the validator-shaped run covers only the resources over 10,000 nodes |
| R2-2 | med. | `combine()` errs on `toChars()` output that passed against bytes | **Accepted** (follows from the §5 rule). Threshold includes `len(c)` and `len(other)`; unit test added |
| R2-3 | low | Cache lifetime contradictory; counting method unspecified | **Accepted.** Installed at evaluation start next to `startClock`; raw byte scan |
| R2-4 | low | Node-count rule imprecise (105,655 vs 120,751 vs 128,410) | **Accepted.** Rule stated in §5 item 1; tests compute the figure |
| R2-5 | low | First exit criterion uncheckable at the default limit | **Accepted.** Replaced by the per-site unit tests at limit 2 |

## 8. Adversarial round 3 (2026-12-03, last)

Same kind of reviewer. R2-3, R2-4 and R2-5 resolved; R2-1 and R2-2 only in
part. The round left two medium findings, so by the three-round cap it did
not converge; both were resolved in the text and go to the user with the
plan.

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| R3-1 | med. | The R2-2 threshold still errs when both operands are non-empty (`id.toChars().combine('x')`: 11 > max(2, 2, 10, 1)) | **Accepted** (arithmetic). Bytes branch when an operand alone passes `max(limit, nodes)`; test and mutant added |
| R3-2 | med. | Tests and Mutations still said "every resource, against no limit" and "corpus kills floor-from-root" | **Accepted.** Both rewritten to match the exit criterion |
| R3-3 | low | `Evaluator.Evaluate` (`evaluator.go:702`) also calls `startClock` | **Accepted, verified.** One helper for both; no cache means compute on demand |
| R3-4 | low | Mutant "cache not cleared by `SetVariable`" no longer applies | **Accepted.** Replaced by "cache kept across evaluations" |
| R3-5 | low | Corpus run scope underspecified (nested resources, element walk, model) | **Accepted.** Stated in Tests |
| R3-6 | low | Floor scans may repeat per element on large roots | **Accepted.** Measured in the corpus run before adoption |

## 9. Implementation (2026-12-03)

Written by a Sonnet agent, tests first (they failed on main). `make check`
green. 15 mutants from §5 Mutations killed. Corpus run
(`make corpus-growth BASE=main`): 22 R4, 14 R4B and 17 R5 resources over
10,000 nodes, 4.58 M evaluations walked as go-validator does, answers
identical to main; no answer came from the size limit. `CHANGELOG.md` is
left to release-please, which writes it from the commit.

**Open:** `bench-corpus` `document` is 13% slower than main (262 against
231 ms): 26 evaluations pass the limit on roots up to 2.7 MB, and each
evaluation scans its root again. The other variants and `bench-compare`
(navigation, descendants, where) are within noise.

## 9b. Cache held by the Document (2026-12-04, moved 2026-12-07)

By the user's decision on 2026-12-04 the node count of a root is kept across
evaluations: the raw bytes never change, so a `Document` root is scanned once.
First done as a memo on each `ObjectValue` (`ObjectValue.Count`, an atomic
`int32`); after the code review (C1-5, C1-2) it moved from the object to the
Document. `ObjectValue` is back to 128 bytes (`TestObjectValueFitsItsSizeClass`
restored), and nothing outside can poison the count. `Document` holds an
`eval.RootSizes` (a `sync.Once` and the two counts) and `Document.Context()`
hands it to its contexts (`Context.UseRootSizes`); contexts from `NewContext`
and `NewContextForRoot` keep only the per-evaluation cache. The per-evaluation
floor is still the sum of the root and the `SetVariable` variables, which are
measured each evaluation; `defineVariable` never counts. A Document that
caches what it reads is not shared between goroutines, as before.

## 10. Code review round 1 (2026-12-07)

Reviewer: an independent Opus agent (user's decision), on a copy, with
mutations. Race tests and lint clean; 29 mutants, 7 survived.

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| C1-1 | low | The floor skips `resourceType` values, which navigation yields; `.value` yields a System value besides its element, so `name.given.combine(name.given.value)` errs at limit 2 | **Accepted.** `resourceType` counted; the docs' "distinct nodes never exceed it" softened; the `.value` case pinned as a known error |
| C1-2 | med. | Exported `ObjectValue.Count(func)` keeps the first function's answer: an outside caller poisons the floor | **Accepted** (follows from the code). Removed with C1-5 |
| C1-3 | low | Stale size-class comments in `types/object.go`; duplicate §9 heading | **Accepted** |
| C1-4 | med. | Surviving mutants: check after building in `descendants()`/`combine()`, escape handling in `countNodes`, `_x` bytes, `extension()`/`getExtensionValue()` unchecked | **Accepted.** Tests added; full mutation set rerun |
| C1-5 | low | Hot path slower from the 144-byte `ObjectValue` | **Confirmed** (`bench-compare`, COUNT=8: +2.6% sec/op, +2.5% B/op, p<0.02). The memo moves from the object to the Document |

## 11. Code review round 2 (2026-12-07)

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| C2-1 | med. | `getExtensionValue` unchecked: a `value[x]` written as a JSON array yields one item per element (12 copies of an 8-element array: 96 items, no error) | **Accepted.** Back to `MemberChecked`; case added to `TestExtensionGrowthIsChecked` (12 nodes, limit 2) and the comment fixed |
| C2-2 | med. | Docs example at limit 4 fails in `select()` with the plain limit ("5 exceeds 4"), not the floor | **Accepted.** Limit 5 in the EN and ES examples; the example run gives "25 exceeds 22" |
| C2-3 | low | Survivors M16 (fixed clock skips the floor cache) and M18 (`sync.Once` to a bool) | **Accepted.** Scan-hook test with `SetNow` added. `sync.Once` kept, but the concurrency claims about Document removed (`document.go`, `RootSizes` godoc, the goroutine part of the Document test); `RootSizes` alone is tested under `-race`. M18 is equivalent without `-race` |
| C2-4 | low | Stale comment in `collection_growth_test.go`; Spanish godoc on public `RootSizes`/`UseRootSizes` | **Accepted.** Fixed; godoc in English |
| C2-5 | opt. | `Context` grows from 312 to 328 bytes | **Rejected.** No measurable cost: `bench-compare` COUNT=8, time within noise, B/op +0.01 to +0.56% |

## 12. Code review round 3 (2026-12-07, converged)

Reviewer: an independent Opus agent. The C2 fixes hold (each checked by a
mutant or a probe). No finding of medium or higher severity: the review
converges. 23 mutants on the changed code, 19 killed, 3 equivalent (M9,
M13, M22). `go test -race` passes in `.`, `./eval` and the conformance
Growth tests.

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| C3-1 | low | `ownFloor` forced true survives: an evaluation a caller nests on the same context drops the outer evaluation's floor cache | **Recorded as a known cost.** Only the cost changes (a rescan per check), never an answer; no engine path nests evaluations on one context |
| C3-2 | low | `-race` on `./funcs` runs no tests | **Noted.** `funcs` is exercised through `.` and `./eval` |

## 13. Closing (2026-12-07)

`make check` green on the final tree. Corpus comparison against main
(`make corpus-growth BASE=main`) identical before the round 1 fixes; not
rerun after them, since counting `resourceType` only raises the floor and
that run had no answer from the size limit.

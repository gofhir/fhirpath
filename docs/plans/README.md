# Resume point

- **Active increment:** 038 (017 reviewed after the R6 clarification: `ofType(System.X)` keeps no FHIR
  primitive the model does not type as a System type), branch `oftype-primitive-system-type-r6`.
  Plan drafted 2026-12-24 (prior review, probes, impact measured in a scratch copy):
  `docs/plans/038-oftype-primitive-system-type-r6.md`. Round 1 (Codex): A1-A8 accepted (plan §3). User decided A1 (apply R6, reverse 017) and A4 (`fix:` with migration notes), plan §4. Round 2: B1-B5 accepted (plan §3b). Round 3 did not converge: C1-C3 (medium), fixes proposed in plan §3c. Plan approved 2026-12-24 with C1-C3 applied. Implemented (Sonnet): engine change, 16 tests rewritten, new tests T1-T4, battery 620/620 as the rules say, mutations M1-M13 killed (plan §5), `make check` green. Implementation verified by the orchestrator (`make check` green, an M2-style mutant killed). Code review round 1 (Codex): findings 1-7 fixed (plan §5, "Code review round 1"), mutations 16/16 killed, exhaustive corpus run passed, `make check` green; verified by the orchestrator (`make check` green, valueless-guard mutant killed by `TestOfTypeSystemTypeAValuelessTypedObjectIsDropped`). Code review round 2 (Codex): did not converge, one medium (corpus walker skips metadata-only primitives) and three low; all accepted. Fixed (plan §5, "Code review round 2"), mutations 18/18 killed. Round-2 fixes verified by the orchestrator (`make check` green; a keep-valueless mutant fails the corpus valueless floors). Code review round 3 (Codex): did not converge. Open: one medium (exhaustive corpus mode compares the aggregate `count["valueless"]` with a `sampled["valueless"]` counter never incremented, so `FHIRPATH_CORPUS_EXHAUSTIVE=1` always fails; confirmed by reading corpusdiff/oftype_primitive_system_type_test.go:161 and :217) and two low (plan §5 table and JAVA-17 still say `Patient.id` for the three R4 rows and "unqualified" for all 206; English comments in expected.py lines 14, 32, 49, 52). User decided 2026-12-25: fix without a fourth round. Round-3 fixes applied and verified by the orchestrator (`make check` green; a mutant making `exhaustiveGaps` return nil fails `TestExhaustiveGaps`). **Next: user approval for commit/PR/merge (`fix:` with migration notes).**
  Follow-ups recorded: the CONFORMANCE.md rule-1 rewrite (own increment); FHIR-53950 (calendar-units
  system in the Quantity mapping, own increment). Pending the user's decision: the HL7 observation
  (031 §11), #248, #249.
- **Merged:** 037 (FP-35, `ofType(System.Quantity)` keeps no FHIR item, FHIR-53948) merged 2026-12-24
  as 83b12b4 (PR #288). Plan: `docs/plans/037-oftype-system-quantity.md` (plan: three rounds, the third
  closed by the user's decision; code review converged in round 3).
- **Merged:** 036 (FP-16, FHIR and System Quantities kept apart in is() and
  as()) merged 2026-12-24 as e472eba (PR #287). Plan:
  `docs/plans/036-quantity-system-type.md` (plan: three adversarial rounds,
  the third closed by the user's decision; code review converged in round 3).
- **Merged:** 035 (FP-18, the hand-written abstract resource types tied to the
  specification) merged 2026-12-23 as 041d70c (PR #286). Plan:
  `docs/plans/035-abstract-resource-types-from-spec.md` (code review: three
  Codex rounds, the third closed by the user's decision).
- **Merged:** 034 (FP-24, FP-25, nested Quantity equivalence without a model)
  merged 2026-12-20 as 69a106b (PR #285). Plan:
  `docs/plans/034-modelless-nested-quantity-equivalence.md` (code review: three
  Codex rounds, the third closed by the user's decision).
- **Merged:** 033 (FP-29, the Quantity types tied to the specification)
  merged 2026-12-18 as dd8f7a4 (PR #284). Plan:
  `docs/plans/033-quantity-types-from-spec.md`.
- **Merged:** 032 (FP-30 pinned, fixed by 028) merged 2026-12-10 as 494d271
  (PR #282). Plan: `docs/plans/032-number-quantity-symmetry.md`.
- **Merged:** 031 (FP-33, quantities across a non-rational UCUM unit left
  undecided) merged 2026-12-10 as 8c3bda7 (PR #281); record in
  `docs/plans/031-log-unit-comparison.md` §8-§10.
- **Merged:** 030 (#242, collection growth bounded beyond the input) merged
  2026-12-07 as f785427 (PR #279), after #280 (0e02aad) repinned the FHIR
  R4, R4B and R5 FHIRPath pages, which hl7.org republished with identical
  text. Plan and evidence: `docs/plans/030-collection-size-limit.md`
  (adversarial and code review by an Opus reviewer, user's decision; code
  review converged in round 3).
- **Merged:** 029 (FP-34, no engine change) merged 2026-12-02 as 12380da
  (PR #278). Plan: `docs/plans/029-ucum-year-variants.md`.
- **Merged:** 028 (FP-31, FP-32, FP-21, exact quantity equality and the key)
  merged 2026-12-02 as 38a17bf (PR #277). Plan and evidence:
  `docs/plans/028-quantity-equality-key.md`. R3-1 is a known loss (UC-1,
  gofhir/ucum#120). Other candidates: FP-33, FP-29, FP-30, issues #249, #248,
  #242, FP-6.
- **Merged:** 027 (FP-28, `in`, `contains`, `distinct()` and `|` decide as
  `=` does) merged 2026-11-30 as fa22f03 (PR #275). Plan and evidence:
  `docs/plans/027-quantity-membership.md` (code review converged in round 6).
- **Merged:** 026 (FP-27, a FHIR Quantity without a unit reads as '1') merged
  2026-11-17 as 3d77dbd (PR #274). Plan and evidence:
  `docs/plans/026-unitless-fhir-quantity.md`.
- **Merged:** 025 (#263, `~` types a complex value's children as navigation
  does) merged 2026-11-17 as 2905311 (PR #272). Plan and evidence:
  `docs/plans/025-typed-complex-equivalence.md`. The backbone "2020"
  divergence (dateTime against string, false here, true in both references)
  shipped as recorded in CONFORMANCE.md; the user has not ruled on it
  separately.
- **Previous:** 023 (#265, `=` between objects answers the same
  in both directions) merged 2026-11-07 as 81a4b67 (PR #269). Plan and evidence:
  `docs/plans/023-object-equality-symmetry.md`.
- **Merged:** 024 (`=` is transitive, plan
  `docs/plans/024-object-equality-transitivity.md`) merged 2026-11-15 as PR
  #271. Open issues: #249, #248, #242. MOD-1 is reported as
  gofhir/models#90. FP-16, FP-19, FP-20, FP-21, FP-23, FP-24, FP-25, FP-26 and JP-3 are open;
  FP-22 closed with 023.
  go-cql resumes its plan 019 on v1.16.7 once its 023 closes.
- **Pending user decisions:** None for 016. From 010, still open outside this repo: searchindex SI-3, go-cql
  CQL-1 (docs/upstream-findings.md, unpublished).

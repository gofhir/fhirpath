# Resume point

- **Active increment:** 034 (FP-24, FP-25: a nested FHIR Quantity is
  equivalent the same way in every position and order, without a model),
  branch `fp24-fp25-modelless-quantity-equivalence`. Step 1 and plan done:
  `docs/plans/034-modelless-nested-quantity-equivalence.md`. FP-26 found fixed
  by 031. Plan approved 2026-12-18 (abbreviated process). Implemented (Sonnet):
  tests failed before the fix, M1-M4 killed, `make check` green (plan §3).
  Code review round 1 (Codex): H1 escaped-key
  regression accepted, H2 greedy pairing and H3 Cel/K tie rejected as documented
  limits, H4 test gaps accepted. Round-1 fixes applied (M1-M8 killed, `make check`
  green). Round 2 (Codex): three mediums accepted (escaped
  `"value"` key in Quantity recognition, oracle precision, cross-unit
  mutants) plus three lows. Round-2 fixes applied (M8 claimed equivalent).
  Round 3 (Codex) did not converge: three mediums
  (backslash prefilter cost, M8 distinguishable via 0 g vs 1e-1001 g, escaped
  `unit` cross-unit row missing). The user decided 2026-12-19: apply the three
  fixes, verified by me, no fourth round. Applied and verified 2026-12-19: M1-M12 killed
  (M8, M12 re-run independently), benchmark 156 allocs/op as before the
  backslash prefilter, `make check` green. Commit, PR and merge approved 2026-12-20. Pending the user's
  decision: the HL7 observation (031 §11), #248, #249.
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

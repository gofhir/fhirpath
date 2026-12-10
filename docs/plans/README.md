# Resume point

- **Active increment:** 031 (FP-33, comparison through logarithmic and
  trigonometric UCUM units). Branch `fp33-log-units`. Step 1, prior review,
  started 2026-12-07: three-engine battery over `[pH]`, `B`, `dB`, `Np`,
  `B[W]`, `[p'diop]`, `%[slope]` (scratchpad `fp33/`). Step 1 done: `docs/plans/031-log-unit-comparison.md`;
  JAVA-21 and JS-13 logged. D1 = C (user). Step 2 plan written (§3). Codex round 1: 4 high
  findings remove C's numeric basis (plan §4). D2 = no comparison across a
  non-linear unit (user); plan revised (§5). Codex round 2: 6 findings, all accepted
  (plan §6). Codex round 3: 5 findings, resolved in
  the text (§7); cap reached. Plan approved by the user 2026-12-10.
  Steps 5-7 done (plan §8): tests first, implementation, battery, 14 mutations
  (11 killed, 3 equivalent), `make check` green. Code review round 1 (plan §9): R1, R2
  confirmed and fixed. Round 2: R3, R4 confirmed and
  fixed. Round 3 converged (no
  medium finding). Step 9 closed (plan §10). **Next: user's approval to commit
  and open the PR.**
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

# Resume point

- **Active increment:** 030 (#242, where `WithMaxCollectionSize` applies).
  Step 1, prior review, done 2026-12-02: `docs/plans/030-collection-size-limit.md`.
  D1 = B (user, 2026-12-02). Measured that B as listed breaks `ele-1`,
  `csd-1` and `que-2` on official resources and leaves an n² navigation
  hole; the user chose B′ (floor = input size, plan §4). Step 2 plan written
  (§5). Step 3: round 1 by an Opus reviewer (user, 2026-12-03), 12 findings,
  11 accepted (§6). Round 2: 5 findings (2 medium), all accepted (§7). Round 3: 6 findings (2 medium, resolved in the text; §8); cap reached. User approved the plan 2026-12-03. Steps 5-7 done 2026-12-03 (Sonnet): make check green, 15 mutants killed, corpus over the >10,000-node official resources identical to main (`make corpus-growth BASE=main`). bench-corpus `document` 13% slower (node scan, 26 evaluations past the limit). Node count cached on the object (user, 2026-12-04): `document` +0.5% against main. `make check` green 2026-12-07. Code review round 1: 5 findings, all accepted (plan §10); fixes running (Sonnet). Round 2: 5 findings (2 medium: getExtensionValue unchecked, docs example), fixes running (plan §11). Round 3 converged 2026-12-07 (plan §12-§13). **Next: the user decides commit, PR and merge.**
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

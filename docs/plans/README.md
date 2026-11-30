# Resume point

- **Active increment:** 027 (FP-28, set operations decide as `=` does), plan
  `docs/plans/027-quantity-membership.md`, branch `fix/quantity-membership`.
  Step 1 done (two batteries in the scratchpad `fp28/`). Step 2: plan written;
  the user chose D1 A (overflow stays a duplicate) and D2 A (Money
  follows `=`), 2026-11-17. Step 3: round 1 done (A1–A10; 8 accepted, A2 restated, A5 logged as FP-30), plan revised; round 2 done (B1–B3 accepted, plan restated, §4b). Round 3 could not run: Codex usage limit until 2026-11-19 14:10. The user approved the plan without round 3, 2026-11-17. Step 5 done (plan §5). Step 6 done (plan §6, Money key added after benchmarks). Step 7 done: battery classified, mutations caught, corpusdiff 0, make check green (plan §7). Step 8 (code review): round 1 done, 2026-11-19 (R1a–R1d confirmed and accepted, plan §8); fixes done (two passes, plan §8); full mutations rerun (`mut/mutate027c.py` + older sets, `mut/history027r2*.txt`; S2, S3, K12b hardened, H10 equivalent); make check green; round 2 (Opus) done: R2a–R2d confirmed (R2b medium: the index re-reads Quantities per probe), fixed (plan §8 Round 2). Mutations before round 3: `mutate027c.py` (38) and 027b K16, 026sub all caught but the known equivalents; the run stopped with the session and 026, 022, 023, 024 were rerun on 2026-11-29 (`mut/history027r3*.txt`). K6 re-anchored as K6b, caught; make check green (2026-11-29). Round 3 (Opus) done 2026-11-29: not converged, R3a medium (Money set operations ×1.65 vs main) and R3b low (malformed JSON, unmatched `]`), both confirmed (plan §8). The user chose to fix R3a/R3b and open a fourth round (2026-11-29): fixed (plan §8 "Round 3 fixes": Money ×1.07/×1.09 vs main), full mutations caught but equivalents, make check green. Round 4 (Opus) done: F1 (non-object probes slower) fixed; F2 medium open (objects with a nested "value": Patients/Identifiers ×1.13–1.58 vs main with the same answer). The user chose the per-object cache: done (plan §8 "F2 fix": three spare bits of `role`, written only by a private or caching object; warm ×1.01 vs main, cold unchanged, the cost of the first read), mutations `mut/mutate027h.py` caught but H6 (equivalent), make check green. The user opened a fifth round (2026-11-30): full mutations rerun before it (`mut/history027r5.txt`, 213 caught, survivors the known equivalents plus H6), Round 5 done, not converged (plan §8 Round 5): G1 high (data race: the cache bits in `role`, which other goroutines read through Location/Parent) and G2 medium (end to end ×1.13–1.15 on 20 resources, the first read). G1 fixed (plan §8 "G1 fix": bits moved to `kept`, owner-only; race regression test; `mut/mutate027i.py` caught but I-H6; make check green). G2 reduced (plan §8 "G2: a cheaper first read": SWAR string end, first stage searched from the v; e2e ×0.98–1.09 vs main; make check green). Full mutations done (`mut/history027r6.txt`, 223 caught, J4 equivalent). Round 6 (2026-11-30) converged: no medium or higher; lows fixed (comments, `TestEachKeyIndexesOnTheThirdListing`) and the Quantity end-to-end cost recorded in FP-31. Step 9 done (plan §9: make check green, corpusdiff 0 differences). The user asked to commit, open the PR and merge (2026-11-30). Next increment candidate (user agreed): FP-31, index key for quantities from the UCUM canonical form. Round 1 ran with an independent Opus reviewer at the user's request (Codex out of usage until 14:10); mutations of §7 rerun before it (scratchpad `mut/history027r1*.txt`). Uncommitted. Other candidates: FP-29, issues #249, #248, #242, FP-6.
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

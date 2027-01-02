# Resume point

- **Active increment, apart from those below:** 053 (#319: the unit of `*` and `/` between
  quantities, after FHIR-58137; needs gofhir/ucum v4.7.0 and Go 1.26), in two steps and two pull
  requests, for one release: `chore/ucum-4.7` (the library) and `fix/quantity-units` (the rule, on
  top). Plan: `docs/plans/053-quantity-product-units.md`, approved by the user. Plan and code
  review: three rounds each, each third closed by the user. FP-52 to FP-55 recorded.
- **Active increments, in parallel by the user's decision, a worktree each:** 052 (#320,
  `expression-calls`) merges with the PR that carries this line. Approved by the user
  2027-01-02, to implement: 055 (#322, `valueless-type-operations`, option A2), 056 (#301,
  `checked-json-entry`, `ParseDocument`), 057 (#300, `corpus-growth-verdict`, the small script), and
  054 (#283, `primitive-element-path`), after #326 is fixed. Each plan is in its own branch.
  053 is the quantity units (#319), by another session. Agents run only the affected tests
  (`polite.sh light`); the main session runs `make check` and mutations, a branch at a time
  (`polite.sh heavy`), and is the only one to edit CONFORMANCE.md, upstream-findings.md and this file.
  #299 waits for a quiet machine; #302 to #309 wait for it and #300. #249 rests on unpublished text:
  the user decides.
  Issues to propose: `checkModifiers()` splits at commas before R5 too; a delimited identifier with a
  dot in it is read as a qualified name; a type name in an unknown namespace raises no error; whether
  `where()` should take an input that navigation accepted. Until 057, "0 differences" of `corpusdiff`
  means equal text, not equal types or items: compare 016 to 018 again with the new tool.
  Follow-ups recorded: the CONFORMANCE.md rule-1 rewrite (own increment); FHIR-53950 (calendar-units
  system in the Quantity mapping, own increment). Pending the user's decision: the HL7 observation
  (031 §11), #249; the error R4 asks of `memberOf()` of a string and a value set of several
  code systems (051). CONFORMANCE.md has nine sections twice: to be fixed apart.
- **Merged:** 051 (#294, `memberOf()` tells the service what its input is) 2027-01-02 (PR #327).
- **Merged:** #323 (plan 050, `htmlChecks()` of a string, #248) and #324 (bounds on the nesting and
  depth of an expression) 2027-01-02; v1.17.1.
- **Merged:** #318 (plan 049, comparing objects by their elements; numbers past int64) 2026-12-31 as
  edd977c, and #316 (plan 048, exact quantity products) 2026-12-31, by another session; v1.17.0.
- **Merged:** 047 (FP-19: DateTimes of mixed precision compare at the coarser one's offset) merged
  2026-12-30 (PR #313). Plan: `docs/plans/047-mixed-precision-offsets.md`.
- **Merged:** 046 (FP-51: a unit worth zero, a known loss that waits for gofhir/ucum, UC-2) merged
  2026-12-27 as faf0e25 (PR #312). Plan: `docs/plans/046-zero-unit.md` (tests and records only).
- **Merged:** 045 (FP-48, FP-49: `~` pairs the items of collections whatever their order; repeated
  Quantities compare as single ones) merged 2026-12-27 as f24090b (PR #311). Plan:
  `docs/plans/045-collection-equivalence-matching.md` (plan and code review: three rounds each, each
  third closed by the user). FP-50, FP-51 recorded.
- **Merged:** 044 (FP-47: `~` between quantities whose units do not convert, decided: kept false)
  merged 2026-12-27 as 97fe924 (PR #297). Plan:
  `docs/plans/044-incommensurable-quantity-equivalence.md` (tests and records only).
- **Merged:** 043 (FP-45: `~` between quantities compares Decimals once converted to the less
  granular unit, trailing zeros ignored) merged 2026-12-26 as db43c17 (PR #296). Plan:
  `docs/plans/043-quantity-equivalence-precision.md` (plan and code review: three rounds each, each
  third closed by the user). FP-47, FP-48, JAVA-30 to JAVA-32 recorded.
- **Merged:** 042 (FP-42: calendar and UCUM conversions exact where they end, 34 places when repeating;
  `~` rounds once) merged 2026-12-26 as aacf202 (PR #295). Plan: `docs/plans/042-exact-calendar-conversion.md`
  (plan and code review: three rounds each, each third closed by the user). FP-43 to FP-46 recorded.
- **Merged:** 041 (FP-12, FP-15: computed decimals render their scale; exact quotients) merged 2026-12-26
  as 34f4212 (PR #293). Plan: `docs/plans/041-computed-decimal-places.md` (plan and code review: three
  rounds each, each third closed by the user). FP-39 to FP-42 recorded.
- **Merged:** 040 (FP-11, a negated decimal zero writes no sign; a written one keeps it) merged
  2026-12-25 as 68e419a (PR #292). Plan: `docs/plans/040-negative-zero-tostring.md` (plan and code
  review: three rounds each, the third closed by the user's decision). FP-38 recorded.
- **Merged:** 039 (FP-14, `toString()` of a decimal read with an exponent writes the plain form;
  out of range keeps the text, plan 010) merged 2026-12-25 as 191b571 (PR #291). Plan:
  `docs/plans/039-decimal-tostring-exponent.md` (plan and code review: three rounds each, the third
  closed by the user's decision). Follow-ups recorded: FP-36, FP-37.
- **Merged:** 038 (`ofType(System.X)` keeps no FHIR primitive, R6 reading of FHIR-53948; reverses 017)
  merged 2026-12-25 as c09cad9 (PR #290). Plan: `docs/plans/038-oftype-primitive-system-type-r6.md`
  (plan: three rounds plus the user's approval; code review: round 3 did not converge on one test-only
  defect, fixed by the user's decision without a fourth round).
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

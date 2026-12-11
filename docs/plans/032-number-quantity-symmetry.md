# 032 — Close FP-30: `=` between a number and a quantity of tiny scale

## 1. Prior review (2026-12-10)

**The finding.** FP-30 (plan 027, adversarial round 1, A5): over
`{"value":0,"code":"10*35"}`, `q = 1` was true and `1 = q` false, because
converting 1 into `10*35` rounded `1e-35` to zero at 34 places.

**Measured.** The asymmetry is gone since 028 (FP-31, `38a17bf`), which made
`=` and the order decide on exact rational values; the same change closed
FP-21. Probe (scratchpad `fp30probe.go`) on the commit before 028 and on 028:

| Expression | a9cbfa7 (before 028) | 38a17bf (028) |
|---|---|---|
| `Observation.value = 1` | true | false |
| `1 = Observation.value` | false | false |
| `(0 '10*35') = 1` | true | false |
| `1 = (0 '10*35')` | false | false |
| `(1 \| (0 '10*35')).count()` | 1 | 2 |

A sweep on main (8c3bda7, scratchpad `fp30-sweep.go`): 16 units (`1`, `%`,
`[ppm]`, `[ppb]`, `[pptr]`, `[ppth]`, `10*±3`, `10*±12`, `10*±35`,
`10*±300`, `/10*35`, `10*35/10*35`) × 7 values × 8 numbers × a FHIR Quantity
and a literal × `=`, `!=`, `~`, `<`/`>`, `<=`/`>=` against the swapped
expression: 8,960 pairs, 0 asymmetric.

**Specification.** FHIRPath 3.0.0 Quantity Equality: an Integer or Decimal
against a quantity is compared as a quantity of unit `'1'`; the conversion
in FHIRPath 2.0.0 "using the most granular unit of either input", in 3.0.0
"Any commensurable target unit may be chosen"; with exact values both give
`0 '10*35' = 1` false in both orders.

**What still describes the old behaviour.**
- `docs/upstream-findings.md` FP-30: open.
- `CONFORMANCE.md` ("Where `=` is not symmetric, the operations inherit
  it … (FP-30)").
- `conformance/quantity_membership_test.go`
  (`TestMembershipAgreesWithEqualsForEveryPair`) accepts either order of `=`
  where they differ, citing FP-21 and FP-30; both are closed, so the test no
  longer checks that membership follows a symmetric `=`.

## 2. Plan

No production code changes.

1. **Regression test** (conformance, R4, R4B, R5 and no model): a number
   against a quantity of tiny and huge scale (`10*35`, `10*-35`, `10*300`,
   `/10*35`), FHIR Quantity and literal, `=`, `!=`, `~`, `<`, `<=`, `|`,
   `in`, `contains`, in both orders. Expected values from the specification
   (exact comparison in unit `'1'`), not from running the code.
2. **Tighten `TestMembershipAgreesWithEqualsForEveryPair`:** assert
   `y = x` equals `x = y` for every pair, and that the seven membership
   expressions agree with that single answer.
3. **Records:** FP-30 closed by 028 in `docs/upstream-findings.md`;
   CONFORMANCE.md paragraph rewritten; this plan.

**Exit criterion.** The new tests pass on main and fail on `a9cbfa7`'s
comparison (mutation: the rounded `valueIn` comparison restored in
`compareExact`); the tightened membership test passes; `make check` green.

**Process.** No production code: no adversarial plan round is proposed; one
Codex code-review round on the test diff.

## 3. Implementation and validation (2026-12-10)

Plan approved by the user with the abbreviated process. Tests by a Sonnet
subagent; verified here.

- `conformance/number_quantity_symmetry_test.go`: `TestNumberQuantitySymmetry`
  (3,668 cases per mode over R4, R4B, R5 and no model; expected values from
  an exact `math/big` oracle in the test, not from the engine) and
  `TestNumberQuantityHeadlines` (23 hand-written cases). `~` is asserted only
  where the values are equal or at least one unit of the less granular unit
  apart, where no rounding can change the answer; closer pairs
  (`0 '10*35' ~ 1`) are left out.
- `TestMembershipAgreesWithEqualsForEveryPair` requires `=` to be symmetric
  on the whole result (`[false]` and `[]` differ) and the seven membership
  expressions to agree with it.
- **Mutation:** the rounded `valueIn` comparison placed ahead of the exact
  path in `compareExact` (pre-028): both new tests fail in all four modes. The
  membership test does not, as its pairs are all quantity against quantity.

## 4. Code review (Codex, round 1, 2026-12-10)

Converged: no finding of medium or higher severity (Codex could not run Go;
static review).

| Id | Sev. | Finding | Resolution |
|---|---|---|---|
| R1 | low | The symmetry check compared truth values, so `[false]` against `[]` passed | **Accepted:** compared on the raw result |
| R2 | low | "the most granular unit of either input" is not in 3.0.0 Quantity Equality | **Confirmed** against the pinned texts: it is 2.0.0's; 3.0.0 says "Any commensurable target unit may be chosen". The misattribution came from 028 and is fixed in CONFORMANCE.md, `conformance/quantity_exact_test.go`, `types/quantity_exact_test.go` and this plan |

`make check` green after the last change.

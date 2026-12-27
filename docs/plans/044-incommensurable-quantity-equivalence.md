# 044 — `~` between quantities whose units do not convert (FP-47): decided, kept

## Prior review

`1 'cm' ~ 1 's'` answers false here and `!~` true. FP-47 (plan 043) recorded
that 3.0.0 makes it empty. The texts part ways:

- **2.0.0** (normative; "The FHIR Specification uses FHIRPath (release 2)" in
  R4 and R5), Quantity Equivalence: "units of 'cm2' and 'cm' cannot [be
  compared] ... Attempting to operate on quantities with invalid units will
  result in `false`". Its Quantity Equality says empty for the same case, so
  2.0.0 tells the two operators apart on purpose.
- **3.0.0**, Quantity Equivalence, an STU paragraph: "If this process returns
  empty (e.g. because the units are not valid, or not commensurable), then the
  result of the equivalence comparison is empty (`{ }`)."

References, probe `probe044` (16 expressions, R4 and R5, scratchpad): for
`1 'cm' ~ 1 's'`, `1 'cm' ~ 1 'cm2'`, `1 '[pH]' ~ 1 'm'` this engine,
fhirpath.js 5.2.0 and validator 6.10.2 all answer false, and `!~` true; for an
undefined unit (`1 'cm' ~ 1 'xyz'`, `1 year ~ 1 's'`) the validator errors and
fhirpath.js answers false, as this engine does.

gofhir/server (frozen) has no quantity equivalence.

## Decision (the user, 2026-12-26)

Kept. CONFORMANCE.md, "When 2.0.0 and 3.0.0 disagree": rule 1 (both libraries
give the same coherent answer, false) and rule 3 (2.0.0, normative, says
false) agree; rule 2 does not apply, since 2.0.0's false is no plain defect
but a deliberate difference from its `=`. No production code changes.

## Changes

- `conformance/incommensurable_equivalence_test.go`: `~` false, `!~` true and
  neither empty, R4, R4B, R5 and without a model, both orders, for other
  dimensions, another power, undefined units, zero and negative values;
  controls: the same undefined unit compares by value, a collection with an
  incommensurable pair is false. Expected values from 2.0.0's text.
- CONFORMANCE.md: an eighth row in the 2.0.0/3.0.0 table.
- `docs/upstream-findings.md`: FP-47 decided, kept.

The oracle is literal (`[false]`, `[true]`): a mutant that answers empty, as
3.0.0 reads, fails every `~` and `!~` row and every `.empty()` row.

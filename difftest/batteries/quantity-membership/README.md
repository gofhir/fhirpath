# Set operations over FHIR Quantities and Money (plan 027, FP-28)

`in`, `contains`, `|`, `union()`, `distinct()`, `isDistinct()`,
`intersect()`, `exclude()`, `subsetOf()` and `supersetOf()` over pairs of FHIR
Quantities read from a resource, beside `=` and `~` on the same pairs, and
over two Money. 80 cases, each over R4 (4.0.1) and R5 (5.0.0).

Run with `make three-engine BATTERY=batteries/quantity-membership/battery.tsv DIFFTEST_ARGS="-java <validator jar> -jobs 2"`,
or `go run .` in `difftest` with `-battery` given as an absolute path: the HL7
validator does not resolve a relative one, and every Java answer is then an
error. `difftest` has no R4B; the three versions are run in
`conformance/quantity_membership_test.go`.

## Fixtures

- `obs.json`: `referenceRange[0]` two `1 'mg'` with ids `a` and `b`;
  `[1]` `1000 'ug'` and `1.0 'mg'` displayed `milligram`; `[2]` two `1 'mg'`
  with keys in another order; `[3]` `1 'cm'` and `1 's'`.
- `edge.json`: `[0]` two `1e1000 'mg'`; `[1]` UCUM `1 'a'` and `12 'mo'`;
  `[2]` `1 'mg'` with the comparator `<` and without.
- `claim.json`: two Money, `10` USD id `a` and `10.0` USD id `b`.

## Classification

Measured on the 027 branch (fhirpath.js 5.2.0, HL7 validator 6.10.2), R4 and
R5 alike.

- **All three agree (76 rows over the two versions).** Every row of the pairs
  that differ by key order or by dimension under the set operations; the UCUM
  `1 'a'` and `12 'mo'` pair; the overflowing pair under `in` and `|`; the two
  overflowing quantities written in the same place. On main the `a`/`mo` rows
  kept two items where both references keep one.
- **fhirpath.js alone differs (60 rows): JS-12.** fhirpath.js compares FHIR
  Quantities as objects, `=` included, so the id, unit and display pairs are
  unequal and every set operation keeps both; it errs on a comparator. This
  engine answers as Java and as FHIR's mapping of a Quantity to
  System.Quantity says. On main this engine answered `=` as Java and every set
  operation as fhirpath.js (FP-28).
- **This engine alone differs (24 rows).**
  - `subsetOf()` and `supersetOf()` over the id, unit and display pairs (12
    rows): true here, false in both. Java's own `in` and `intersect()` are true
    on the same pairs (JAVA-19); fhirpath.js is JS-12. FHIRPath defines
    subsetOf by membership, and membership by `=`.
  - `1 'cm' = 1 's'` (2 rows): empty here, false in both. Recorded in
    CONFORMANCE.md: quantities of different dimensions are unknown.
  - `1e1000 'mg' = 1e1000 'mg'` (2 rows): empty here, true in both. Recorded
    in CONFORMANCE.md, "The range of a Decimal" (#232); under the set
    operations the two are one item, as in both references (plan 027 D1).
  - The two Money (8 rows): `=`, `in`, `|` and `isDistinct()` take them as one
    here, two in both references. Recorded in CONFORMANCE.md: Money compares
    under `=` by amount and currency, and the set operations follow `=`
    (plan 027 D2).

# Quantity comparison decided exactly (plan 028, FP-32)

This battery runs `=`, `!=`, `<`, `<=`, `>`, `>=`, `in` and `|` over pairs of
quantities that only rounding made equal before 028. They appear as System
Quantity literals and as FHIR Quantities read from a resource. The battery also
covers:

- the Quantity Equality examples, plus affine (`Cel`, `[degF]`, `K`),
  annotated (`mg{total}`), dimensionless (`%`, `{tbl}`, `10*3`),
  negative-zero, calendar and logarithmic (`[pH]`) pairs;
- `distinct()`, `|`, `intersect()` and `exclude()` over the resource's eight
  quantities.

265 expressions, each over R4 (4.0.1) and R5 (5.0.0). `difftest` has no R4B;
`conformance/quantity_exact_test.go` runs the same rows over R4, R4B, R5 and
with no model.

Run with `make three-engine BATTERY=$PWD/difftest/batteries/quantity-exact-equality/battery.tsv DIFFTEST_ARGS="-java build/validator/validator_cli-6.10.2.jar -jobs 2"`.
The path must be absolute, because the HL7 validator does not resolve a
relative one.

## Fixture

`obs.json` has four `referenceRange` entries:

| | `low` | `high` |
|---|---|---|
| `[0]` | `0.0166666666666667 'h'` | `1 'min'` |
| `[1]` | `1 'h'` | `60 'min'` |
| `[2]` | `0.0416666666666666666666666666666667 'd'` | `1 'h'` |
| `[3]` | `37 'Cel'` | `98.6 '[degF]'` |

## Classification

Measured on the 029 tree (fhirpath.js 5.2.0, HL7 validator 6.10.2), 530 cases:
224 agree, 124 Java alone differs, 128 fhirpath.js alone differs, 30 this
engine alone differs, and 24 the three differ. The rows 029 added either agree
or Java alone differs. R4 and R5 answer alike on every row. On the 028 tree
(338 cases): 72 rows agree, and 194 differ in at least one
engine.

- **`=`, `!=`, `in` and `|` over the rounding pairs: this engine answers as
  Java.** The 34-place day against an hour, the 16-place hour against a
  minute, `0.0416666667 'd'` against `1 'h'`, and the 37-place number against
  `1 '%'` are unequal in both directions, and `|` keeps both. fhirpath.js
  compares through floats and calls them equal (JS-12's float reading). Before
  028 this engine's answer depended on the direction (FP-32).
- **The order over the rounding pairs: Java contradicts itself (JAVA-20).**
  Over `0.0416666667 'd'` and `1 'h'`, Java answers `<` false, `=` false and
  `<=` true. The same happens for the 34-place day and for
  `0.0166666666666667 'h'` against `1 'min'`. Each of those values is larger
  than its partner (1/24 = 0.041666…, 1/60 h = 60 s, while the
  16-place hour is 60.00000000000012 s). This engine's exact order says so: `>`
  and `>=` are true, and `<` and `<=` are false. fhirpath.js's floats call them
  equal.
- **The 37-place number against `1 '%'`:** Java answers every comparison empty.
  This engine orders it exactly (0.01 < 0.0100…01).
- **Calendar years and months:** Java leaves `1 year = 12 months` and
  `0.0833333333333333 year` against `1 month` empty or in error, since it does
  not compare them. This engine compares them by the specification's calendar
  table, as before 028. The 16-place twelfth of a year is now no month in
  either direction, where it was a month in one direction (FP-21).
- **A UCUM year or month against calendar days: this engine answers as
  fhirpath.js.** Since code review round 1, `1 'a' = 365.25 days` and
  `1 'mo' = 30.4375 days` are empty, and `|` keeps both items, in this engine
  and in fhirpath.js. Before, `=` was already empty here, but `|` merged the
  pair. Java answers `true` and keeps one item. The text says "calendar
  durations and definite quantity durations above seconds are considered
  unequal".
- **The other UCUM years and months convert: all three engines agree (plan
  029, FP-34).** `a_j`, `a_g`, `a_t`, `mo_j`, `mo_g` and `mo_s` against
  calendar days or hours are `=` true, and `|` keeps one item, in this engine,
  fhirpath.js and Java. Against the keywords `year` and `month`, `=` is
  empty in all three (`a_j` and `mo_j` measured); Java answers `<` and `~`
  with an error.
- **Affine units:** Java answers `37 'Cel' = 310.15 'K'` and `37 'Cel' =
  98.6 '[degF]'` empty, and false over the resource. This engine and
  fhirpath.js answer true, as before 028. This explains the `exclude()`,
  `intersect()` and `|` counts over the resource, which treat `98.6 '[degF]'`
  and `37 'Cel'` as one item here.
- **A number against a dimensionless quantity:** Java answers `500 '%' = 5`,
  `1 '{tbl}' = 1` and `1 '10*3' = 1000` false. This engine answers true, as in
  CONFORMANCE.md (an Integer against a quantity: `23 = 23 '1'`), and so does
  fhirpath.js. Unchanged by 028.
- **Logarithmic units: FP-33, unchanged by 028.** Both references answer
  `1 '[pH]' = 0.1 'mol/L'` true, and this engine false.
- **`distinct().count()` over the resource:** Java answers 0, a failure on the
  affine pair.

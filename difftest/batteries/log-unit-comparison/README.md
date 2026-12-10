# Comparison through logarithmic units (plan 031, FP-33)

Two quantities in different units where the UCUM library gives the conversion
no rational form (`ucum.NotRational`: the logarithmic, `tan` and square-root
scales, `[pH]`, `B`, `dB`, `Np`, `B[W]`, `%[slope]`, the homeopathic scales,
`[m/s2/Hz^(1/2)]`) are undecided here, as `1 'cm'` against `1 's'` is: `=`,
`!=` and the order are empty, `~` is false and `!~` true, `|` keeps both
items, `in` is false, `comparable()` is false. The same unit compares by
value, also with one trailing annotation (`[pH]` against `[pH]{x}`).

Every row is evaluated over R4 (4.0.1) and R5 (5.0.0), over `obs.json`, whose
`referenceRange[i].low` are, in order: `[pH]` (code), `mol/L` (code), `[pH]`
(unit only), `mol/L` (unit only), `[pH]` with a system that is not UCUM, a
quantity with neither code nor unit (value 10), `B`, `[pH]` with a comparator,
`[pH]{x}`, 2 `[pH]`, `B{y}` and 2 `B`. `difftest` has no R4B; the three
versions and a model-less run are in `conformance/log_unit_comparison_test.go`.

Run with `make three-engine BATTERY=batteries/log-unit-comparison/battery.tsv DIFFTEST_ARGS="-java <validator jar> -jobs 2"`
(use `-jobs 2`: about 6 GB; more JVMs slow the machine badly). `battery.tsv`
takes about an hour with 2 JVMs.

## Files

- `battery.tsv` (836 rows): the rejected pairs, in both directions, over the
  eight operators `= != < <= > >= ~ !~`, `(x | y).count()`, `in` and
  `comparable()`: thirteen pairs of literals, and six pairs of FHIR
  Quantities read from `obs.json` (code, unit, code against unit, a system
  that is not UCUM, no code, a comparator).
- `same-scale.tsv` (308 rows): the same scale written with a trailing
  annotation, which is not rejected, and a same-unit control.
- `controls.tsv` (440 rows): linear (`m`/`cm`), affine (`Cel`, `K`, `[degF]`),
  calendar (`1 year` against `1 'a'`, days, weeks) and the same log unit
  twice. Nothing here changes from main.

## Classification

Measured on the 031 branch (fhirpath.js 5.2.0, HL7 validator 6.10.2), R4 and
R5 alike. In `battery.tsv` this engine answers the table of the plan in every
row (`=`, `!=`, `<`, `<=`, `>`, `>=` empty; `~` false, `!~` true; `|` 2;
`in` false; `comparable()` false). Against the references:

- **All three agree (84 rows).** Difftest does not list them.
- **The two references convert and this engine does not (276 rows, Java =
  fhirpath.js): this documented limitation.** `1 '[pH]' = 0.1 'mol/L'`,
  `1 'B' = 10 'dB'` and `1 'B' = 10 '1'` are true in both, and `1 'B' ~ 10 'dB'`
  too; here `=` is empty and `~` false. Java and fhirpath.js agree on the
  equal-valued pairs; on `1 '[pH]' < 1 'mol/L'` and its reverse they both
  answer false. FHIRPath 3.0.0 allows the empty ("Implementations that do NOT
  support UCUM unit conversion may return empty ({ }) for calculations
  involving quantities with different units") and leaves the order through a
  decreasing conversion (`[pH]`) undefined.
- **fhirpath.js alone differs, this engine = Java (132 rows).** `~` true and
  `|` keeping one item on the `[pH]` pairs, where Java and this engine say
  false and two: JS-13 (it converts the right operand into the left's unit).
  `=`/`!=` on the homeopathic pair `[hp'_X]`/`[hp'_C]`, which are of no common
  dimension, and on the two FHIR Quantities that name a unit only (`[pH]` and
  `mol/L` read from `unit`): fhirpath.js compares the objects, JS-12. The
  FHIR Quantity with a comparator raises "Cannot convert a FHIR.Quantity that
  has a comparator" (JS-12); here the comparator is not read.
- **Java alone differs, this engine = fhirpath.js (132 rows).** `~` true and
  `|` keeping one item on the `[pH]` pairs, and `<`, `<=`, `>`, `>=` answered
  for `[p'diop]` against `%[slope]`, which are of different dimensions and
  empty here and in fhirpath.js: JAVA-21 (logarithmic units compared as if
  linear). Java raises an evaluation error on `<` and `~` over `[hp'_X]` with
  `[hp'_C]` and over two FHIR Quantities named by unit.
- **The three differ (212 rows).** The order operators over the log pairs:
  fhirpath.js converts the right operand into the left's unit (JS-13: both
  `1 '[pH]' > 1 'mol/L'` and `1 'mol/L' > 1 '[pH]'` are true), Java compares as
  if linear (JAVA-21), and this engine is empty. Also the rows over the FHIR
  Quantity with a comparator (JS-12), and the order operators over two
  FHIR Quantities, where fhirpath.js raises a type error.
- **`same-scale.tsv`: 306 rows agree, 2 differ.** Java raises an error on
  `[pH]{x} <= [pH]` over the FHIR Quantities (both versions); this engine and
  fhirpath.js answer true. The annotated scale compares by value in all three.
- **`controls.tsv`: 310 rows agree, 122 differ in Java alone (this engine =
  fhirpath.js), 8 differ in all three.** Java answers `1 'm' >= 100 'cm'`
  false and `100 'cm' > 1 'm'` true, as it does for any pair of linear
  units that convert to an equal value: not a log unit and not new. This
  engine's answers to all 220 expressions of the file are identical on main
  (f785427) and on this branch.

## What stays as it was

`toQuantity()` (`1 '[pH]'.toQuantity('mol/L')` is `0.1 'mol/L'`), arithmetic
in the same unit and the boundaries are unchanged; they are pinned by
`conformance/log_unit_comparison_test.go`. A unit annotated any other way
(`{x}{y}`, brackets inside the braces) or written with redundant
parentheses is a different unit, and a pair with a log scale is undecided.

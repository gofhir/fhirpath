# 028 — An equality key for quantities (FP-31)

Status: step 8 (code review), 2026-12-01. The user approved the plan after two adversarial rounds (step 4, 2026-12-01). The user chose D1 B (§2). Measured with
the scratchpad probe `probe028/` and a three-engine battery (this engine at
a9cbfa7, fhirpath.js 5.2.0, HL7 validator 6.10.2, R4 and R5 alike); the
battery moves to `difftest/batteries/quantity-exact-equality/` in step 7. The
battery ran on a tree that differed from a9cbfa7 only under `docs/` (hence
`-dirty`); the engine code measured is a9cbfa7's.

## 1. Prior review

### The finding

FP-31 (`docs/upstream-findings.md`, plan 027 G2): `EqualityIndex` gives no key
to a quantity. That covers a System `Quantity`, a FHIR Quantity object as `=`
reads it, and one beyond the decimal bound. Every such item is compared with
every other, so `distinct()`, `|`, `in` and `contains` over quantities are
quadratic. Measured at a9cbfa7:

- `BenchmarkDistinctQuantities1K`: 144 ms/op and 4.0 M allocs/op.
- `BenchmarkDistinctQuantities20`: 74 µs/op.

End to end, plan 027 round 6 measured ×1.15–1.26 against the pre-027 engine.

### What the specification says

FHIRPath 3.0.0 (2.0.0 agrees), as quoted in `conformance/testdata/spec-cases`:

- `distinct()`, `|`, `in` and `contains` decide with `=`. Plan 027 §1 quotes
  the text, and 027 made `EqualityIndex` answer exactly where
  `stored.Equal(value)` holds.
- Quantity Equality: "the dimensions of each quantity must be the same, but
  not necessarily the unit … The comparison will be made using the most
  granular unit of either input." Also: "Once the units are the same, the
  values can be compared using simple decimal comparison, ignoring trailing
  zeroes".
- "calendar durations and definite quantity durations above seconds are
  considered unequal": `1 year = 1 'a'` is false or empty, while `1 week =
  1 'wk'` and `1 second = 1 's'` are true.

The specification says nothing about the index; it is an implementation choice.
Its only constraint is the 027 rule: a key may be coarser than `=` (that costs
only time) but never finer (that loses an item).

### How `=` decides two quantities today (measured)

`Quantity.Equal` (`types/quantity.go`) converts the right operand into the
left operand's unit through `internal/ucum`. Exact `big.Rat` arithmetic from
`gofhir/ucum` v4.3.0 does the conversion. The result is then rounded to 34
decimal places (`fromRat`, `exactDigits`) and compared as a decimal.

| Pair | `a = b` | `b = a` |
|---|---|---|
| `1 'g'`, `1000 'mg'` | true | true |
| `500 '%'`, `5` | true | true |
| `37 'Cel'`, `310.15 'K'` | true | true |
| `1 year`, `365 days` | true | true |
| `365 days`, `365 'd'` | true | true |
| `1 year`, `365 'd'` | false | false |
| `1 'h'`, `0.0416666666666666666666666666666667 'd'` | **false** | **true** |
| `1 '%'`, `0.0100000000000000000000000000000000001` | true | true (API); false as the expression `0.0100…001 = 1 '%'` |

What follows from the table:

- **Not transitive.** Equality across the calendar boundary does not chain
  (rows 4–6), as the specification intends. A key therefore has to put `1 year`,
  `365 days` and `365 'd'` in one bucket: the bucket is the class's closure,
  not each item's own class.
- **Rounding makes equality depend on direction.** In row 7, the
  34-place rounding of 1/24 makes `0.041…67 'd' = 1 'h'` true in one direction
  only. Their exact canonical values differ: 3600 s against 3600 s plus
  2.88×10⁻³⁰ s. So a key built from the exact canonical value would separate an
  item that `=` keeps.
- **Rounding across many places.** Row 8: a number with 37 places equals
  `1 '%'`, again only by rounding. As an expression the reverse is false
  (battery), so this row also depends on direction.

The specification's rule, "the most granular unit of either input", would give
false in both directions for row 7: `0.041…67 'd'` in hours is exactly
1.0000…008. This engine converts into the left operand's unit instead. That is
a separate finding, recorded as FP-32 below.

fhirpath.js 5.2.0 decides with floats: rows 7 and 8 are true in both
directions, and so is `1 'h' = 0.0416666667 'd'`. It cannot arbitrate digits
beyond float precision. The Java engine (HL7 validator 6.10.2) decides
exactly: false in both directions for every pair that 34- or 16-place rounding
makes equal here. The calendar path rounds at 16 places (`convertCalendar`,
`DivisionPlaces`), so the direction dependence also reaches realistic values:

| Expression | here | fhirpath.js | Java |
|---|---|---|---|
| `0.0166666666666667 hours = 1 minute` | true | true | false |
| `1 minute = 0.0166666666666667 hours` | false | true | false |
| `0.0166666666666667 hours <= 1 minute` | true | true | false |
| `1 minute < 0.0166666666666667 hours` | true | false | true |
| `0.041…67 'd' = 1 'h'` | true | true | false |
| `1 'h' = 0.041…67 'd'` | false | true | false |
| `1 '%' = 0.0100…001` (37 places) | true | true | false |
| `0.0100…001 = 1 '%'` | false | true | false |
| `(1 'h' \| 0.041…67 'd').count()` | 2 | 1 | 2 |
| `(0.041…67 'd' \| 1 'h').count()` | 1 | 1 | 2 |
| `1 month = 0.0833333333333333 year` | false | true | empty |
| `0.0833333333333333 year = 1 month` | true | true | empty |

The two references disagree (floats against exact arithmetic). The
specification's rule, conversion to "the most granular unit of either input"
and then "simple decimal comparison", gives Java's answer wherever the
conversion is exact, and never gives a direction-dependent answer. Exact
comparison follows Java and the text. The calendar year and month rows are
empty in Java because it does not compare calendar years with months at all;
this engine compares them as the specification's calendar table says (plan 026
and earlier), and that is out of scope here.

### `gofhir/server` (principle 9)

`go-fhir-server` imports this library at v1.14.0. There, `Collection.Distinct`
is `result.Contains(item)` over every item kept so far: quadratic for every
type.

- **Discard:** it has no key at all.

### Other implementations

fhirpath.js 5.2.0 (`src/filtering.js` `distinctFn`, `src/hash-object.js`).
Above `maxCollSizeForDeepEqual` items, with no primitives among them, it hashes
every item and does not compare at all. The hash of a quantity is:

- `magnitude × value` in floating point, under the UCUM property (dimension)
  name;
- for calendar years and months, a `_yearMonthConversionFactor`.

What to keep, change and drop:

- **Take:** the idea of keying a quantity by its canonical magnitude and
  dimension, and of giving the calendar years and months their own scale.
- **Improve:**
  - The key is exact, from `CanonicalRat` in `gofhir/ucum` v4.3.0 (already a
    dependency, so nothing new is added), not a float.
  - The key only groups items; `stored.Equal(value)` still decides (027).
  - Items the key cannot place exactly stay unkeyed, compared with everything.
- **Discard:** the hash as the decision. Its float rounding makes `distinct()`
  disagree with fhirpath.js's own `=` (deepEqual) on collections above the
  threshold.

### What a key can rest on (measured and derived)

- **Linear units** (`gofhir/ucum` `ConversionFactor`): the key is the exact
  canonical rational together with the canonical unit. Where two equal values
  convert exactly, their canonical rationals are identical.
- **Calendar keywords:** the specification's calendar table gives `1 year` =
  365 days and `1 month` = 30 days. In seconds, the key matches what `days` and
  `'d'` convert to, so row 4 and row 5 share a bucket. `1 'a'` is 365.25 days,
  a different key, and that is correct: `1 year = 1 'a'` is false.
- **Affine units** (`Cel`, `[degF]`): `CanonicalRat` maps them to K exactly
  (row 3).
- **Logarithmic units** (`ErrNotRational`): stay unkeyed.
- **Dimensionless quantities** equal numbers (`500 '%' = 5`). A
  dimensionless quantity whose canonical value is a terminating decimal takes
  the number's decimal key.
- **Rounding:** rows 7 and 8 show `=` holding while the exact canonical values
  differ. Under the current `=`, a key is safe only with a bound. A keyed
  quantity's canonical value must have few enough places, and its unit a small
  enough factor, that 34-place rounding cannot produce a false equality. The
  same applies to numbers with many places. Section 2 gives the bound, or the
  alternative of exact equality.

## 2. Decisions for the user

**D1. Where `=` rounds while converting (FP-32).** Chosen: **B** (2026-12-01).

- **A.** Keep `=` as it is. The key carries a proven bound on places and
  factor; quantities or numbers beyond the bound stay unkeyed. The key stays
  correct, and `1 'h'` against `0.041…67 'd'` keeps answering differently in
  each direction.
- **B.** First make `=` between quantities compare the exact rationals that
  conversion already computes, with no rounding. Equality between quantities
  becomes symmetric, and the key is simply the exact canonical value, with no
  bound. Answers change only where today's answer depends on 34-place rounding:
  row 7 becomes false in both directions, as the specification's "most
  granular unit" gives it, and row 8 becomes false. B is larger (it touches
  `=`, `~` is left as it is), and it needs its own evidence against the
  references.

## 3. Plan

### Scope

**Part 1: exact quantity comparison (FP-32).**

- `Quantity.Equal` and `Quantity.Compare` decide on the exact rational value
  that conversion computes, never on a rounded decimal. `=`, `!=`, `<`, `<=`,
  `>` and `>=` then agree with each other and do not depend on the operand
  order.
- A new `Quantity.exactIn(target) (*big.Rat, error)` replaces `valueIn` in
  these two methods:
  - **same unit, or one side unitless:** the value, as now;
  - **two calendar keywords:** `value × from / to`, from
    `calendarUnitMilliseconds`, or from `yearsAndMonths` for a year against a
    month, all exact;
  - **UCUM, linear or affine:** `ConvertRat` with no `fromRat`;
  - **logarithmic units (`ErrNotRational`):** unchanged. They keep today's
    float path, outside exactness and outside the key. FP-33 gets its own
    increment (B2), for two reasons:
    - Comparing in the canonical unit would fix the reverse-pair contradiction
      (A2), but it creates cycles against same-unit order: `1 '[pH]' <
      2 '[pH]'`, `2 '[pH]' < 0.05 'mol/L'` and `0.05 'mol/L' < 1 '[pH]'`.
    - Both references answer `1 '[pH]' = 0.1 'mol/L'` true, where this engine
      answers false.
- **Fast path:** two quantities in the same unit, or with one side unitless,
  compare as decimals, as today, with no `big.Rat` built (A4).
- What does not change:
  - Compare's checks for the decimal bound and `crossesCalendarYear`.
  - `~`: FHIRPath defines equivalence by granularity, not exactness.
  - Arithmetic, `toQuantity()`/`ConvertTo` and any presentation: their results
    are decimals and keep the 34- and 16-place expansions.
- Integer and Decimal against a quantity (`UnitOne`) and a FHIR Quantity object
  (`ObjectValue.Equal` → `AsQuantity` → `Quantity.Equal`) get the change through
  the same method.

**Part 2: an `EqualityIndex` key for quantities (FP-31).** The key is the exact
canonical form.

- **Which values get it:** a System `Quantity`, and a FHIR Quantity object as
  `AsQuantity` reads it (the same read `=` uses).
- **How the key is built:** `q` + the canonical unit + `:` + the reduced
  canonical rational, from `CanonicalRat`.
  - **Caching the per-unit factor:** decided by measurement in step 6 (A5),
    not now. UCUM conversion ignores annotations, so a cache would key on the
    unit with its annotations removed; a hostile input cannot then fill it with
    `{a}`, `{b}`, ….
  - **No permanent admission:** a cache that never evicts and admits the first
    N units, the policy of today's `Factor`, is not reused.
  - **Saturation benchmark:** an ordinary warm workload measured after more
    than 4096 distinct units.
- **Calendar keywords from a week down** key as their UCUM code
  (`convertibleUnit`), because `=` treats them as that code.
- **Dimensionless canonical unit `1`** (`%`, `{tbl}`, `10*3`, `1`):
  - A terminating canonical value takes the number key that `keyWriter.decimal`
    writes, since `500 '%' = 5`.
  - A non-terminating one keeps the `q1:` form. No decimal equals it exactly.
- **What stays unkeyed** (compared with everything, as today):
  - **Units:** a calendar year or month (`1 year = 12 months` and
    `1 year = 365 days` hold while `12 months = 360 days` and
    `1 year = 360 days` do not, so no single key exists); a logarithmic unit; a
    unit `CanonicalRat` rejects.
  - **Kinds of value:** a quantity with no unit (it takes the other side's unit,
    so `5 '' = 5 'mg'` and `5 '' = 5 'kg'`); a value beyond the decimal bound
    (as today).
  - **Objects** (A1: `ObjectValue.Equal` also holds by JSON, which reads a
    one-item array as its item, and that JSON equality ignores the type name):
    - An object whose own `"value"` is a number, or an array holding a number,
      and that does not read as Money or as a quantity (as typed). Today it gets
      a JSON key, which would be finer than `=` against a keyed quantity:
      `{"value":[5],"code":"mg"}` equals `{"value":5,"code":"mg"}` in both
      directions (measured at a9cbfa7).
    - A FHIR Quantity object with any own `value`, `unit`, `code` or `system`
      written as an array.
    - An object that repeats a member the quantity or Money reader uses
      (`value`, `unit`, `code`, `system`, `currency`), escaped spellings
      included (B1). JSON equality keeps the last occurrence and drops a null,
      while the readers take the first one. So
      `{"value":5,"code":null,"code":"mg"}` equals `{"value":5,"code":"mg"}`
      but reads as `5 '1'` (measured at a9cbfa7).
    - Only a quantity object written with plain scalars gets the canonical key.
      Two such objects that are equal by JSON have the same members, so they
      read as the same quantity and get the same key.
- **Money:** unchanged.

**Invariant (027):** for keyed `x` and `y`, `x.Equal(y)` implies
`key(x) == key(y)`.

- With Part 1, `x.Equal(y)` on two linear or affine units means that `y`
  converted exactly into `x`'s unit is `x`'s value. UCUM conversion composes
  through the canonical form, so the canonical rationals and units are equal.
- A number equals a quantity only through unit `1`, which is the number key.
- Step 5 tests every class above, and the existing reference oracle
  (`TestSetOperationsMatchTheReference`, which compares against a brute-force
  `stored.Equal(value)` scan) gets generated quantities across units.

**Out of scope:**

- `~` over quantities; arithmetic precision.
- The calendar year and month rows that Java leaves empty.
- FP-29, FP-30, and any change to how a FHIR Quantity object is read.

### Exit criteria

1. **The three-engine battery is versioned in the repo**
   (`difftest/batteries/quantity-exact-equality/`, R4 and R5).
   - Where Java and fhirpath.js agree, this engine gives that answer.
   - On every row in §1 where they disagree, this engine gives Java's answer:
     each rounding row is false in both directions, and `|` keeps two items in
     either order.
   - The calendar year and month rows are recorded as an existing deliberate
     difference.
2b. **Conversion verdicts.** Every converting `=` and `<` verdict in the
   tests has its expected value from Java's measured answer or from the text,
   never from this engine. The battery includes:
   - affine pairs (`Cel`, `[degF]`, `K`);
   - annotations (`mg{total}`);
   - dimensionless units (`%`, `{tbl}`, `10*3`);
   - negative zero;
   - logarithmic pairs, recorded as they come and unchanged by 028 (FP-33);
   - R4B as well as R4 and R5.
   Mutations of the calendar ratios, of the affine offsets, of the
   dimensionless normalization and of the conversion direction must each fail a
   test.
2. **Symmetry and order consistency.** For every generated pair of quantities,
   `a = b` equals `b = a`, and `a <= b and a >= b` equals `a = b` wherever both
   are defined.
3. **The index agrees with the reference scan.** This oracle checks the index
   against `Equal`, not `Equal` itself (A3). `Equal` is checked separately
   (2b). The 027 oracle and its
   generated families pass with quantities and FHIR Quantity objects in many
   units (all three FHIR versions):
   - linear, affine, calendar and logarithmic units, dimensionless units,
     unitless values, numbers, and values beyond the bound;
   - pairs that differ only by rounding;
   - JSON rewrites (A1, B1), in both directions and on both sides of the index
     threshold:
     - a scalar against a one-item array, in each member;
     - null entries;
     - duplicated members, with plain and escaped names, and with a null or
       all-null-array first occurrence;
     - typed against untyped objects.
4. **Speed** (benchstat, count 10, against a9cbfa7, time and allocs):
   - `BenchmarkDistinctQuantities1K` is at least 10× faster than 144 ms/op.
   - New benchmarks (A4): a direct `Quantity.Equal` in one unit and across
     units, affine and dimensionless against a number, a 20-item collection, a
     collection mixing units, and a collection of repeated equal quantities.
     Each is at most 5 % slower in time and no worse in allocs.
   - No other `Distinct`/`Equal` benchmark is more than 5 % slower.
   - End to end, `Bundle.entry.resource.value.distinct()` over Observations
     returns to within ±5 % of the pre-027 engine.
5. **Corpus differences are classified.** `make corpusdiff` over R4, R4B and R5:
   every difference is classified (expected: none, since official examples do
   not carry 16-place values).
6. **Docs and gates.**
   - The oracle mutations are recorded (step 7).
   - CONFORMANCE.md states the exact rule with the battery as evidence.
   - FP-31 and FP-32 are closed in `docs/upstream-findings.md`.
   - `make check` is green.

### Tests (step 5) and data

- **Hand-written cases**, each with its quote (Quantity Equality, `distinct()`,
  `|`), and with the expected value from Java's measured answer or the text,
  never from running this engine. They cover:
  - every row of the battery;
  - `1 'cm' = 10.0 'mm'`, `1 week = 1 'wk'`, `1 second = 1 's'`,
    `1 year = 1 'a'`;
  - `37 'Cel' = 310.15 'K'` and `500 '%' = 5`.
- **Generated:**
  - **Units:** from `gofhir/ucum`'s loaded definitions (prefixes × base units),
    not a hand list (rule 5).
  - **Values:** values that convert exactly, values one unit in the last place
    away, and repeating fractions at 16 and 34 places.
  - **Wrapping:** as System Quantities, as FHIR Quantity objects (`unit`/`code`
    variants, types R4/R4B/R5), and as numbers.
- **Data:** the official example packages through `corpusdiff`, and the 027
  Observation families (`obs.json`, `claim.json`, `edge.json`).
- **Fuzz:** `FuzzQuantityKey`. For two generated quantities, an `Equal` of true
  implies equal keys.

### Rule 5 and dependencies

- **Units:** none is written in production code. The canonical forms come from
  UCUM's definitions through `gofhir/ucum`.
- **Calendar:** keywords and their lengths are the specification's table, which
  already exists in `types/quantity.go`.
- **Dependencies:** none new (`gofhir/ucum` v4.3.0 already provides
  `CanonicalRat`).

## 4. Adversarial round 1 (Codex, 2026-12-01)

Codex could not create probe files: the sandbox refused writes in the copy, so
its findings are code traces. Every finding below was checked with a probe of
my own (`probe028/json`, `probe028/log`), apart from those that are about the
plan's text.

| # | Sev. | Finding | Verdict | Resolution |
|---|---|---|---|---|
| A1 | high | JSON equality makes a keyed quantity equal to an object with a JSON key: `{"value":[5],"code":"mg"}` (not a quantity) equals `{"value":5,"code":"mg"}` both ways; `code` as a one-item array too | **confirmed** (probe, a9cbfa7) | Accepted. Objects with a numeric or number-array own `value` that read as neither Money nor a quantity are unkeyed; a quantity object keys canonically only when written with plain scalars. JSON rewrite families go into the oracle |
| A2 | medium | The float path for logarithmic units is not antisymmetric: `1 '[pH]' > 1 'mol/L'` and the reverse are both true | **confirmed** (probe) | Logged as FP-33. The round 1 fix (compare in the canonical unit) was withdrawn in round 2 (B2): 028 leaves logarithmic units as they are, and exit criterion 2 promises only rational conversions |
| A3 | medium | The 027 oracle uses the same `Equal` it would validate; the battery lacks affine, annotation, negative-zero and logarithmic rows and R4B | accepted (plan text) | Exit criterion 2b: expected values independent of the engine, more battery rows, R4B, conversion mutations |
| A4 | medium | `exactIn` would build rationals on the same-unit hot path; the 1K benchmark is all `mg`, the case the index favours most | accepted (plan text) | Decimal fast path kept; new benchmarks for direct `Equal`, mixed units, repeated values, affine, dimensionless, small collections; allocs gated |
| A5 | medium | A per-unit cache under `Factor`'s admit-first policy can be filled for good by annotated units | accepted (hypothesis; `Factor`'s policy verified in `internal/ucum/ucum.go`) | Caching decided by measurement; keyed without annotations if kept; no admit-forever policy; saturation benchmark |
| A6 | medium | The baseline is `-dirty`; the table says `1 '%'` against the 37-place number is true both ways while the battery records the reverse as false | partly rejected: the dirty tree differed from a9cbfa7 only under `docs/` (`git diff --stat a9cbfa7 -- . ':!docs'` is empty); the table error is **confirmed** | Table corrected from `out-v.txt`; §1 states what the dirty tree held |

## 4b. Adversarial round 2 (Codex, 2026-12-01)

Codex's findings were code traces only, because the sandbox refused writes. I checked both with probes: `probe028/dup`, and `probe028/battery/log.tsv` run through all three engines.

| # | Sev. | Finding | Verdict | Resolution |
|---|---|---|---|---|
| B1 | high | Duplicate members get past A1. JSON equality keeps the last non-null occurrence; the quantity reader takes the first. `{"value":5,"code":null,"code":"mg"}` equals `{"value":5,"code":"mg"}` in both directions but reads as `5 '1'`. `{"value":null,"value":5,"code":"mg"}` also equals it, and does not read as a quantity | **confirmed** (probe, a9cbfa7) | Accepted. An object that repeats a member the quantity or Money reader uses gets no key. Duplicated members go into the oracle families |
| B2 | medium | The A2 fix leaves logarithmic order cyclic against same-unit order | accepted (trace; `1 '[pH]' < 2 '[pH]'` is the same-unit branch) | The A2 fix is withdrawn and logarithmic units stay as they are. The three-engine run adds a second reason: both references give `1 '[pH]' = 0.1 'mol/L'` true and `(1 '[pH]' \| 0.1 'mol/L').count()` 1, where this engine gives false and 2. Java gives `1 '[pH]' < 0.05 'mol/L'` false; this engine and fhirpath.js give true. FP-33 is updated and left to its own increment |

Codex judged A3–A6 closed. It judged A1 not closed until B1 is resolved; B1 is now resolved. It judged A2's reported pair closed, but that fix is now withdrawn along with it.

## 5. Tests first (2026-12-01)

New files, test code only:

- `types/quantity_exact_test.go`
- `types/quantity_key_test.go`
- `types/quantity_set_operations_test.go`
- `types/quantity_bench_test.go`
- `conformance/quantity_exact_test.go` (R4, R4B, R5 and no model)

Expected values come from §1's tables (Java's measured answers) and from the
Quantity Equality text. The order verdicts on the rounding rows other than the
two hours/minute ones follow the text's exact rule. Step 7 confirms them
against Java in the versioned battery.

**Red on a9cbfa7, all for the planned change:**

- `types`:
  - `TestRoundingRowsAreUnequalInBothDirections`
  - `TestRoundingPairsOrderExactly`
  - `TestRoundingPairsDoNotEqualAcrossTheEqualityMethods`
  - `TestQuantityPairsAreSymmetricAndOrderedLikeEquals`
  - `TestEqualQuantitiesAreKeyedWithTheSameKey`
  - `TestKeyOfADimensionlessQuantityIsTheNumberKey`
  - `TestKeySeparatesQuantitiesThatAreNotEqual`
  - `TestUnkeyedQuantities`: the 8 subtests for objects that get a JSON key
    today.
- `conformance`:
  - `TestRoundingRowsInResources`
  - `TestRoundingAndTruthLiterals`
  - `TestRoundingPairsThroughTheIndex`

**Green now, as expected:**

- They hold today: `TestUnchangedTruthsStayAsTheyAre`,
  `TestMoneyKeyIsUnchangedBy028`,
  `TestObjectsThatAreNotQuantitiesKeepTheirJSONKey`, and the 22 `TestUnkeyedQuantities` subtests for
  what is unkeyed today.
- They can only fail once quantities carry a key: `FuzzQuantityKey`,
  `TestQuantityFamiliesMatchTheReference` and
  `TestQuantityFamiliesAboveAndBelowTheDefaultThreshold`.

**Notes:**

- `gofhir/ucum` v4.3.0 cannot list its units. The generated families
  therefore take the FHIR `ucum-common` codes the library ships
  (`fhir.CommonCodes()`, 848 codes), grouped by canonical form. Affine and
  calendar units come from a short list.
- A1's wording: an untyped `{"value":5}` reads as a quantity of unit `1`, so
  it takes the number key. The unkeyed class is the object whose numeric own
  value does not read as a quantity *as typed* (for example under the type name
  `Identifier`).
- The new `types` tests add about 4.5 s under `-race`.

## 6. Implementation (2026-12-01)

A Sonnet subagent wrote it following the plan. I verified the result and fixed
the tests where noted below.

**`internal/ucum/ucum.go`** adds `ConvertRat`, which does not round,
`CanonicalRat`, which returns the canonical rational and the unit code, and
`NotRational`. `Factor` is reused as it was.

**`types/quantity.go`.** `Equal` and `Compare` decide through `compareExact`:

- **Same unit, or one side unitless:** decimals, as before.
- **Two calendar keywords:** `value × length` on each side, with no division,
  so no 16-place rounding.
- **Other linear units:** the cached `Factor`, cross-multiplied as exact
  decimals.
- **Affine units:** `ConvertRat`.
- **Logarithmic units:** the float path, as before (FP-33).
- **Unchanged:** `crossesCalendarYear`, the decimal bound, `~`, arithmetic and
  `ConvertTo`.

**`types/equality_index.go`.** `keyWriter.quantity` writes `q` + the canonical
unit + `:` + the reduced rational.

- A dimensionless quantity with a terminating value takes the number key.
- It leaves unkeyed the classes listed in §3.

**`types/object.go`.** `quantityMembers` makes one pass over the top-level
members. It flags a repeated `value`/`unit`/`code`/`system`/`currency`
(escaped names count), array members, and a `value` array that holds a number;
those objects stay unkeyed.

**Older tests changed for the plan:**

- `types/equality_key_test.go`: quantities are no longer in the list of values
  that have no key.
- `types/object_equality_symmetry_test.go`: `0.0833333333333333 year = 1 month`
  is false in both directions. This closes FP-21.

**Test bugs I fixed in `conformance/quantity_exact_test.go`.** Both were wrong
on any engine, and the rules they measure did not change:

- `intersect` removes duplicates ("Duplicate items will be eliminated"), and
  1 h = 60 min, so the count is 1, not 2.
- Inside `where`, a path is evaluated against `$this`, so the day is now named
  from `%context`.

I also cleared the lint findings in the 028 test files.

**Deviations:**

- **No per-unit canonical cache.** The speed criterion is met without one, so
  there is no saturation benchmark either. `CanonicalRat` costs about 40
  allocations per key.
- **`QuantityEqualAffine`:** time is flat, but it takes 115 allocations
  against 112. The extra 3 come from the `Factor` lookup that precedes the
  affine fallback. This misses the exit criterion on allocations by those 3;
  accepted.

**Measured:**

- `make check` green (`scratchpad/check028.txt`).
- `types` under `-race`, measured twice under load average 13: 76 s and 67 s on
  a9cbfa7, 72 s and 73 s with 028. No difference shows; the 028 tests account
  for about 5 s of the run.
- Benchmarks (`scratchpad/b2-stat.txt`, benchstat, n=8, against a9cbfa7 with
  the 028 benchmark files):

  | Benchmark | a9cbfa7 | 028 |
  |---|---|---|
  | `DistinctQuantities1K` | 155 ms | 1.39 ms (×111) |
  | `DistinctMixedUnit1K` | 631 ms | 1.41 ms |
  | `DistinctRepeatedInOtherUnits1K` | 1.75 ms | 0.38 ms |
  | `DistinctQuantities20` | 77 µs | 76 µs |
  | `QuantityEqualSameUnit` | 26.5 ns | 25.6 ns |
  | `QuantityEqualAcrossUnits` | 697 ns | 143 ns |
  | `QuantityEqualAffine` | 1.47 µs | 1.62 µs (p=0.44) |
  | `QuantityEqualCalendar` | 182 ns | 113 ns |
  | `QuantityEqualDimensionlessAgainstNumber` | 1.04 µs | 156 ns |
  | `QuantityEqualFHIRObjects` | 2.0 µs | 1.28 µs |

## 7. Validation (2026-12-01)

### Oracle mutations

The mutations were run with scratchpad `mut/mutate028.py`. Each one runs on a
copy of the tree, against the full `types` package and the `Rounding|Quantit`
tests in `conformance`; the output is in `mut/result028.txt`. 16 mutants:
13 caught and 3 equivalent.

**Caught:**

| Mutant | Caught by |
|---|---|
| M1 calendar year/month factors swapped | `TestUnchangedTruthsStayAsTheyAre`, `TestRoundingAndTruthLiterals` |
| M2 calendar lengths swapped | `TestUnchangedTruthsStayAsTheyAre`, `TestRoundingRowsInResources` |
| M3 linear factor inverted | `TestUnchangedTruthsStayAsTheyAre` |
| M4 affine converts the wrong way | `TestUnchangedTruthsStayAsTheyAre` |
| M5 the rounding path restored | `TestObjectEqualityKeepsTheDirectionsOfItsChildren`, `TestRoundingRowsInResources` |
| M6 dimensionless never takes the number key | `TestEqualQuantitiesAreKeyedWithTheSameKey` |
| M9 repeated members keyed | `TestUnkeyedQuantities` |
| M10 number in a `value` list keyed | `TestUnkeyedQuantities` |
| M11 list members keyed | `TestUnkeyedQuantities` |
| M12 key from the written value, not the canonical one | `TestEqualQuantitiesAreKeyedWithTheSameKey`, `TestRoundingPairsThroughTheIndex` |
| M13 terminating decimal scaled wrong | `TestKeyOfADimensionlessQuantityIsTheNumberKey` (see below) |
| M14 repeated `currency` not seen | `TestUnkeyedQuantities` |
| M16 an unread numeric object gets a JSON key | `TestUnkeyedQuantities` |

M13 first survived: every dimensionless case had as many twos as fives in its
denominator. The test now adds `5 '%'` (1/20), `4 '%'` (1/25), `8 '%'` and
`1 '[ppth]'` against the numbers they equal, and catches it.

**Equivalent:**

- **M7 (calendar year/month keyed) and M8 (unitless keyed).**
  `CanonicalRat` already rejects `""`, `year`, `years`, `month` and `months`
  (probe `probe028/canon`). The explicit checks in `keyWriter.quantity`
  document the rule, and the key would be refused without them anyway.
- **M15 (the key drops the canonical unit).** This makes the key coarser, which
  costs time but never changes an answer.

### Three-engine battery

The battery is `difftest/batteries/quantity-exact-equality/`: 169 expressions,
each over R4 and R5, with its classification in the README. The run is
scratchpad `battery028.txt` (fhirpath.js 5.2.0, HL7 validator 6.10.2).

- R4 and R5 give the same answer on every row.
- Over the rounding pairs, `=`, `!=`, `in` and `|` give Java's answer. These are
  exit criterion 1's rows.
- Every other row where this engine differs from Java is classified with
  evidence:
  - **JAVA-20, newly logged.** Java's order contradicts its own `<` and `=`.
  - **Java has no answer** for affine units or for calendar years and months.
  - **Number against a dimensionless quantity:** Java answers false, as
    CONFORMANCE.md already records.
  - **FP-33** (logarithmic units), unchanged by 028.
- The order rows that §5 took from the text's exact rule are therefore not
  confirmed by Java. Java's answer contradicts itself (JAVA-20), and the exact
  order agrees with this engine's `=`.

### Corpus

`make corpusdiff` (scratchpad `corpusdiff028.txt`), the working tree against
main:

| Version | Evaluations | Differences |
|---|---|---|
| R4 | 521,007 | 0 |
| R4B | 308,577 | 0 |
| R5 | 360,675 | 0 |

None of the official examples holds a value that only rounding made equal.

### End to end (exit criterion 4)

The benchmark is 027's `zz_review_e2e_q_bench_test.go` (scratchpad
`e2e028/`): `Expression.Evaluate` over a Bundle of Observations in `mg/dL`. It
ran interleaved on pre-027 (3d77dbd), main (a9cbfa7) and 028, with n=8 and
benchstat. The machine was under load (load average 13 to 66), so time varied
±15–30 %; allocations are exact.

- **Against main:** no measurable slowdown.
  - 20 resources: `value.distinct()` and `high.distinct()` flat
    (p ≥ 0.13).
  - 200 resources, `value.distinct()`: −43 % time, −42 % allocations.
  - 200 resources, `high.distinct()`: flat, with the same allocations.
- **Against pre-027:**
  - 200 resources, `value.distinct()`: −35 % time, −22 % allocations.
  - 20 resources, below the index threshold of 32: +35–41 % allocations and
    +23 % time on `value`. This is 027's rule, since below the threshold every
    pair goes through `=`, and no key can remove it.
  - 200 resources, `high.distinct()`: +32 % allocations, the same as main. It
    has 7 distinct values among 200, so most pairs are equal and each
    comparison reads both quantities.
- **The criterion is not met** where the collection is below the index
  threshold, or where its items are mostly equal. There the remaining cost is
  `=` reading each FHIR Quantity, not the missing key. The user accepted this
  on 2026-12-02. Making a FHIR Quantity cheaper to read is recorded as a
  candidate for its own increment.

## 8. Code review

Codex hit its usage limit until 2026-12-04, so round 1 did not run. On
2026-12-02 the user chose an independent Opus reviewer instead, as in 027. It
runs in a copy (scratchpad `cr028/`) and receives the plan and the diff but
not my reasoning.

### Round 1 (independent Opus reviewer, 2026-12-02)

The reviewer found no pair with `x.Equal(y)` true where both values are keyed
with different keys. It checked about 80 units against one another, 14 values
each, against numbers too, and 45 object cases.

| # | Sev. | Finding | Verdict | Resolution |
|---|---|---|---|---|
| R1 | high | The key's cost grows with the square of the divisor's length in `terminatingDecimal`, and the unit comes from the input. 1 in `10*-999.` repeated 128 times took 2.9 s. Before 028, identical units never converted | **confirmed** (the reviewer's test, 3.4 s here) | A number within the bound has a divisor that divides 10^DecimalDigits, so a longer reduced divisor is no number's. That value takes the `q1:` key without factoring. Regression test: `TestKeyOfALongDimensionlessUnitIsCheap`. Mutant M18 |
| R2 | medium | `Equal` crosses the calendar year that `Compare` refuses: `1 'a'` and `365.25 days` are `Equal` while `=` is empty, so `\|` keeps 1 item | **confirmed**. Three engines: `=` empty here and in fhirpath.js, true in Java; `\|` gives 1 here and in Java, 2 in fhirpath.js. This was already the case on main | `Equal` returns false when `crossesCalendarYear` holds, so `in`, `distinct()` and `\|` decide as `=` does (027's rule) and match fhirpath.js. Text: "calendar durations and definite quantity durations above seconds are considered unequal". Truth cases `a against 365.25 days` and `mo against 30.4375 days`, five battery rows. Mutant M17 |
| R3 | medium | `checkOrder` returns without failing when `Compare` errs, so it cannot catch an order that became undefined | **confirmed** (by reading; it hid R2) | It now fails on an error. Only rows with a defined order call it |
| R4 | low | `FuzzQuantityKey` draws both sides independently, so the pairs are almost never equal | accepted | It now also derives `b` from `a`, converted to `b`'s unit. 6.2 M executions in 60 s, no failure |
| R5 | low | Angles are rational to the library, through a 64-digit pi, and the `NotRational` comment said "or an angle" | **confirmed** (reviewer's probe) | Comment corrected. Angle equality uses the library's truncated pi (`1 '[pi]'` equals that 64-digit decimal), consistently in `=` and in the key; recorded here |
| R6 | low | An object with a numeric own `value` that reads as neither Money nor a quantity lost its JSON key | accepted | Recorded here: such objects, rare in FHIR (a typed non-Quantity with a numeric `value`), are compared with every item. This is the price of A1 |
| R7 | low | The affine `Equal` costs 115 allocations, because `ConvertRat` parses both units on every call | accepted | As recorded in §6; optional caching left out |

Also fixed: the comments that 028 added in `types/quantity.go` and
`internal/ucum/ucum.go` were in English, and are now in Spanish, as in 027.

Before round 2, the full mutation set ran again with two new mutants, M17 and
M18 (scratchpad `mut/result028b.txt`). Of the 18, 16 are caught and 2 are
equivalent (M7, M8).

- M15, which drops the canonical unit from the key, is now caught: the long
  unit's key must take the `q1:` form.
- M6's pattern followed the code change.

`make check` is green (`check028c.txt`).

### Round 2 (independent Opus reviewer, 2026-12-02)

The reviewer was given only the round 1 findings and the delta.

| # | Sev. | Finding | Verdict | Resolution |
|---|---|---|---|---|
| F1 | high | R1 had moved, not closed. The cost lies in `ucum.CanonicalRat`, before the bound, for every keyed item, including identical units that HEAD never converted. `(1 '[pi]999.[pi]999.[pi]999' \| … 40 items).count()` took 3 min 8 s, against 1.27 ms on HEAD | **confirmed** (`probe028/canon`: `[pi]999` 65 ms and 426 K bits, four times 1.1 s; then the end-to-end below) | User decision: bound, cache and report. (1) `unitWithinKeyBudget`: a unit over 64 bytes, or with a run of three or more digits, is unkeyed, as before 028. (2) `ucum.Canonical` keeps each unit's line (scale and offset) in a cache bounded at 4096 units, so the library reads a unit once. Its oracle test, `TestCanonicalAgreesWithTheLibrary`, checks it against `CanonicalRat`. (3) A line over `MaxCanonicalLineBits` (4096) is refused with `ErrLineTooLarge`, so a canonical value within the decimal bound has at most about 14,000 bits. A separate bound on the value was tried and removed: its mutant (M20) survived, because the line bound already covers it. Reading the line starts with 1, so a large line costs a single call. End to end, 40 items: `[pi]999` three times 1.2 ms (HEAD 1.27 ms); `[pi]99` nine times, within the budget, 87 ms, which is its one line read (6.0 s before the line bound). Round 3 found a worse in-budget unit, `'99.` sixteen times, at 0.43 s for one read; `mg` 0.9 ms. Logged as UC-1 for `gofhir/ucum`. Tests: `TestKeyOfAHostileUnitIsCheap`, `TestCanonicalRefusesAHugeLine`. Mutants M19, M21–M23 |
| F2 | low | R2 covers `a` and `mo`, but not `a_j`, `a_g`, `mo_j` or `mo_g`, which the same text covers | **confirmed**, pre-existing (`1 'a_j' = 365.25 days` is true, `\|` gives 1) | User decision: logged as FP-34 for its own increment. `=` and the key agree on these units |
| F3 | low | "week against wk", "second against s" and "365 days against 365 d" have a defined order but did not ask for it | accepted | `order: true` on all three |

The reviewer also confirmed:

- The R1 bound arithmetic.
- That R2 changed 324 answers from true to false, all calendar keywords against `a` or `mo`, with no pair becoming newly equal and no Equal pair with different keys.
- R3 closed.

M22 (the line check ignored) survives, and is equivalent with ucum v4.3.0: the library already refuses every non-affine unit (`[pH]`, `B`, `[p'diop]`, `%[slope]`, `[m/s2/Hz^(1/2)]`, `[hp'_X]`). The check guards a future library change, because a line read wrongly would give a key finer than `=`.

The long-dimensionless regression test now uses a reachable case within the budget: 1e-1000 in `/10*99` ten times, divisor 10^1990.

**Issue drafted for gofhir/ucum (UC-1, not published):**

> **Exact conversion has no bound on cost for large exponents.** v4.3.0,
> `ExactService.CanonicalRat(big.NewRat(1,1), u)`: `[pi]999` returns a
> 426,432-bit rational in 65 ms; `[pi]999.[pi]999.[pi]999.[pi]999`, 1.7 M bits
> in 1.1 s; `[pi]999.` thirty times did not return in 200 s. Units reach the
> library from untrusted input (FHIRPath expressions, resources). Proposal: an
> option or documented limit on the result's size, with its own sentinel error,
> checked as the exponent is applied rather than after.

Before round 3, all 22 mutants ran again (scratchpad `mut/result028d.txt`).
19 are caught, and 3 are equivalent: M7, M8 and M22. The runner now also runs
`./internal/ucum`. `make check` is green (`check028e.txt`).

### Round 3 (independent Opus reviewer, 2026-12-02): did not converge

| # | Sev. | Finding | Verdict |
|---|---|---|---|
| R3-1 | medium | A unit within the budget still costs about 0.5 s to read once. `'99.` repeated, 63 bytes, is pi^1584 and takes 430 ms here (`probe028/canon`). Over 40 Quantities with that unit, `distinct()` takes 628 ms on 028 against 1.5 ms on HEAD. A fresh variant per request defeats the cache. The line bound acts only after the library has paid the cost | **confirmed** |
| R3-2 | low | The `quantity` doc comment still names `CanonicalRat` and does not list the budget or the line bound | accepted, not applied |
| R3-3 | low | The cache has no single-flight, so concurrent first reads of one unit each pay the cost | accepted, not applied |

Correctness: no defect found. Canonical matches CanonicalRat under `-race`, through eviction past 4096 units and with offset units. A key stays exact, so the bounds can only leave a side unkeyed. Comment language is fine.

The reviewer noted that HEAD costs the same or more wherever distinct units meet through `=`, for instance one hostile unit against 39 `mg`: 18.2 s on 028 against 14.6 s on HEAD. That is UC-1, not the key.

The cap of three rounds was reached, so the increment stops here for the user's decision (skill step 8). The reviewer's fix is a bound on the summed exponent of the unit, read from the unit text.

**User decision (2026-12-02): known loss plus UC-1.**

- R3-1 is kept as a known loss. Bounding exponents from the unit text would mean reading the UCUM grammar here, which is a workaround for the library. UC-1 is published to gofhir/ucum. `TestKnownLossAnInBudgetUnitIsReadOnce` documents it: such a unit is unkeyed and read once.
- R3-2 is fixed: the `quantity` comment names `ucum.Canonical`, the budget, the line bound and the loss.
- R3-3 is not applied. A single-flight would need `golang.org/x/sync`, a new dependency for a cost paid once per unit.

## 9. Closing (2026-12-02)

- **Code review:** three Opus rounds, stopped at the cap. R3-1 is kept as a
  known loss by the user's decision (UC-1, gofhir/ucum#120). Every other
  finding is fixed or recorded above.
- **Mutations:** 22 mutants. 19 are caught and 3 are equivalent (M7, M8, M22),
  in `mut/result028d.txt`. The known-loss test and the comment fix change no
  mutant's target.
- **Benchmark:** `BenchmarkDistinctQuantities1K` re-measured after the
  `ucum.Canonical` cache: 1.26–1.64 ms over three runs, against 155 ms on main.
- **Findings:** FP-21, FP-31 and FP-32 are closed in
  `docs/upstream-findings.md`. FP-33 and FP-34 stay open for their own
  increments. UC-1 is reported.
- **CONFORMANCE.md:** a new section, "Quantities compare on exact values".
- **Left out:** single-flight on the unit cache (R3-3), FP-30, FP-33, FP-34.

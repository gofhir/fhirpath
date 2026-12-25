# 039 — `toString()` of a decimal written with an exponent (FP-14)

## 1. Problem and prior review

A resource may write a decimal with an exponent: FHIR's decimal is "A JSON
number", regex `-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?` (R4, R4B; R5
alike, SPEC-5). `types.Decimal` keeps that text (`original`) and `String()`
returns it, so `toString()` writes the exponent. Measured on main (c09cad9),
probe in the scratchpad (`probe039`), the same answers in R4, R4B and R5:

| Value in the resource | `ext.value.toString()` | `.toString().toDecimal()` | `valueQuantity.toString()` |
|---|---|---|---|
| `1.5e2` | `1.5e2` | empty | `150 'mg'` |
| `1.50e1` | `1.50e1` | empty | `15.0 'mg'` |
| `1E-17` | `1E-17` | empty | `0.00000000000000001 'mg'` |
| `0e-3` | `0e-3` | empty | `0.000 'mg'` |
| `150.0e-1` | `150.0e-1` | empty | `15.00 'mg'` |
| `-1.5e2` | `-1.5e2` | empty | `-150 'mg'` |
| `1e-1001` (past the bound) | `1e-1001` | empty | empty |
| `1e-20000000` | `1e-20000000` | empty | empty |

Negation keeps the text (`(-x).toString()` is `-1.5e2`); a computed value is
already written without an exponent (`(x * 1).toString()` is `150`, #237).

**Specification.** Both FHIRPath texts give the Decimal's String form, and
neither has an exponent:

- 2.0.0 (R4, R4B, R5 reference it), `toString()`: "|*Decimal* |`(\\+\|-)?\d+(.\d+)?`".
- 3.0.0, `toString()`: "|**Decimal** |`(-)?#0.0#`| `3.14.toString()` returns `3.14`".
- 3.0.0, `toDecimal()`: a String converts "using the regex format `(\+|-)?\d+(\.\d+)?`".
- R6 build (`fhir-r6-build`), FHIR's `toString()` override: it converts "FHIR
  primitive elements to their corresponding FHIRPath system types before
  invoking the standard `toString()` operation". The text decides; the
  references only confirm.

**References** (battery `decimal-exponent`, plan 014): the HL7 validator
6.10.2 writes the text as held (`1.5e2`), against the text (a JAVA entry to
record); fhirpath.js 5.2.0 writes a JavaScript number (`150`, and `15` for
`1.50e1`: it has lost the places, JS-8's cause).

**gofhir/server (frozen)** uses this library; it reads decimals as
`Value().Float64()` for indexes and never their string (checked:
`internal/storage/index/extractor.go`, `internal/search/extractor.go`,
`internal/fmladapter/fhirpath.go`). go-validator and go-cql switch on
`types.Decimal` without its string. Take: nothing; no reliance found.

**Where the engine renders a decimal.** `Decimal.String()` is read by
`toString()` (`funcs/conversion.go:435`), `join()` (`funcs/strings.go:593`),
`trace()`/debug formatting (`funcs/utility.go`), `Collection.String()`,
`EvaluateToStrings` (`resource.go:143`) and the collection-growth size
measure (`eval/collection_growth.go:140`, `len(value.String())`). The last
one means `String()` must stay cheap: a plain rendering of `1e-20000000`
would be twenty million characters.

**The existing precedent.** `Quantity.valueText` already renders a value
without an exponent, at the scale the decoded value carries
(`StringFixed(-exponent)` when the exponent is negative, else
`decimals.Format`), and a Quantity outside the engine's range
(`InDecimalRange`, `DecimalDigits` = 1000) gives an empty `toString()`.

## 2. Plan (revised after round 1, §3)

### Decisions

- **H1 (the form, in `toString()` only).** `toString()` of a Decimal whose
  text has an exponent (`e`/`E`) writes the plain form at the scale its
  decoded value carries: the rule of `Quantity.valueText`, shared by one
  function, not duplicated. `1.5e2` → `150`, `1.50e1` → `15.0`, `1E-17` →
  `0.00000000000000001`, `0e-3` → `0.000`, `150.0e-1` → `15.00`, `1.5E+2` →
  `150`, `-1.5e2` → `-150`. So `toString()` equals the Quantity's value text
  for the same JSON number, a negative zero included (`-0e-3` → `0.000`, as
  `valueQuantity.toString()` writes `0.000 'mg'`); FP-11 decides every
  negative zero later, `-0.0` (no exponent) unchanged here.
- **H2 (`Decimal.String()` unchanged).** `String()` keeps the text as read. It
  is the API's rendering (`EvaluateToStrings`, `Collection.String()`,
  `trace()`, `join()` over non-Strings) and the collection-growth size
  measure (`eval/collection_growth.go:140`); changing it would raise the
  growth floor (`1e999`: 5 bytes measured as 1000) and make the measure cost
  the rendering (A4). `join()` over Decimals is an engine extension (both
  texts define `join()` over Strings) and keeps `String()`; recorded.
- **H3 (outside the range) — for the user's decision (§4).** A Decimal
  written with an exponent and outside `InDecimalRange` (`1e-1001`, `1e5000`,
  `1e-20000000`; a plain 1,001-digit text keeps H4, B3). Options:
  (a) empty `toString()` and `convertsToString()` false, as a Quantity
  outside the range already answers and as the engine's bound reads such a
  value (an overflow, `DecimalDigits`); (b) the plain form whatever its size
  (the text's singleton rule, A1), so `1e-20000000` writes twenty million
  characters from eleven bytes of input; (c) keep the text (status quo, not
  the String form). Recommended: (a), recorded as a deviation from the
  singleton rule with its reason, since (b) lets a few bytes of input
  produce unbounded output (Codex measured 20,000,002 bytes from 11). Under
  (c) `convertsToString()` is true but the text does not read back through
  `toDecimal()`. Observed in round 2: a System.Quantity built through the API
  and out of range renders in full and converts, while a FHIR Quantity is
  empty; recorded as a follow-up, not changed here.
- **H4 (precision unchanged).** `precision()`, the boundaries, `LastPlace` and
  `ImplicitPrecision` still read the text; only `toString()` changes. Texts
  without an exponent (`007.50` through `NewDecimal`, `.5` through
  `NewDecimal`, `-0.0`) and computed values are unchanged.
- **H5 (records).** CONFORMANCE.md (FP-14 closed; H3's reading; `join()`),
  `docs/upstream-findings.md` (FP-14 fixed; a JAVA entry: `toString()` writes
  the exponent, against both texts; fhirpath.js: a JSON-parsed `1.50e1` gives
  `15`, places lost, JS-8's cause, while precise-decimal input gives
  `1.50e1`, A5), plan 014's out-of-scope pointer. Release `fix:`.

### Tests (expected values from the texts and the raw digits, never from a run)

- **T1, hand cases** (`conformance/`), R4, R4B and R5, through `toString()`
  and `convertsToString()`: every row of §1's table plus `1.5E+2`, `15e-1`,
  `1.0e0`, `0e0`, `1.5e20`, `2.5e-20`, `-1.0e-1`, `1.0E-2`, `1e-08`,
  `1.5e+02`, `2.50E-007`, `-0e-3`, `-0.0e5`; the clamped `0e-1001` and
  `10e-1001` (in range after `ReadDecimal`, A2); controls without an
  exponent (`150`, `1.0`, `-0.0`); through `types.NewDecimal`, `007.50` and
  `.5` keep their text (A3); a computed control `(1.50 * 2).toString()` =
  `3` (unchanged). Each cites the 2.0.0 or 3.0.0 row it checks. H2 pins:
  `String()`, `EvaluateToStrings`, `Collection.String()`, `join()` and
  captured `trace()` output keep the text.
- **T2, round trip** only for in-range resource Decimals written with an
  exponent and at most `DecimalDigits` places after the point (B1: computed
  values, API texts such as `.5`, clamped and out-of-range values are
  excluded and asserted apart in T1):
  `toString().toDecimal() = value`, `toString().matches('^(\\+|-)?\\d+(\\.\\d+)?$')`,
  and `toString().toDecimal().precision()` = `precision()`.
- **T3, Quantity agreement**, only for values written with an exponent (B2:
  `-0.0` without one is `-0.0` as a Decimal and `0.0 'mg'` as a Quantity,
  FP-11): `valueQuantity.value.toString()` + ` 'mg'` = `valueQuantity.toString()`,
  compared in Go, not with FHIRPath `=`. Out of range, per the H3 option
  chosen; under (a) each result is asserted `.empty()` on its own (two
  empty collections compare empty, not true).
- **T4, corpus (corpusdiff), metamorphic, R4, R4B, R5:** for decimals in the
  pinned official examples (sampled, evaluated floors, the 038 machinery),
  rewrite the JSON number in exponent forms that keep its scale (coefficient
  with `e-<scale>`, upper-case `E`, `e+0`, a shifted mantissa); the expected
  text is derived from the raw digits and exponent by a test-only string
  function (no decimal library), and `toString()` must equal it. Only
  rewrites that changed the text and match R4/R4B's decimal regex count
  toward the floors; R5's regex is informative and malformed (SPEC-5), so the
  same R4 rule is used for R5 and said so (B4). The expected text is derived
  from the original token, so a rewrite that changed the value is caught (A6, B4). Missing packages fail under `FHIRPATH_CORPUS_REQUIRED=1`.
- **T5, battery `decimal-exponent`** (R4 and R5: the three-engine harness
  supports those two; R4B shares 2.0.0's text, covered by T1/T4): every
  `toString()` row's expected engine answer derived from H1–H3 before the
  run and compared byte for byte, not through `threeWayValue`'s
  `trimZeros` (A5); fhirpath.js's input mode recorded.
- **T6, boundary, cost and growth:** `toString()` and `convertsToString()` of
  `1e999` (in range: 1000 digits) and `1e1000` (out: 1001 digits), `1e-1000`
  and `1e-1001`, answer per the range and the H3 option (B5); `1e-20000000`
  and `1e2147483647` return at once under the option chosen, with a time
  bound; the growth measure of `1e999` stays its text's length (H2), a test
  with a primitive root and a limit.

### Mutations (in a scratch copy; each must fail a test)

M1 `toString()` returns the text (status quo). M2 render with
`decimals.Format` (drops trailing zeros). M3 one place too few or too many.
M4 drop the sign of a negative non-zero value. M5 render out-of-range values
in full, tried on `1e-5000` (bounded memory; T6's expectation). M6
out-of-range `toString()` gives the text. M7 `convertsToString()` true out
of range. M8 rewrite texts without an exponent (`007.50` via `NewDecimal`).
M9 `Quantity.valueText` diverges from the Decimal rule (T3). M10 the corpus
rewrite leaves the text unchanged (floors). M11 `String()` renders the plain
form (H2 pins, growth test). M12 the range check reads only the stored
exponent, admitting `1e1000` (B5). T3, T6 and M5–M7 are written for the H3
option the user chooses (B3).

### Exit criterion

In R4, R4B and R5, for every in-range Decimal read from a resource with an
exponent, `toString()` is in the String form both FHIRPath texts give, equals
the Quantity's value text, and, when its written places are within the bound,
reads back through `toDecimal()` to an equal value of the same precision;
outside the range it answers as decided for H3. `String()` and everything
reading it are unchanged. `make check` green, T1–T6 green, M1–M12 killed,
battery differences classified.

### Out of scope

FP-11 (negative zero), FP-9 (the decimal grammar), FP-12 and FP-15 (a
quotient's places), FP-6 (exponents past int32).

## 3. Adversarial round 1 (Codex, 2026-12-25)

| # | Finding | Severity | Resolution |
|---|---|---|---|
| A1 | H3 (empty out of range) contradicts the singleton rule of 2.0.0 and 3.0.0; `1e-1001` is held as a Decimal and `convertsToString()` is true today | high | **Accepted as a decision for the user** (H3, §4): options (a)/(b)/(c), (b) unbounded output from bytes of input |
| A2 | `0e-1001`, `10e-1001` are in range after clamping yet `precision()` is 1001; `(1.50 * 2)` renders `3` with precision 2: T2 and the exit criterion promised too much | high | **Accepted**: T2 limited to written places within the bound; clamped and computed cases added to T1 |
| A3 | T3 contradicted H2 (Quantity writes `-0e-3` as `0.000 'mg'`); resource `007.50` is read as absent, so it cannot catch M8; `NewDecimal(".5")` keeps `.5` | high | **Accepted**: negative zero rendered as the Quantity does (H1); `007.50` and `.5` through `NewDecimal`; exit criterion narrowed to resource values with an exponent |
| A4 | Changing `String()` changes collection limits: with limit 1, `1e999` rejected but its 1000-digit expansion accepted (`measureValue` charges `len(value.String())`) | high | **Accepted**: `String()` unchanged (H2), the rendering lives in `toString()`; growth test T6, M11 |
| A5 | The battery comparator equates `15.0`/`15` and `1.5e20`/`1.5e2` (`trimZeros`); fhirpath.js answers by input mode; the harness supports R4 and R5 only | high | **Accepted**: T5 compares byte for byte, records the input mode, states the R4/R5 coverage |
| A6 | T4 could pass unchanged or jointly wrong outputs; test the Go string helpers and `trace()`; `join()` is defined over Strings | medium | **Accepted**: expected text from raw digits by a test-only function, only changed valid rewrites count, H2 pins; `join()` recorded as an extension |

## 3b. Adversarial round 2 (Codex, 2026-12-25)

A4 and A5 resolved; R4, R4B and R5 probes identical.

| # | Finding | Severity | Resolution |
|---|---|---|---|
| B1 | T2 still covered every T1 value: `(1.50 * 2)` reads back with precision 0, `.5` fails `toDecimal()`, `1e5000` is out of range | high | **Accepted**: T2 limited to in-range resource values with an exponent and places within the bound |
| B2 | T3 included `-0.0` (Decimal `-0.0`, Quantity `0.0 'mg'`); comparing two empties with `=` gives empty | high | **Accepted**: T3 for exponent inputs only, compared in Go; empties asserted one by one |
| B3 | H3's option (a) hard-coded into acceptance; scope it to exponent inputs; an API System.Quantity out of range renders in full | high | **Accepted**: H3 scoped to exponent inputs, tests and M5–M7 follow the option chosen; the System.Quantity asymmetry recorded as a follow-up |
| B4 | R5 corpus validity ambiguous (SPEC-5); expectations must come from the original token | medium | **Accepted**: R4/R4B regex for every release, stated; expected text from the original token |
| B5 | No boundary mutation: an exponent-only check admits `1e1000` | medium | **Accepted**: T6 boundary cases `1e999`/`1e1000`/`1e-1000`/`1e-1001`, M12 |

## 3c. Adversarial round 3 (Codex, 2026-12-25) — did not converge

B1, B2, B4 resolved; B3, B5 in part.

| # | Finding | Severity | Proposed resolution |
|---|---|---|---|
| C1 | T6's "returns at once" conflicts with H3 (b): `1e2147483647` would render 2 GiB; the sweep (`conformance/decimal_beyond_bound_sweep_test.go:29`) caps allocations at 1 MiB for `1e5000000` | high | Under (b): exact rendering tested on a bounded input (`1e-5000`), the extreme inputs timed only through `convertsToString()`, and the sweep's bound revisited. Under (a)/(c): T6 as written |
| C2 | The mutation exit criterion is unattainable as written: under (b) M5, M7 and M12 produce required behaviour; under (c) M6 and M7 do | medium | The mutation set is fixed per option: (a) M1–M12; (b) M5, M7, M12 replaced by a truncated-rendering mutant and an empty-out-of-range mutant; (c) M6, M7 replaced by "out-of-range renders the plain form" and "out-of-range empty" |
| C3 | Existing pins must migrate: `conformance/decimal_beyond_bound_test.go:355` keeps `0e2000.toString()` as written (in range after `ReadDecimal`, so `0` under H1 in every option); lines 290–302 pin option (c), decided by plan 010 (#236, "its text as written", as Java answers) | medium | `0e2000` → `0` with a citation; lines 290–302 kept under (c), rewritten under (a)/(b), and plan 010's decision recorded as kept or reversed |

C3 changes the reading of H3: option (c) is plan 010's recorded decision
(#236), which predates the rule that the text decides where it is explicit.

## 4. User decisions (2026-12-25)

- **H3: option (c).** A Decimal written with an exponent and outside the
  engine's range keeps its text in `toString()` (`1e1000`, `1e-1001`), and
  `convertsToString()` stays true: plan 010's decision (#236) is kept, and the
  existing pins (`conformance/decimal_beyond_bound_test.go:290-302`) stay.
  Recorded in CONFORMANCE.md as a deviation from the String form with its
  reason (beyond the engine's bound, a value is held as written; its plain
  form is unbounded in size).
- **Round 3 closed without a fourth round**, C1–C3 applied for option (c):
  - C1: T6 as written — out of range, `toString()` returns the text at once;
    the sweep's 1 MiB bound is unchanged and must still pass.
  - C2: the mutation set for (c) is M1–M5, M8–M12, plus M6' (an out-of-range
    value renders the plain form; tried on `1e-5000`) and M7' (an out-of-range
    value gives an empty `toString()`), replacing M6 and M7. Under (c), T3
    asserts out-of-range results one by one: the Decimal keeps its text, the
    FHIR Quantity is empty (as today).
  - C3: `0e2000.toString()` is `0` (in range after `ReadDecimal`, H1), its pin
    at `conformance/decimal_beyond_bound_test.go:355` migrated with a citation
    of the 2.0.0/3.0.0 String form.
- **Plan approved** with these; where sections differ, the later one governs.

## 5. Implementation (Sonnet, 2026-12-25)

**Engine.** `types.Decimal.StringForm()` (`types/decimal.go`): a Decimal whose
text has `e`/`E` and is within `InDecimalRange` writes `plainDecimalText` of its
value; anything else writes `String()`. `plainDecimalText` (`types/quantity.go`)
is the one function `Quantity.valueText` and `StringForm` share. Only
`funcs/conversion.go` (`fnToString`, the Decimal branch) calls it;
`Decimal.String()`, `join()`, `trace()`, the API rendering and the growth
measure are unchanged (H2).

**Migrated pin.** `conformance/decimal_beyond_bound_test.go`,
`TestAZeroWrittenBeyondTheBoundIsAZero`: `0e2000.toString()` is `0`, citing the
2.0.0 and 3.0.0 String form. Lines 290-302 (option (c): the text out of range)
are untouched and pass. A second old pin, `decimal_settings_test.go`
(`component[1].value.toString()`, `1e2`), is now `100` under the same citation.

**Tests.**

| T | Where | What |
|---|---|---|
| T1, T2, T3, T6 | `conformance/decimal_tostring_exponent_test.go` | 23 exponent rows (plus 5 controls) in R4, R4B, R5 through `toString()`/`convertsToString()`; H2 pins (`String()`, `Collection.String()`, `EvaluateToStrings`, `join()`); round trip (`toDecimal()`, regex, `precision()`); Quantity agreement in Go and out-of-range one by one (Decimal keeps its text, FHIR Quantity empty); boundary `1e999`/`1e1000`/`1e-1000`/`1e-1001` and `1e-20000000`, `1e2147483647`, `1e5000000` under 1 s and 1 MiB |
| H2 | `decimal_tostring_exponent_test.go` (root) | `trace()` logs `1.5e2`; growth floor of a `1e999` root is its text (limit 1: `toString().toChars()` fails) |
| T4 | `corpusdiff/decimal_tostring_exponent_test.go` | (round 1: plus the original exponent tokens, below) every distinct decimal of the pinned official examples (389 in R4, 396 in R4B, 411 in R5; all of them, so no sampling), up to five scale-preserving rewrites each (`e-<scale>`, `E`, `e+0`, `E-0`, shifted mantissa), expected text from the raw digits by a test-only function; 1905/1940/2011 rewrites floors; `FHIRPATH_CORPUS_REQUIRED=1` fails where the packages are missing. Duration 5 s, peak RSS 575 MB (the test binary with the three models; the corpus itself is read file by file) |
| T5 | `difftest/decimal_exponent_tostring_test.go` | the battery's `toString()` rows (now 62: components 24-26 added), expected text by hand from the digits, byte for byte (R4 and R5) |

T5 three-engine run (`go run . -battery <the 62 toString rows> -jobs 2`, validator
6.10.2, fhirpath.js 5.2.0, 2m50s). The harness compares through
`threeWayValue` (zeros trimmed), which hides the differences that matter here,
so the raw answers were printed for every row (a scratch copy of the harness)
and compared byte for byte with this engine's: all three equal on 4 rows,
fhirpath.js's equal on 34 in all, the validator's on 10 in all (the 6 beyond
the 4 are the out-of-range and no-exponent texts: `1e-1001`, `1e-2147483648`,
the 1.000...-with-1001-zeros text), neither's on 22 (`1E-17`: Java `1E-17`, JS
`1e-17`; `1.0e0`: `1.0e0`, `1`; `0e-3`: `0e-3`, `0`; `2.5e-20`: both `2.5e-20`).
The earlier count of 44 exact matches was under the harness's normalisation and
is withdrawn. Recorded in `docs/upstream-findings.md` (JAVA-23, JS-16) and
CONFORMANCE.md.

**Mutations** (scratch copy, `-failfast`, the targeted suites only):

| # | Mutant | Killed by |
|---|---|---|
| M1 | `StringForm` returns the text | T1 |
| M2 | render with `decimals.Format` | T1 |
| M3 | one place too many | T1 |
| M4 | drop the sign | T1 |
| M5 | render in full below 100,000 digits | T6 |
| M6' | out of range renders plain (up to 5000 digits, `1e-5000`) | T6 |
| M7' | out of range gives an empty `toString()` | T3, T6 |
| M8 | rewrite texts without an exponent | T1 (`007.50`, `.5` through `NewDecimal`) |
| M9 | `valueText` diverges from the Decimal rule | T3 |
| M10 | the corpus rewrite leaves the text unchanged | T4 floors |
| M11 | `String()` renders the plain form | H2 pins, growth test |
| M12 | the range check reads only the stored exponent | T6 (`1e1000`) |
| M13 | an expected answer of the T5 table off by a place | T5 |

13/13 killed. M5 and M6' use a bounded threshold, since the real unbounded
render of `1e2147483647` would allocate 2 GiB.

**Records.** CONFORMANCE.md ("`toString()` of a Decimal written with an
exponent", the option (c) deviation and `join()`), `docs/upstream-findings.md`
(FP-14 fixed, FP-36 follow-up, JAVA-23, JS-16), plan 014's out-of-scope pointer.

### Code review round 1 (Codex, 2026-12-25)

| # | Finding | Resolution |
|---|---|---|
| 1 (medium) | The three-engine count (44 exact fhirpath.js matches) came from the harness's normalisation | **Accepted**: raw answers compared byte for byte, 62 rows: fhirpath.js 34, validator 10, neither 22; counts regenerated in §5 (above), CONFORMANCE.md and upstream-findings (JS-16) |
| 2 (medium) | Records overstated | **Accepted**: JAVA-23 qualified by engine and version (validator 6.10.2's `'1.5e2'.toDecimal()` is a Decimal, JAVA-8, so it round-trips there); CONFORMANCE.md limits the precision/round-trip guarantee to unclamped inputs (`0e-1001`: precision 1001, read back 1000); JS-16 names the Quantity's scale-preserving rule as this engine's chosen one |
| 3 (medium) | T1 called `StringForm()` directly: a mutant canonicalising text in `fnToString` survived | **Accepted**: `toString()` and `convertsToString()` through the engine on roots (`eval.NewContextForRoot`) and variables built by `NewDecimal`, `ReadDecimal`, `MustDecimal`, for the API controls (`007.50`, `.5`, `150`, `-0.0`) and every exponent row |
| 4 (medium) | T4 skipped the original exponent tokens (3 per release) | **Accepted**: each is evaluated directly, expected text from its raw digits and exponent (`expectedPlainExp`, hand cases included). `-short` takes 100 distinct decimals without an exponent and always every exponent token (files holding one found by a byte scan, a regular expression cost minutes under `-race`). Measured: full 5.0 s (race 24.3 s), `-short` 2.6 s (race 12.8 s); peak RSS about 570 MB (680 MB with `-race`); floors 386/393/408 plain, 3 exponent, 1908/1943/2014 evaluations (short: 100 and 400) |
| 5 (low) | T5 did not tie rows to versions; the growth test did not bound the floor | **Accepted**: unique (expression, version) pairs and both versions present for each expression; 5 characters fit the `1e999` root's floor and 6 do not |
| Rejected | An API Decimal pointer (`&d`) as a root gives an empty `toString()` and false `convertsToString()` | **Rejected for this plan**: it predates 039 and affects every value type behind a pointer, not only Decimal; recorded as FP-37 in `docs/upstream-findings.md`, not changed here |

**Mutations after round 1** (M1-M5, M6', M7', M8-M13 rerun, plus M14 `fnToString`
canonicalises text without an exponent (`007.50` to `7.50`, `.5` to `0.5`; killed
by the engine route of T1, also in the variant that spares `-0.0`), M15 the
corpus skips the original exponent tokens (T4 floor), M16 an R5 row replaced by
an R4 one (T5 uniqueness), M17 a Decimal root charged 1 byte (growth test)):
17/17 killed.

### Code review round 2 (Codex, 2026-12-25)

Findings 1-3 and 5 of round 1 confirmed fixed; the FP-37 rejection (API
pointers, predates 039, every value type) upheld.

| # | Finding | Resolution |
|---|---|---|
| 1 (medium) | In `-short` mode (the one `make check` runs) a mutant skipping the original-exponent-token loop passed: 485/485/484 evaluations still met the floor | **Accepted**: in every mode the test asserts the original exponent tokens evaluated equal the ones collected and reach the per-release floor (3, as measured). M18 (skip that loop, run with `-short`) now fails; M10 and M15 rerun, killed. Mutations 18/18 |


### Code review round 3 (Codex, 2026-12-25) — did not converge

- **Open, medium (confirmed by reading `corpusdiff/decimal_tostring_exponent_test.go:258-271`):**
  `originals` counts loop iterations, not evaluations, so a mutant that guards
  only `check(...)` (one token evaluated per release) passes in `-short` and
  full mode. Proposed fix: record the distinct original tokens inside `check`,
  after evaluation, and compare that set with the collected tokens.
- **Open, low:** lowering the floor from 3 to 2 passes (all three tokens are
  still evaluated); the exact token set of the fix above closes it. The
  corpus expectation helper returns `0e-1001` verbatim while the decoder
  clamps it; it matters only if the corpus ever holds such a token.
- Fixed: skipping, truncating or halving the original-token loop fails in
  both modes. No medium+ production issue in the rest of the diff.

### Code review round 3 (Codex, 2026-12-25) — did not converge; fixed without a fourth round (user decision 2026-12-25)

| # | Finding | Resolution |
|---|---|---|
| 1 (medium) | `originals` counted loop iterations: guarding only `check(...)` evaluated one token per release and passed | **Fixed**: `check` records each original token in a set right after its evaluation succeeds; the set must equal the collected one, in every mode |
| 2 (low) | Lowering the floor from 3 to 2 passed | **Fixed**: the number of original exponent tokens per release is pinned as an exact count (3), not a minimum |
| 3 (low) | The corpus helper returned `0e-1001` verbatim while the decoder clamps it | **Fixed**: `expectedPlainExp` follows `ReadDecimal` (a zero past `DecimalDigits` at the bound, `normalizedZero`; places past the bound all zeros removed, `withinScale`); unit-tested on `0e-1001`, `10e-1001`, `1e-1001`, `0e2000` |

Mutants that survived before, now killed: M19 (only the first original token is
checked), M20 (count 3 to 2), M21 (helper verbatim), with M10, M15 and M18 rerun:
21/21 killed in all.


# 029: UCUM year and month variants against calendar durations (FP-34)

## 1. Prior review (2026-12-02)

**Finding.** FP-34, from code review round 2 of plan 028. Equality treats only
UCUM `a` and `mo` as the year and month that never equal a calendar duration
(`aboveWeek`, `types/quantity.go`). `a_j`, `a_g`, `a_t`, `mo_j`, `mo_g` and
`mo_s` convert, so `1 'a_j' = 365.25 days` is true.

**Specification**, FHIRPath 3.0.0 (`conformance/testdata/spec-cases/.spec/fhirpath-3.0.0.txt`):

- Lines 441–455: the calendar duration table relates `year` to `1 'a'` and
  `month` to `1 'mo'` by `~`, and week down to millisecond by `=`. "The table
  above defines the equality/equivalence relationship between calendar and
  definite duration quantities." No other UCUM year or month is named.
- Line 1807: "calendar durations and definite quantity durations above seconds
  are considered unequal", with the example `1 year = 1 'a'`.
- Lines 1818–1830: the conversion table names only `'a'`, `'mo'`, `'d'`,
  `'wk'`, `'h'`, `'min'` and `'s'`.

**gofhir/server:** nothing on it.

**Three engines.** The probe has 95 expressions × R4/R5, now in
`difftest/batteries/quantity-exact-equality`; the run is in scratchpad
`probe029/out.txt`. It compares `=` both ways, `|`, `<` and `~` between the six
variants and calendar days, hours and keywords, plus `a`, `mo`, `10.d` and
`wk` as controls.

| Pair | This engine | fhirpath.js 5.2.0 | Java 6.10.2 |
|---|---|---|---|
| `1 'a_j' = 365.25 days` (and `a_g`, `a_t`, `mo_j`, `mo_g`, `mo_s` with their days, `a_j` with 8766 hours) | true, `\|` 1 | true, `\|` 1 | true, `\|` 1 |
| `1 'a_j' = 1 year`, `1 'mo_j' = 1 month` | empty, `\|` 2 | empty, `\|` 2 | empty; `<` and `~` an error |
| `1 'a' = 365.25 days` | empty, `\|` 2 | empty, `\|` 2 | true, `\|` 1 |
| `1 'mo' = 4 weeks` | empty, `\|` 2 | empty, `\|` 2 | false, `\|` 2 |

**Decision.** Following the three-engine rule, the engines agree on the six
variants, so this engine keeps its answer. The text names only `'a'` and
`'mo'`, so it does not contradict them. Where Java alone differs (`a` and
`mo`), this engine follows fhirpath.js and the text, as decided in plan 028
round 1.

Consequence: `=` is not transitive across `a`, `a_j` and days, as in
fhirpath.js. The equality key stays correct: all three share a key, and
`stored.Equal` decides.

## 2. Change

There is no engine change. The increment pins and documents the behavior:

- seven truth cases in `types/quantity_exact_test.go`, citing the measurement;
- 91 new battery expressions;
- the README classification;
- a `CONFORMANCE.md` paragraph;
- FP-34 closed.

No production code changes, so no mutations or code review are needed beyond
the tests' own run.

## 3. Validation

- **Battery:** the extended run gives 530 cases (scratchpad `battery029.txt`).
  The new rows either agree in all three engines or differ in Java alone, on
  `a`/`mo` and on the keyword errors. No row moves the classes 028 recorded.
- **Truth cases:** the seven pass in `TestUnchangedTruthsStayAsTheyAre`. They
  check `=` both ways and the order, `checkOrder` included.

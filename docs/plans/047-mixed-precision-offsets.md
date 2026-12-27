# 047 — DateTimes of mixed precision at different offsets (FP-19)

Status: approved by the user on 2026-12-27, with round 3's five findings applied
and no fourth round (§5). Implemented (§6); code review round 1 applied (§7), round 2 converged (§8).

## 1. Prior review

**Today.** Two DateTimes written at different offsets compare as the instants
they start at (`compareTemporal`, `types/temporal_compare.go`; #181), also when
one is less precise. So `@2020-01-01T10+02:00 < @2020-01-01T08:59:59Z` is true,
though 08:59:59Z is 10:59:59 at +02:00, within that hour.

**Specification.** 2.0.0 and 3.0.0 say the same:
- Equality: "considering each precision in order, beginning with years (or hours
  for time values), and respecting timezone offsets […] If one input has a value
  for the precision and the other does not, the comparison stops and the result
  is empty".
- Comparison: "If one value is specified to a different level of precision than
  the other, the result is empty (`{ }`)".
- "both values are converted to a common timezone offset. The timezone offset to
  use is an implementation decision."
- Equivalence: "if the input values have different levels of precision, the
  result is `false`".

Comparing start instants reads a missing minute as zero, which no sentence
allows. Where the offsets differ by whole hours the text settles the answer
at either of them, or at any other that keeps the hour's edges (D1). Where they differ by a part of an hour, an hour has
no exact form at the other offset, so the choice of the common one matters, and
the text leaves it to us.

**References** (batteries `probe047`, `probe047b`, R5, 2026-12-27; validator
6.10.2; fhirpath.js 5.2.0 under `TZ=UTC`, which the battery sets and its answers
depend on). The validator raises an error on `=` and `~` in every
row.

| Pair | Today | fhirpath.js | Validator | This plan |
|---|---|---|---|---|
| `10+02:00 = 08:59:59Z` | false | empty | error | empty |
| `10+02:00 < 08:59:59Z` | true | empty | true | empty |
| `10+05:30 = 04:45Z` | false | empty | error | empty |
| `10+05:30 < 04:45Z` | true | false | true | empty |
| `10+05:30 > 04:29Z` | true | true | true | true |
| `10+05:30 = 05:15Z` | false | false | error | empty |
| `10+05:30 < 05:15Z` | true | true | true | empty |
| `10+05:30 < 05:30Z` | true | true | true | true |

Whole-hour offsets: fhirpath.js follows the text. Part-hour offsets: it is not
consistent with itself (`10+05:30 = 04:45Z` empty and `<` false, `04:45Z <
10+05:30` true). From 05:00Z to 05:29Z both references order the pair, and this
plan does not follow them: 05:15Z is 10:45 at +05:30, within the hour 10.

The CQL references, Java 5.4.0 and cql-execution 3.3.2, answer null for
`@2020-01-01T10+05:30 < @2020-01-01T04:45Z` (plan 020, row 9) and convert the
finer value to the coarser one's offset in every row measured there.

**gofhir/server (frozen).** Uses this library to compare; nothing to take.

## 2. Plan

**D1. The common offset is that of the less precise value.** At different
precisions, the finer value is re-expressed at the coarser one's offset and the
two compare precision by precision; equal as far as both go is unknown. It always
converts exactly: the finer value has the components to move, the coarser one
stays as written. It is also the rule this engine already has for a
placed day (`compareCoarsePlaced`, plan 020), so one rule covers every precision.
It is the interpretation chosen, not one the text dictates: any other
common offset gives the same answers as long as it keeps the coarser value's
edges: for an hour, one that differs from its offset by whole hours; for a
minute, every one. The sentence on
ordering, "if one value is specified to a different level of precision than the
other, the result is empty", could be read as always empty; this engine reads it
with the one before it, "comparing the values at each precision, beginning with
years", at one offset already (`now() > @1974-12-25` is true), and keeps that.
Consequence, between an hour, a minute and a second: whichever value is less is
said only when it holds for every time the coarser value may stand for, given a
complete date (`@2020T10+02:00`, a time with no month or day, is read as January
1, today and after). The finer
span lies within the coarser one or outside it, never across its edge, since
offsets are whole minutes. Leap seconds are outside this guarantee (D4). Nor does
it extend to a day placed by a caller's
default against an hour whose offset differs by part of an hour: that hour can
straddle midnight, and plan 020 compares its start. Unchanged here.

**D2. At the same precision nothing changes.** Two values at different offsets,
to the hour or finer, compare as start instants (coarser ones, placed by a
default, compare by spans: plan 020): `10+05:30 = 11+06:30` true, `10+05:30 > 04Z` true.
There is no missing precision, so the text's rule for one does not apply. The
hours `10+05:30` and `04Z` do overlap by half, so D1's guarantee does not hold
here; this is a reference-compatibility exception, kept on purpose: both
references agree, and #181 left the reading by spans (up to 1.14.1) for it.

**D3. `~`** stays false for different precisions. `!~`, `!=` follow.

**D4. Leap second: as at one offset.** `at` converts a value held past a leap
second as the second before it, so it stays in its minute. `23:59-03:00` against
`02:59:60Z` becomes empty, as `23:59Z` against `23:59:60Z` is today; and
`2017-01-01T00:00-03:00 > 2017-01-01T02:59:60Z` goes from empty to true, and
against `02:59:60.500Z` from false to true, as `00:00Z > 23:59:60.500Z` is today:
the leap second was written before that minute. Against the same minute's
`lowBoundary()`, a value to the millisecond, the answer stays false, today and
after, at one offset and at two: at one precision the leap second is held as the
second after it (FP-20).
For the same reason the leap second equals the second after it, `|` keeps only
the first of the two, and `min()` and `sort()` over the union depend on which:
today at one offset `(23:59Z | 23:59:60Z | 00:00:00Z).min()` is empty and with the
last two swapped `23:59Z`. With `combine()`, which keeps the three, both orders
give empty, and `sort()` an error. D4 brings this to different offsets, where
start instants hid it. The
alternative, keeping instants for a leap second only, would answer one question in
two ways. FP-20 stays open and gains this case; it is not fixed here.

**Code.** `compareTemporal` only: the block for different offsets keeps the
instants for one precision, and otherwise re-expresses the finer value with `at`
and falls through to the shared walk. No new function, no API change.

**Reach.** Changes: `=`, `!=`, `<`, `<=`, `>`, `>=`; `min()` and `max()` over
two items now unordered, empty (over more, empty unless one item orders against
every other); `sort()`, an error there, as at one offset;
`=` between collections. gofhir/cql through `Compare` and `EqualTemporal`, towards
its references' answers. Does not change, and is pinned as such: `~`, `in`,
`contains`, `|`, `distinct()`, which hold the pair as two values before and after
(temporals have no hash key, and `DateTime.Equal`'s fast path asks for one
precision); `difference()` and `duration()`, which use `inUTC`.

**Migration.** Both ways: true or false to empty for a less precise value against
one inside its span at another offset; and in the leap-second case of D4 empty to
true, or false to true with a fraction, so a filter can admit an item it left out. `where(when > @2020-01-01T10+02:00)` drops such an item, and `sort()`
over such a pair is an error, as they already are at one offset. A FHIR dateTime
with a time carries its seconds, so stored values do not reach this by themselves;
literals do, and computed values: `effective.lowBoundary(10) < issued`, and a
value placed by a caller's default offset.

### Tests
1. `datetime_offset_test.go`: the three rows that pin the old rule move, with the
   sentence they follow (`10+05:30 = 11:30+06:30`, `10+05:30 < 05:29Z`,
   `10:30+05:30 = 05:00:30Z`). The rest of the table does not.
2. `types/default_offset_oracle_test.go`: D8 joins the oracle table (the CQL
   references answer null) and its own test goes.
3. New `conformance/mixed_precision_offset_test.go`, R4, R4B, R5 and no model:
   the table above, both directions, the edges of the hour (first and last
   minute, the ones outside), minute against second, a day, month and year
   crossed by the conversion, offsets of +14:00 and -14:00 (starts more than a
   day apart), years 0001 and 9999, `lowBoundary(10)` over a resource,
   `min()`, `max()` and `sort()`; the leap second, whole and with a fraction, in
   both operand orders, and its permutations both under `|` (two items reach the
   aggregate) and under `combine()` (three do), as known behaviour (FP-20), with separate expectations for
   `min()`, empty, and `max()`, `03:00:00Z`, which orders against each; a time
   with no month or day, `@2020T10+02:00`; as controls, unchanged, `~`, `in`, `|`,
   `distinct()`, `contains`, `difference()` (1 hour from `10+05:30` to `05:15Z`) and
   `duration()` (0). `in` and `contains` scan at any length; `EqualityIndex` is reached
   by `combine().distinct()` over more than 32 distinct items, to which the test
   adds an alias at another offset and one precision, removed, and a finer value
   inside an hour, kept.
4. Property, in `types`, against an oracle that does not use the production
   conversion: for a coarser hour or minute and a finer minute or second, build the
   coarser span [start, end) in UTC as minutes from the epoch, computed by the
   test. The finer value before it, after it or unknown inside it is the expected
   three-way sign, in both operand orders. Pairs are generated inside, touching
   each edge and outside, over all whole-minute offsets from -14:00 to +14:00,
   part-hour ones among them; the test asserts that each class was reached.
   Leap seconds are left to test 3.
5. Battery `difftest/batteries/cross-offset-precision` gains the rows above (three TSV
   fields; the expected answers live in test 3, written by hand).
6. Mutations: keep the start instants; convert to the finer one's offset; convert
   to UTC; swap the operands of the conversion; ignore the leap second; apply the
   rule at the same precision; keep the start instants when the local readings,
   as written, are more than 24 hours apart (`02T04+14:00` against `01T00:59-14:00`:
   27 h by the clock, 59 min in time; by elapsed time it would be equivalent). Each must die.

### Records
CONFORMANCE.md, the row "Comparing temporals written at two different offsets":
rewritten for the two cases, with the rows where both references order the pair
and this engine does not. FP-19 closed; FP-20 gains
D4's case. fhirpath.js's inconsistency recorded as a
JS finding.

### Exit criterion
`make check` rc 0; the battery's differences all classified; the mutants dead.

## 3. Adversarial round 1 (Codex, 2026-12-27)

Each reproduced on the engine and on a prototype (`gprobe041`, `gproto047`).

| # | Severity | Finding | Decision |
|---|---|---|---|
| 1 | high | The text mandates neither D1 nor D2; ordering could be read as always empty | accepted: D1 stated as an interpretation, with the reason |
| 2 | high | The guarantee fails at the same precision (D2), and for a placed day against an hour that straddles midnight | accepted: scoped to hour, minute and second; D2 kept as a stated exception, since both references agree on it; the placed day is plan 020's, unchanged |
| 3 | high | D4 makes `min()` and `sort()` over a leap second depend on the order | reproduced; kept: it is today's answer at one offset (FP-20), now the same at two. Documented and tested, both migration directions |
| 4 | medium | "Reach" listed operators that do not change, and `indexOf`, which takes strings | accepted: rewritten; the unchanged ones become controls |
| 5 | medium | Resource data reaches it through `lowBoundary(10)` and default offsets | accepted: migration and test |
| 6 | medium | The property was wrong at the span's edge and reused precision-changing shifts; a mutant past 24 hours survived | accepted: independent oracle, mutant and case added |

## 4. Adversarial round 2 (Codex, 2026-12-27)

Its oracle for test 4 passed 241,920 comparisons on a prototype and killed the
mutants, but for the one corrected in row 2.

| # | Severity | Finding | Decision |
|---|---|---|---|
| 1 | high | With a fractional leap second D4 turns false into true, outside D1's guarantee and missing from the migration | reproduced; kept, as it is today's answer at one offset; excluded from the guarantee, documented, tested |
| 2 | high | The 24-hour mutant, by elapsed time, is equivalent and cannot die | accepted: defined over the local readings |
| 3 | medium | Not every whole-hour offset keeps a part-hour value's edges | accepted: exact condition stated |
| 4 | medium | The order dependence comes from `union()` dropping one of two equal items, not from the aggregates | reproduced; accepted: explained, both constructions tested |
| 5 | medium | `in` never reaches the index | verified in `types/collection.go`; accepted: `distinct()` instead |

## 5. Adversarial round 3 (Codex, 2026-12-27): not converged

None questions the rule (D1–D4) or the code to write; all are about what the plan
states or tests. The user approved the plan with the five applied, and chose D1
for part-hour offsets too, where both references order `10+05:30` and `05:15Z`.

| # | Severity | Finding | Applied |
|---|---|---|---|
| 1 | medium | D1's guarantee needs a complete date: `@2020T10+02:00`, a time with no month or day, is read as January 1 | scope the guarantee to complete dates; pin the case |
| 2 | medium | §1 still says "whatever the common offset", and does not name the timezone of the fhirpath.js results (its answer depends on it; the battery sets UTC) | use D1's condition; label the results `TZ=UTC` |
| 3 | medium | "Reach" says `max()` is empty over D4's three items; it is `03:00:00Z`, which compares with each | scope to two items; separate expectations for `min()` and `max()` |
| 4 | low | D2 also covers, as written, two days placed at different offsets, which are compared by spans | "at hour precision or finer" |
| 5 | low | `contains`, `difference()` and `duration()` are named as pinned and missing from test 3 | add them |

## 6. Implementation (Sonnet, 2026-12-27)

- Production: `compareTemporal`, one block. `make check` rc 0.
- Red before the change: the three moved rows, D8 of the CQL oracle, the span
  property and eight conformance tests. `Unchanged` and `DistinctOverTheIndex`
  are controls.
- The seven mutants of test 6 die. "Swap the operands" was read as returning the
  converted pair in reverse order. Ignoring the leap second is caught by
  the new conformance tests, and by `TestCoarsePlacedValueAgainstALeapSecond` when
  it is dropped inside `at`.
- Battery `cross-offset-precision`, 26 rows (13 expressions, R4 and R5), plus
  `10+05:30 < 04:31Z` apart: every answer is the one written in the plan. The
  references answer as the table of §1 says.

## 7. Code review round 1 (Codex, 2026-12-27)

No production defect. 5 mutants of its own survived the new tests.

| # | Severity | Finding | Fix |
|---|---|---|---|
| 1 | medium | No test placed an hour by a default offset | `TestMixedPrecisionWithADefaultOffset` |
| 2 | medium | `lowBoundary(10)` returning empty passed | its value is asserted first |
| 3 | medium | Counts hid which item `distinct()` kept and in what order `sort()` answered | the values are asserted |
| 4 | medium | `@2020T10+02:00` cited the text for this engine's reading of January 1 | relabelled |
| 5 | low | CONFORMANCE.md's guarantee omitted leap seconds; validator's `=` | reworded |
| 6 | low | FP-19 in the present tense; the scope of the leap mutant in §6 | reworded |
| 7 | low | A sort fixture had lost its premise (`05:00Z`, now `05:30Z`); three descriptions without the precision | fixed |
| 8 | low | New comments in English | translated |

After the fixes the twelve mutants, the plan's seven and Codex's five, die.
`make check` stopped at rc 2: `corpusdiff` passed its 600 s limit with the machine
at a load of 35 to 50 from other work; no test gave a wrong answer. Its steps up to
there passed, and the two left, run apart with `-race` and a limit of 30 minutes,
pass: `corpusdiff` in 924 s, `difftest` in 8 s.

## 8. Code review round 2 (Codex, 2026-12-27): converged

Nothing of medium severity or higher; the five mutants of round 1 die. Five low
findings, applied: the claim on fhirpath.js at one precision excludes leap seconds,
which it does not equal to the second after; the sort fixture is the leap-second
trio of D4, which needs the check of every pair; the default-offset test asserts
the error in both directions; FP-19 gives the CQL answer for `<` only; FP-20 says
`min()` over the union.

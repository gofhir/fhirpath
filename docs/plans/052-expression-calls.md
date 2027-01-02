# 052 — The functions an expression calls (#320), and escapes in identifiers

Status: approved by the user 2027-01-01; implemented, reviewed, `make check` rc 0; merges with the PR of #320.

## 1. Prior review

**Need.** gofhir/validator must report an expression that calls a function a
specification bars. HL7 Tools IG 1.3.1, conf-1, as #320 quotes it: no `resolve()`,
`elementDefinition()`, `slice()` or `conformsTo()`, "nor any functions defined for the
Type Factory and the General Service API", which are called on `%factory` and `%server`.
`Expression` holds the tree and nothing public says what it calls. gofhir/validator's
session says it is not urgent.

**A defect found on the way.** 2.0.0 and 3.0.0, Identifiers: "FHIRPath escape
sequences for strings also work for delimited identifiers." This engine only removes the
backticks (`stripBackticks` and `stripDelimiters`, `eval/evaluator.go`; `strings.Trim`
and `ReplaceAll`, `analyze.go`), so `` `\u0072esolve`() `` is an unknown function.
fhirpath.js 5.2.0 was run on 2027-01-01: it decodes a function (`` `\u0065mpty`() ``)
and a member (`` `\u0061ctive` ``), but looks up ``%`\u0061` `` as a variable named
`\u0061`, against the text. The HL7 validator was not run. `Calls()` must name the
function that evaluation calls, so the two go together.

**Other implementations of `Calls()`.** None was looked for.

## 2. Plan

**D1. Escapes are decoded in every delimited identifier**: members, functions, variables
(before `%ext-` and `%vs-` are looked up) and type specifiers, in evaluation and in
`Analyze`, by the routine strings already use (`unquoteString`), once per token. Every
place that reads an identifier's text goes through one helper; the review lists them:
`eval/plan.go` (member, type specifier, variable, function, type arguments),
`eval/evaluator.go` (the visitor's same five) and `analyze.go` (eight). A qualified name is
split by the tree, not at the dots of its text: a delimited part may hold one. A name with
no backslash keeps its value.

**D2. The API.**

```go
// Call is a function call as an expression writes it.
type Call struct {
	// Name is the function's name, its delimiters removed and its escapes decoded.
	Name string
	// Receivers are the variables the expression writes, without "%", that the input of
	// the call may come from, each once, in the order they appear. It can name one the
	// input does not come from. It omits none, save what a registered function does to
	// the context by itself, which an expression does not show. Empty when there is none.
	Receivers []string
}

// Calls returns the function calls e writes, at any depth, in source order, those that an
// evaluation would skip among them. The slices are the caller's.
func (e *Expression) Calls() []Call
```

`Receivers` is a list where #320 sketches one string: in `(%a | %b).f()` and
`iif(c, %a, %b).f()` the input may come from either. It speaks of the variables **written
in the expression**; what a function reads from the context by itself, `resolve()` the
contained resources, or a registered one a variable it reads or sets, is not in the tree, and the doc comment
says so. Source order is the position of the function's name.

**D3. One rule, which does not ask what each function does.** What an expression may come
from is:
- every variable written in it, at any depth, arguments included;
- and, if it reads the scope it is in, `$this`, `$total`, or a member or a call with nothing
  on its left, what that scope may come from.

The input of `left.f()` is what `left` may come from; that of a bare `f()`, what its scope
may. The scope of an argument, of `left.f(…)` and of a bare `f(…)` alike, is the input of `f`
**and** the scope the call is in; for `repeat`, `repeatAll` and `aggregate`, which feed on what they return, the
variables written in their arguments too. At the root the scope comes from none.

**D4. `%x` also stands for what any `defineVariable('x', …)` of the expression may come
from**, its input and its arguments, wherever it is written. One whose name is no literal
stands for every variable. Definitions that refer to one another are followed, whatever their order,
until a whole round adds nothing; the sets hold only variables written, so that ends.

**D5. What the rule gives up.** `%a.where(%flag).read()` says a and flag, though only a can
be; `%a.select(%b.combine($this.first()))` says a and b for `first`, where only a can be. A
caller that bars `read` on `%server` would also report `Patient.where(%server.x()).read()`.
The caller decides whether that matters: `read` is no function of FHIRPath, so such a report
is wrong only where the caller registers a `read` of its own. Telling them apart takes a table of every function's scope
and result; rounds 1 and 2 each found it wrong, in `sort`, a nested `aggregate` and any
function the caller replaces. It can be narrowed later without changing the API.

**D6.** Nothing is evaluated and the registry is not read: a call to a function that does
not exist is listed.

**Cost.** One pass over the tree to collect the variables, one more to follow them where a call
is written, and rounds over the definitions alone, at most one more than
there are of them. The sets have a bit for each distinct variable, so a call costs their number too;
a set of definitions is kept only for a variable that one names. Measured on deep nesting
and on a long union before the review.

**Code.** `calls.go` in the root package, over the tree `Analyze` reads; the identifier
helper in `eval`.

**Migration.** A delimited identifier with a backslash now names what the text says. No
other expression changes.

### Tests
1. #320's acceptance table, whole. Its row for `%a.select(iif(true, $this.resolve(), 1))`
   names a receiver only for `select`; by the issue's own definition `iif` and `resolve`
   are on a too, and the test says so.
2. Exact calls and receivers, in order, for each clause of D3 and D4 and for every
   counterexample of rounds 1 and 2, with repeated names, branches that evaluation skips,
   unknown functions, a `defineVariable` that no scope reaches, a bare
   `aggregate($total.probe(), %seed)` and definitions written in the reverse order of their
   use.
3. None omitted: each variable holds a value of its own, a registered `probe()` records the
   input it is given, and the variable that value belongs to is in `Receivers`. Over
   generated expressions that nest every function of the registry that takes an expression,
   `sort` and nested `aggregate` among them.
4. Over the official suite, the spec cases and the core packages' constraints: each function
   a recording registry sees looked up is in `Calls()`.
5. Escapes: each sequence of the String section, a surrogate pair, a backtick and a dot, in
   a member, a function, a variable and a type. Expected values from the text. A lone
   surrogate reads as it does in a string today.
6. Concurrent `Calls()` and evaluation under `-race`.
7. Mutants: names not decoded; the left side's arguments left out; an argument's scope
   without the input, or without the outer scope; `repeat` and `aggregate` without their
   arguments; `$total` as a literal; a definition not followed, or followed once; a name
   that is no literal ignored; a receiver repeated; order by visit and not by position.

**Exit criterion.** `make check` rc 0; the mutants dead; an example in the docs.

## 3. Round 1 (Codex): 4 high, 3 medium
Counterexamples run on 6cc13b0 (2027-01-01): `%a.select(%b.combine($this.first()))` is
`[b, a]`; `%a.where(%flag)` is `[a]`; `%a.defineVariable('x', %b) | %x` ends in "undefined
variable", and `%a.defineVariable('x', %b) = %x` does not. Accepted: the scope table (D3),
results apart from scope (D4), bindings (D5), the inventory of D1, exact assertions, the
cost. Accepted in part: a flag for an unknown origin. What a registered function reads by
itself is documented, since the flag would be set on every call after one and say nothing
of the expression. No comparable API was searched for.

## 4. Round 2 (Codex): 3 high, 2 medium, 1 low
Traced in `eval/plan.go` and `eval/evaluator.go`, not run. The three high ones are `sort`'s
scope, functions the caller replaces, and the `$total` of a nested `aggregate`'s initial
value: all accepted, and answered by D3, which replaces the table of scopes and the list of
what each function returns. Of the medium ones, receivers that cannot be are accepted as D5
says; the examples that could not kill a mutant are replaced by exact lists. The low one, to
ship members and types apart, is rejected: the text says it of every delimited identifier
and the helper is one.

## 5. Round 3 (Codex): 1 high, 2 medium, 1 low
No written variable is omitted by the rule itself. The high one, a registered function that
sets a variable with `Context.SetVariable`, is outside the expression: the promise is
narrowed in D2, not the rule. Accepted: the bare call (D3), definitions in any order (D4, the
cost), D5's claim on `read`. The acceptance row of `select` was already in test 1; the issue
is told of it.

## 6. Implementation
Mutants, run on 2027-01-01 with the code unchanged passing: 26 of 27 killed. One needed a test that
was missing, an escaped type given to a custom function with `TypeArgs`. The survivor, a set of
receivers not copied before the definitions are added to it, is equivalent: the definitions are
already followed through one another, so a set shared by two calls ends the same.

## 7. Code review round 1 (Codex): 2 high, 4 medium, 1 low

| Finding | Resolution |
|---|---|
| A definition set for every variable: 10,000 distinct ones, 87 MB | Accepted: kept only for those defined, and nothing is followed where there is no call |
| ``1 is `System.Integer` `` is true, one identifier read as two | Confirmed, and so on main with the dot written as such: older than this change, a follow-up |
| ``Patient.`contact.id` `` passes `Analyze` and evaluates to empty | The same, and the same follow-up |
| Nested `repeat()` scans its variables at each level | Measured, 250 levels in 0.2 ms: kept |
| The type name is read for every call, type or not | Older than this change, which does not add to it: apart |
| The lone surrogate's test takes its value from the decoder | Accepted: U+FFFD, written |
| The documentation's example bars `select` | Accepted |

The mutants, run again with four more for these corrections: 29 of 31 killed. The two that survive
give the same answer: the one of §6, and a definition set kept for every variable again, which only
takes more memory where there is a call (15 MB and not 11 for 4,000 variables).

## 8. Code review round 2 (Codex): 2 medium, 2 low, all accepted
The set of the definitions whose name is no literal is followed once a round and not once a
variable. The memory test, which every mutant of the sets passed where a call is written, counts
allocations instead. "One pass" and the documentation's promise say exactly what they cover.

The mutants, run again on 2027-01-02: 32 of 33 killed, one of them by a case added for it (a variable
defined by its name and by a computed one); `receivers-aliased` gives the same answers.

## 9. Code review round 3 (Codex): converged, 1 low
No omitted receiver, early exit nor change through a shared set. Rejected: testing the sharing on a
`callWalker` in place of counting the allocations of `Calls()`. What a caller pays is the property; a
change that made it pay one more allocation per variable is one the test should show.

`make check`, with `-race`, rc 0 on 2027-01-02.

## 10. Brought up to date with v1.17.1
#324 reads the text of a type into one buffer, and this change reads the same text decoding its
escapes. `eval.QualifiedName` does both, and `internal/treetext`, which #324 added, goes. Its test and
that of the cost of a long type name hold on the one that stays; a mutant that copies the name at each
level is added.

On that code, 2027-01-02: mutants 33 of 34 killed (`receivers-aliased` gives the same answers);
`make check`, with `-race`, rc 0. Then brought up to #327, with the affected tests. This adjustment is
later than the three reviews.

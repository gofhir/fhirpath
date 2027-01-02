# 050 — What `htmlChecks()` answers on a string (#248)

Status: approved by the user 2027-01-01 with option B; implemented 2027-01-02. **Today's answer is kept.**

## 1. Prior review

**Today.** `fnHTMLChecks` (`funcs/fhir_definitions.go`) hands the caller's checker a
single value of type `xhtml`, FHIR `string` or System String. #195 chose it because
fhirpath.js and the HL7 validator both check a string. #248 asks for empty.

**The function's page.**
- R4 and R4B: "When invoked on an xhtml element returns true if the rules around HTML
  usage are met, and false if they are not. The return value is undefined ( null ) on any
  other kind of element." R5: "The return value is empty on any other kind of element, or
  a collection of xhtml elements." By these a string is empty.
- R6 build, not published: "If invoked on items of type 'string', the contents of the
  string are parsed as the content of a div and the function returns false if the string
  does not parse as valid HTML or fails the rules around HTML usage."

**What HL7 publishes that calls it.** Every `StructureDefinition` of the packages
installed here was scanned (2027-01-01). Apart from narratives, one constraint calls it:
`xhtml-ext-1`, severity error, expression `htmlChecks()`, on `Extension.value[x]` of
`rendering-xhtml`, **whose type is `string`**. It is in `hl7.fhir.uv.extensions` and its
R4 package at 5.3.0, 5.4.0 and 5.4.1, and its R5 package at 5.3.0 and 5.4.1. Its text begins: "The XHTML contained here
SHALL abide by the same constraints as narrative."

**HL7's suite for R5**: `htmlTest02` and `03` ask for true and false on a `valueString`.

**Other implementations.** fhirpath.js 5.2.0, read: checks `xhtml`, System String, FHIR
`string` and the types derived from it, `code` among them. HL7 validator: checks a
string, a `code` is empty (measured for #195, not run again).

## 2. Decision for the user

- **A. Follow the function's page**, as #248 asks: both of its examples would answer what
  R4, R4B and R5 say. Then `xhtml-ext-1` is never true, and a constraint is a "condition that
  must evaluate to true", so a validator that applies those versions of the extension would
  report its valid content as an error.
- **B. Keep today's answer** (recommended), and close #248 as decided.

The rule is that the published text decides. Here two published HL7 texts contradict each
other: the page, and a constraint that has no meaning under it. The rest of HL7's
material, the suite and R6's build, sides with the constraint. So the references decide,
and they check a string.

The constraint and the suite are about a FHIR `string` **element**. For a literal,
`'<b>x</b>'.htmlChecks()`, the evidence is R6's build and the two references alone.

What B does not give: the checker receives the text alone and is not told whether it is a
`div` or a div's content, which R6 tells apart. Recorded, not changed here. A `code`
stays empty: the references differ and the page says empty.

## 3. Work under B: tests and records, no production change

1. `rendering-xhtml`'s constraint over an extension with a good and a bad `valueString`,
   with the real R4, R4B and R5 models and with none, each passed by name (`evaluateIn`
   takes any version but "r5" for R4): the checker's verdict, and an error without one.
2. The checker is asked once, with the exact text, for a `div` and for `""`; not at all
   for an absent, null or extension-only `div`, a `code`, a `markdown`, a complex element,
   two items. Each case states the number of input items, the calls and their arguments.
   Without a model a `code` reads as a string and is asked about, which has its own case.
3. CONFORMANCE.md: the paragraph on `htmlChecks()` gains the constraint as the reason.
   The comment of `fnHTMLChecks` too. The count of failures of its
   R5 table is checked against the known-failures files.
4. Mutants: drop `string`; drop System String; admit `code`; ask for two items; ask for
   an absent `div`.
5. Comment on #248 with this evidence and close it, with the user's approval. A possible
   observation to HL7 on the contradiction, also the user's to decide.

**Exit criterion.** `make check` rc 0; the mutants dead.

## 4. Round 1 (Codex): 2 high, 3 medium, all accepted
- `xhtml-ext-1`, missed by a scan of the core packages alone: it reverses the
  recommendation. Verified in the package, and the scan widened.
- Calling B "R6's behaviour" overstated it: corrected in §2.
- Real models for the three versions, payloads and call counts: §3. The suite's known
  failures do not change under B.

## 5. Round 2 (Codex): 1 high, 3 medium, 1 low
Rejected, the high one: the test it found in conflict with B was the reviewer's own, left in
the review copy by round 1; the repository has none. The others accepted: A's benefit and the
literal (§2), the model-free `code`, what each case states (§3), the count in the table.

## 6. Implementation and code review
Tests and records only. Seven mutants killed: the five of §3, `markdown` admitted, and an
empty text dropped; the unchanged code passes.

Round 1 (Codex): no production change found, as intended; 2 medium, 4 low, all accepted. The
extension now sits on a string, its context, with markup that is really barred; results are
compared by value, since an empty string prints as an empty collection does; the missing
checker's error is told from any other.

Round 2 (Codex) converged: 3 low, all on how the tests compare, accepted.

`make check` rc 0 on 2027-01-02, and the seven mutants killed again with the final tests.

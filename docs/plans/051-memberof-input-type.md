# 051 — `memberOf()` tells the service what the input is (#294)

Status: approved by the user 2027-01-01; implemented, reviewed, `make check` rc 0; merges with the PR of #294.

## 1. Prior review

**Today** (probed on 6cc13b0, 2027-01-01, with the R5 model and with none).
`fnMemberOf` (`funcs/fhir.go`) passes `extractCodeValue(item)` to
`TerminologyService.MemberOf`: a map of whichever of `system`, `code`, `version`,
`display`, `coding` and `text` the value has.

| Input | With a model: type, map | Without |
|---|---|---|
| `status` (code) | `code`, `{code}` | `String`, the same |
| `implicitRules` (uri) | `uri`, `{code}` | `String`, the same |
| Coding with a code alone | `Coding`, `{code}`, as a bare code | **`Object`**, the same |
| CodeableConcept with codings | `CodeableConcept`, `{coding}` | the same |
| CodeableConcept with text alone | `CodeableConcept`, `{text}` | **`Object`**, the same |
| Identifier | `Identifier`, `{system}` | the same |
| Quantity | `Quantity`, `{system, code}`, as a Coding | the same |
| Quantity with `system` and `code`, no `value` | `Quantity`, as above | **`Coding`** |
| Reference with a `display` | `Reference`, `{display}` | `Object`, the same |
| Reference without, a component, boolean, an Observation | not asked, **false** | the same |
| code with only an extension | `code`, not asked, **false** | `Object`, the same |
| **Coding with code `"2020"`** | `{system}`, **the code is lost** | the same |

The last row is a defect #294 does not name. A Coding's fields are read with no type, so
text that looks like a date is a Date and is dropped. `subsumes()` reads them the same way
(`stringField`): `{"system":"s","code":"2020"}` does not subsume itself, `[]` and not
`true`, while `T1` does. FHIR types `Coding.code` as `code`, a string.

`coding` is a `[]map[string]interface{}`, which no comment says. `subsumes()` and
`subsumedBy()` pass the same maps, only for a Coding or a CodeableConcept by type.

**Specification.** R4 and R4B: "When invoked on a code-valued element, returns true if
the code is a member of the given valueset. When invoked on a concept-valued element,
returns true if any code in the concept is a member of the given valueset. When invoked
on a string, returns true if the string is equal to a code in the valueset, so long as
the valueset only contains one codesystem." R5 says the same of "a single" one of each, and
empty when "the input is empty or has more than one value". For an input of another type no
version gives an answer, and none says it is empty. Empty is this plan's reading: what the
text leaves undefined is unknown, and false would assert that it is not a member. The same
page maps `string`, `uri`, `code`, `oid`, `id`, `uuid`, `markdown` and `base64Binary` to
System.String.

**Other implementations.**
- fhirpath.js 5.2.0, read, not run (`getCodedType`, `src/terminologies.js`): a
  CodeableConcept, a Coding, a FHIR `code` or a System String is asked about; any other
  input is empty. A Coding with no system is not validated, and is empty. By its types a FHIR `string` or `uri` is none of these, which the text's
  "on a string" contradicts for `string`.
- HL7 validator 7.0.10, as #294 reports its measurements: a bare code is looked up by
  its code alone; a Coding with no system is a member only when the system can be
  inferred. Not run again here.
- gofhir/validator's adapter, read: it takes `coding`, `system` and `code` from the map
  and ignores other keys. It asserts `coding` as `[]any`, so it answers false for every
  CodeableConcept: gofhir/validator#205, theirs to fix.

**Published constraints.** In the R4, R4B, R5 and R6-snapshot core packages only two call
`memberOf()`: `exs-1`, on `ExampleScenario.instance.structureType`, a Coding, and `opd-3`, on
`OperationDefinition.parameter.type`, a `code` in R5 and a `uri` in R6.

## 2. Plan

**D1. Fields are read with `ObjectValue.ReadString`**, which the engine already has for "a
version that looks like a date": `system`, `code`, `version`, `display` and `text`, in a
Coding and in a concept's codings. It replaces `stringField` too, so `subsumes()`,
`subsumedBy()` and the URL that `checkModifiers()` compares are read right, and `stringField`
goes. Without a model, a bare code `"2020"` still reads as a Date, as everywhere in the
engine: known loss.

**D2. With a model in the context, a `"type"` key** holds `Type()` of the value, which is what
`is` and `ofType()` go by: `"Coding"`, `"CodeableConcept"`, a primitive's, `"code"`,
`"uri"`, …, or `"String"` for a System String. It is the type the engine reads, **not a
promise that a model declared it**: under a path the model does not know it is guessed from
the fields, and the doc comment says so. **With no model there is no `"type"`**, typed by the
caller or not: there nearly every type is a guess.

**D3. With a model, what reaches the service** is a value the engine holds as a String, whatever
its FHIR type (`canonical`, `url` and `xhtml` too, which the page's mapping does not name), a
Coding or a CodeableConcept, or a type the model derives from these two. Anything else, a Quantity, an Identifier, a Reference, a CodeableReference, a boolean,
is empty and nothing is asked. No list of primitive types is written.

**D4. Without a model, what is asked about today still is**: a String, and any object that has
one of the keys, a string in it or, for `coding`, any item, whatever its `Type()`, an Identifier with a `system` among them (one call,
`{system}`). What is not asked about is empty, not false. One more question follows from D1: `{"code":"2020"}` alone gave an empty
map, false without asking, and now gives its code.

**D5. No value, no question**: a primitive with only an extension is empty. With a model,
a Coding or a CodeableConcept with none of the keys is passed with its `"type"` alone, so
the service decides.

**D6. The shape is documented** on `eval.TerminologyService`: each key with its Go type,
`coding` included, and when `"type"` is missing. The outer map has `type`, `system`, `code`,
`version`, `display`, `coding` and `text`; each map in `coding` has `system`, `code` and
`version`, as today, and no `"type"`. For a concept of two codings:

```go
map[string]interface{}{
	"type":   "CodeableConcept",
	"coding": []map[string]interface{}{{"system": "s", "code": "2020"}, {"code": "T10"}},
	"text":   "2020",
}
```
 `eval.Subsumer` refers to it, and its
maps gain the key.

**Out of scope, to be recorded.** R4 and R4B: "If the valueset in this case contains more
than one codesystem, an error is thrown"; R5 makes it empty. Only the service knows, and
the engine turns every error of the service into empty. It needs an error of its own in
the interface: a separate decision.

**Code.** `extractCodeValue` and `fnMemberOf` in `funcs/fhir.go`; `stringField`'s callers in
`funcs/fhir_definitions.go`; the doc comments in `eval/evaluator.go`.

**Migration.** With a model, `memberOf()` of an Identifier, a Quantity or a Reference with a
`display` goes from the service's answer to empty. False becomes empty for a boolean, or a backbone
element or a resource with none of the keys, so `.not()` of it is empty and no longer true. A Coding whose code looks like a
date gains its code. A service that compares the whole map sees one more key.

**The consumer.** That a service applies #294's rules with the key is its own test, in
gofhir/validator#205. Its session is told the shape when this is released.

### Tests (the real R4, R4B and R5 models, and none)
1. One table of fixtures: JSON, path, and for each configuration the exact map, the answer
   and the number of calls. Every row of §1, and a literal, a FHIR string, a `markdown`, a
   `canonical`, a `base64Binary`, a CodeableReference and its `concept`, `exs-1`'s and
   `opd-3`'s elements. A `canonical` is one call with `"type":"canonical"`. A Coding with only an
   extension is one call with `{"type":"Coding"}` under a model, and none without.
2. The same JSON, `{"system","code"}`, where the model declares a Coding, where it declares a
   Quantity, under a path it does not know, and typed by the caller without a model.
3. Date-like text, one field at a time: `system`, `code`, `version` and `display` of a Coding;
   `text` of a concept; `system`, `code` and `version` of its second coding. Expected values from the JSON.
4. `subsumes()` and `subsumedBy()`: equal date-like codes; unequal ones, and unequal
   date-like systems, with both maps the Subsumer is given, in both directions.
   `checkModifiers()` with a URL that looks like a date.
5. A custom model with a type derived from Coding.
6. Error from the service, several items, no service: as before. A value set that is no URI: an error before R5, as before, and empty in
   R5, now without asking the service (§6).
7. An example that compiles, showing a service reading every key.
8. Mutants: no type; the type sent without a model; a Coding typed as code; an Identifier let
   through; an `Object` not asked about; `coding` of another Go type; false in place of
   empty; each field read untyped, one mutant each.

**Exit criterion.** `make check` rc 0; the mutants dead.

## 3. Round 1 (Codex): 4 high, 3 medium
Checked with a probe and in the code. Accepted: the lost code (D1), the guessed type (D2),
eligibility by the model (D3), the table by exact JSON, the claim on fhirpath.js. Accepted
in part: the multi-system error is real and recorded, not done here; the consumer's tests
belong to gofhir/validator. fhirpath.js is read, not run: asking it needs a terminology
server.

## 4. Round 2 (Codex): 4 high, 2 medium, 1 low, all accepted
Checked in the code and the packages: what `"type"` promises (D2), `base64Binary` (D3), the
question D1 adds (D4), the types of `exs-1` and `opd-3`, which this plan had wrong,
`ReadString` in place of a new reader (D1), a fixture for each row and field (tests), R5's
sentence and the claim on fhirpath.js (§1).

## 5. Round 3 (Codex): 4 medium, 1 low, all accepted
All on what the text left to guess: what is asked about without a model (D4), the keys of the
nested maps (D6), which Strings (D3), a fixture for the call with the type alone, and the
resource of the table.

## Implementation
Mutants, run on 2027-01-01 with the code unchanged passing: 23 of 23 killed. They cover the type key with
and without a model, every field read by its JSON type, the inputs that are not asked about, and
empty instead of false.

## 6. Code review round 1 (Codex): 1 high, 4 medium, 2 low

| Finding | Resolution |
|---|---|
| Without a model, `subsumes()` of a Coding with only an id gives the service two nils | Accepted: empty, and no question |
| `ReadString` drops a string with a lone surrogate, except through a cache | Accepted: it decodes as every other reader does |
| A type derived from Coding is refused by `subsumes()` and `subsumedBy()` | Accepted |
| R5 asks the service about a value set that is no URI | Accepted: "the return value is empty" |
| `checkModifiers()` splits at commas in R4 and R4B too | Confirmed, older than this change and apart from #294: a follow-up |
| The several items' test does not count the questions | Accepted |
| Internal comments in English | Accepted |

The mutants, run again with seven more for these corrections: 30 of 30 killed.

## 7. Code review round 2 (Codex): 2 medium, 3 low, all accepted
A `%` in a value set's query that escapes nothing makes it no URI (RFC 3986, 2.1); `net/url` does
not look there. A CodeableConcept is read as one even under a model that derives it from Coding.
The derived types' test checks what the service is given; a code that is a number has its test.

The mutants, run again with the two new ones on 2027-01-02: 32 of 32 killed.

## 8. Code review round 3 (Codex): 2 medium, 2 low, all accepted
Not converged, and the third is the last: the user decided on 2027-01-02 to correct them without a
fourth round. What follows a `|` is the canonical's version and is not read as part of the URI, which
refused `https://example.org:8443|1` (so did main) and `http://e/v?x=y|100%` (round 2's correction
did); an invalid escape is refused wherever it is, `urn:example:%zz` among them. The service is shown
to receive the text as written. D4 says what `coding` needs without a model.

The mutants on the final code (2027-01-02): 34 of 34 killed.

`make check`, with `-race`, rc 0 on 2027-01-02, before the change was brought up to v1.17.1.
Run again on v1.17.1 (9749f4a): rc 0, 2027-01-02.

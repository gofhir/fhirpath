# 046 — `'0'` as a unit (FP-51): waits for gofhir/ucum

## Prior review

FP-51 recorded that `0 '7' ~ 0 '0'` is true and the reverse false. It is wider:
`=` depends on the direction too (`0 '1' = 5 '0'` true, `5 '0' = 0 '1'` false),
and so does any unit with a zero factor (`0 'g' ~ 0 '0.g'`).

**Cause.** The unit `'0'` is worth zero, so a value converts from it (to 0) and
not to it ("division by zero in unit expression"). `Quantity.Equivalent` and
`Equal` convert the right operand to the left one's unit, or fail.

**Specification.** UCUM §8: "A positive integer number may appear in place of a
simple unit symbol. Only a pure string of decimal digits ('0'–'9') is interpreted
as a number"; and of those digit strings, "are interpreted as positive integer
numbers". Its grammar (Exhibit 1) says otherwise: `<factor>` is `<digits>`, and
`<digit>` includes `0`. UCUM contradicts itself, so the code's validity is open:
- read by §8, `'0'` is an invalid unit, and FHIRPath's answer is `=` empty and
  `~` false (2.0.0; plan 044), in both directions;
- read by the grammar, it is a unit worth zero, and a comparison should still not
  depend on the direction: `0 '1'` and `5 '0'` are both 0 in the unit `'1'`.
Today's answers follow neither.

**Whose it is.** gofhir/ucum accepts it: `Validate` of `0`, `00`, `0.g`, `g/0` and
`1/0` returns no error in v4.3.0, which this engine uses, and in v4.6.0, the
latest; its README documents a zero factor as well formed, failing only when made
canonical, and Ucum-java 1.0.10 does the same (reported by the ucum session,
which ran it). Whether to reject the code is the library's decision, pending with
the user. If it does, this engine answers as §8 asks with no change; if it keeps
it, the direction is this engine's to fix. A check of the code here, before
that, would be a workaround.

**References.** Probe `probe046` (11 expressions, R5): fhirpath.js 5.2.0 and the
validator 6.10.2 accept `'0'` too, and answer alike in both directions. They
part ways elsewhere: `5 '0' = 0 '1'` is false in fhirpath.js and true in the
validator, `1 '0' ~ 2 '0'` likewise, and `(5 '0').toQuantity('1')` is `5 '1'`
in fhirpath.js.

## Decision

- No production code changes until gofhir/ucum decides. Reported to its session
  (2026-12-27), which holds it for the user's decision; recorded as UC-2. FP-51
  stays open, waiting for it.
- `conformance/zero_unit_test.go` pins today's answers as a known loss, each with
  the one §8 gives, in R4, R4B, R5 and without a model; it fails when the answer
  changes, by either route, and its rows move then. Positive integers are pinned as
  units, equal in both directions.
- In data the case is all but impossible: no unit in use is a bare zero.

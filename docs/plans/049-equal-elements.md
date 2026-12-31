# 049 — Two objects by their elements, and jsonparser v1.1.2 (#289)

Branch `feat/equal-elements`, from d52e50c.

## Problem

1. `ObjectValue.Equal` takes two FHIR Quantities as quantities since #275, so `1 g` equals `1000 mg` and `<1 g`. That is FHIRPath's rule. CQL compares two values of a model by their elements (CQL 1.5.3, Appendix B, Equal, tuple types), and gofhir/cql takes the equality of its elements from here (gofhir/cql#198). Outside this package it can only be written by reading the object again, with other rules: two `unit` strings that read as one instant were equal, and `23000000000000000000` and `23000000000000000000.0` were not.
2. jsonparser v1.1.1 reads some numbers past int64 as another integer: `23000000000000000000` is `4553255926290448384`.

## Design

1. `func (o *ObjectValue) EqualElements(other *ObjectValue) bool`: what `Equal` asks first, `equalJSON`. `Equal` calls it; no answer of `Equal` changes.
2. jsonparser v1.1.2 in the four modules. It also closes GO-2026-4514, which this engine does not reach.

## Tests

- `types/equal_elements_test.go`: the pairs by hand, both ways and beside `Equal`; and every pair of 143 objects held to `=` over the two wrapped in an object that is no quantity.
- `types/number_past_int64_test.go`: the borders of int64 and the numbers v1.1.1 read wrongly. Fails with v1.1.1.

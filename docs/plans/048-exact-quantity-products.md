# 048 — A Quantity by a Quantity, exact (FP-39, #314)

Branch `fix/exact-quantity-products`, from a2987ab.

## Problem

`*` and `/` between two quantities, neither in `'1'`, go through float64 in `internal/ucum.combine`:

| Expression | main | Exact |
|---|---|---|
| `0.1 'mg' * 0.2 'h'` | `0.020000000000000004 'mg.h'` | `0.02 'mg.h'` |
| `(0.1 'mg' * 0.2 'h') = 0.02 'mg.h'` | false | true |
| `0.7 'g' / 0.1 'mg'` | `6999.999999999999 '1'` | `7000 '1'` |
| `9007199254740993 'mg' * 1 'h'` | `9007199254740992 'mg.h'` | `9007199254740993 'mg.h'` |
| `1 'm' / 3 'cm'` | `33.333333333333336 '1'` | `33.3333333333333333 '1'` |

## Text

FHIRPath N1, Decimal: "represents real values in the range (-10^28+1)/10^8 to (10^28-1)/10^8 with a step size of 10^-8". Multiplication and Division: "the resulting quantity will have the appropriate unit".

## Design

1. The unit of the result is still the library's: `Multiply` or `Divide` of the values 1 and 1. The library also refuses there the codes it does not know.
2. The factor is exact: the canonical value (`CanonicalRat`) of 1 left unit times, or over, that of 1 right unit, over that of 1 unit of the result. No code is written by joining the two.
3. The value is the product or quotient of the two decimals and the factor, in rationals.
4. It is written as the engine writes the others: exact where it ends within `ExactPlaces`, at its natural scale; a quotient that does not end at `DivisionPlaces` (16), as `/` of Decimals and of a Quantity by a number (which keep 16 places for a small one too, and may write 0); a product that does not end, whose factor repeats, at `RepeatingPlaces` (34), as a conversion. Either takes more places when it is small, to keep 16 significant digits: `2 '[IU]' / 1 'mmol/L'` is 3.32E-24, and 16 places made it 0 (found comparing 53 by 53 units with main).
5. The unit and the factor of a pair are found once and held under the bound of `factors`.
6. A result out of the range the engine holds, above or below, reads as empty; a value float64 could not hold and a decimal does now has an answer.

The special units (`Cel`, `[pH]`) and calendar durations are still refused, now where the factor is found.

## Out of scope

Units: the result has the one main gives for values of ordinary magnitude. For an extreme one main could change to canonical units, as `1e155 'cm' * 1e155 'cm'` in `m2`; now the unit depends on the units alone, and it is `cm2`. The scale of a computed quantity keeps dropping its trailing zeros, as main does.

## Tests

Written by hand from the table and the text, before the fix; a property against `big.Rat` over generated decimals and unit pairs, with the factors of the pairs written by hand; `(a * b) / b = a` and `a * b = b * a`; the range, both ways; concurrency under `-race`; a benchmark against main. Every change of an answer over the existing batteries is explained by the table.

## Known limits

- The library chooses the unit from the values 1 and 1 and, as it documents, gives canonical units when the value in the operands' own is beyond float64. That takes a factor between the units around 10^308 or more: `ym30` by `pm30` (10^360), `ym70` by `am70`. The result is then in canonical units, and is empty if its value there is below 10^-1000: `1e-200 'ym70' * 1 'am70'`, `1e-100 'ym30' * 1 'pm30'`. main chose by the values: it answered those two, and `0 'm140'` for `1 'ym70' * 1 'am70'`. No unit in use has such powers.
- An exponent over 1000 (`1 'm999' * 1 'm2'`) gives a code the library does not read back, as on main.

## Code review

Round 1 (Codex) did not converge.

| Finding | Resolution |
|---|---|
| High: `1e-200 'ym70' * 1 'am70'` is empty | Confirmed, a known limit (above): no unit in use has such powers, and main lost the neighbouring values |
| Medium: large factors kept, and a full cache computes the pair again | Memory confirmed: a factor over `maxFactorBits` is not kept. Time: see round 2 |
| Low: `ucum.Divide` by zero panicked, `ucum.Multiply` took `Cel` as linear | Confirmed (callers refuse both before): both are errors, `TestCombinedRefusesWhatHasNoFactor` |
| Low: `(1 'm999' * 1 'm2') / 1 'm2'` is empty | As on main; a known limit |
| Low: CONFORMANCE.md still described a float64 overflow | Corrected |
| Mutants alive: ties to even, annotations, cache bound | Cases added to `types/quantity_products_test.go` and `internal/ucum/combined_test.go` |

Round 2 (Codex) did not converge: no wrong value in 2,312 clinical cases.

| Finding | Resolution |
|---|---|
| High: `1e-100 'ym30' * 1 'pm30'` is empty | The known limit of round 1, from lower powers than recorded; the record corrected |
| Medium: with the cache full, a division checked each unit for a special scale twice | Confirmed, added by round 1's guard: the check is made once, in `combined`. What is left is the price of exact arithmetic on a hostile unit: with the cache full, `[pi]999 / [pi]999` takes about 290 ms, and 185 ms on main. A pair in the cache takes under 1 µs, where main took 4 to 6 µs for ordinary units |
| Low: the test of the size bound depended on the cache not being full | Confirmed: it empties the cache first, and asks that an ordinary factor is kept |

Round 3 (Codex) converged. Low findings, all applied: the record of units for extreme magnitudes and of the threshold (above), and the cache test counts the entries, not the counter. Its times, on a loaded machine: `[pi]999 / [pi]999` with the cache full, 528 ms against 288 ms on main; `mg*h`, 1.04 µs against 9.05 µs. An operand out of range beside a special unit is now reported as out of range; both are empty.

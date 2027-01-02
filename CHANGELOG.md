# Changelog

## [1.18.0](https://github.com/gofhir/fhirpath/compare/v1.17.1...v1.18.0) (2027-01-02)


### Features

* tell the terminology service what memberOf() is given ([#294](https://github.com/gofhir/fhirpath/issues/294)) ([#327](https://github.com/gofhir/fhirpath/issues/327)) ([29987ff](https://github.com/gofhir/fhirpath/commit/29987ffc861923eeccf6d8b1e076604fc2b879f8))
* tell which functions an expression calls ([#320](https://github.com/gofhir/fhirpath/issues/320)) ([#329](https://github.com/gofhir/fhirpath/issues/329)) ([2ef1999](https://github.com/gofhir/fhirpath/commit/2ef199974f5f006f3e4a8c14960f405f1ff0aa79))
* write the unit of a Quantity product and quotient as FHIRPath says ([#319](https://github.com/gofhir/fhirpath/issues/319)) ([#331](https://github.com/gofhir/fhirpath/issues/331)) ([4d7f42a](https://github.com/gofhir/fhirpath/commit/4d7f42a05dfc34cfe8b3db756177a628da0d2cb9))


### Bug Fixes

* update gofhir/ucum to v4.7.0 and answer no wrong zero on logarithmic scales ([#330](https://github.com/gofhir/fhirpath/issues/330)) ([2aa0cb9](https://github.com/gofhir/fhirpath/commit/2aa0cb93bb8ec5e74c33fbc846731ee0dc1fd362))

## [1.17.1](https://github.com/gofhir/fhirpath/compare/v1.17.0...v1.17.1) (2027-01-02)


### Bug Fixes

* bound the nesting and depth of an expression ([#324](https://github.com/gofhir/fhirpath/issues/324)) ([9a93c82](https://github.com/gofhir/fhirpath/commit/9a93c82f72af8817a59b0fcd2c5afa9072cd089d))

## [1.17.0](https://github.com/gofhir/fhirpath/compare/v1.16.9...v1.17.0) (2026-12-31)


### Features

* compare two objects by their elements, and read numbers past int64 correctly ([#318](https://github.com/gofhir/fhirpath/issues/318)) ([edd977c](https://github.com/gofhir/fhirpath/commit/edd977c39051f11cfd8e479825a710bf549c8a09))


### Bug Fixes

* multiply and divide two quantities exactly ([#316](https://github.com/gofhir/fhirpath/issues/316)) ([d52e50c](https://github.com/gofhir/fhirpath/commit/d52e50c98e089d9c06018bdd6815198e6ecbcf56)), closes [#314](https://github.com/gofhir/fhirpath/issues/314)

## [1.16.9](https://github.com/gofhir/fhirpath/compare/v1.16.8...v1.16.9) (2026-12-30)


### Results that change

These fixes change the answers of some expressions. Review any code or tests that depend on exact results before upgrading.

* **With `gofhir/cql`:** do not combine this version with `gofhir/cql` v1.23.3. Since [#275](https://github.com/gofhir/fhirpath/issues/275), two FHIR Quantities are compared by value, so 1 g equals 1000 mg. The index `gofhir/cql` uses for lists of more than 32 values does not know it and can keep both ([gofhir/cql#198](https://github.com/gofhir/cql/issues/198)). Wait for a `gofhir/cql` release that requires `fhirpath` v1.16.9.
* **A FHIR Quantity with neither `code` nor `unit`** has the unit `'1'`. It took the other operand's unit until now, so it was equal to `1 'mg'`. It is still equal to `1`, and its text is now `1 '1'`.
* **DateTimes of different precision written at different offsets** are compared at the offset of the less precise one. `@2020-01-01T10+02:00 < @2020-01-01T08:59:59Z` was true and is now empty. Between two such values, `min()` and `max()` are empty and `sort()` is an error, as they already were at one offset.

### Bug Fixes

* bound collection growth beyond the input with WithMaxCollectionSize ([#242](https://github.com/gofhir/fhirpath/issues/242)) ([#279](https://github.com/gofhir/fhirpath/issues/279)) ([f785427](https://github.com/gofhir/fhirpath/commit/f785427653739198f96006a2b8426b065c71484e))
* compare DateTimes of mixed precision at the coarser one's offset (FP-19) ([#313](https://github.com/gofhir/fhirpath/issues/313)) ([a2987ab](https://github.com/gofhir/fhirpath/commit/a2987ab15b0cce1d0c48fa548f3b84388fa4f328))
* compare nested FHIR Quantities the same way in every position and order without a model (FP-24, FP-25) ([#285](https://github.com/gofhir/fhirpath/issues/285)) ([69a106b](https://github.com/gofhir/fhirpath/commit/69a106bd38e9e1734a177eacbab0e274312ae5cf))
* compare quantities exactly and key them by UCUM canonical form (FP-31, FP-32) ([#277](https://github.com/gofhir/fhirpath/issues/277)) ([38a17bf](https://github.com/gofhir/fhirpath/commit/38a17bf9688e806dc2b7e51fa8d1652b0a15de04))
* compare quantities under ~ as decimals once converted to the less granular unit (FP-45) ([#296](https://github.com/gofhir/fhirpath/issues/296)) ([db43c17](https://github.com/gofhir/fhirpath/commit/db43c17823e56cfda0af66087c2568b7b2d09b3b))
* convert calendar durations and UCUM units exactly where the value ends (FP-42) ([#295](https://github.com/gofhir/fhirpath/issues/295)) ([aacf202](https://github.com/gofhir/fhirpath/commit/aacf202e6addf81d8d2df35d8a0e5793a86f57f5))
* decide in, contains, distinct() and | as = does (FP-28) ([#275](https://github.com/gofhir/fhirpath/issues/275)) ([fa22f03](https://github.com/gofhir/fhirpath/commit/fa22f030eddcc893c5ab2636317947a429ed1211))
* give a FHIR Quantity without a unit the unit '1' ([#274](https://github.com/gofhir/fhirpath/issues/274)) ([3d77dbd](https://github.com/gofhir/fhirpath/commit/3d77dbd8a63f9695a091c7071c21b5f38b6a8778))
* keep FHIR and System Quantities apart in is() and as() (FP-16) ([#287](https://github.com/gofhir/fhirpath/issues/287)) ([e472eba](https://github.com/gofhir/fhirpath/commit/e472eba2f6bea03d5b54ccf2d6324df9f0f2156d))
* keep no FHIR item in ofType(System.Quantity) (FP-35) ([#288](https://github.com/gofhir/fhirpath/issues/288)) ([83b12b4](https://github.com/gofhir/fhirpath/commit/83b12b458f82090b2d51df2c33e9c82b6df90041))
* keep no FHIR primitive in ofType(System.X), as the R6 build reads it ([#290](https://github.com/gofhir/fhirpath/issues/290)) ([c09cad9](https://github.com/gofhir/fhirpath/commit/c09cad903fee0d452f1f0d3d0f31b909e3f77a42))
* leave quantities across a non-rational UCUM unit undecided (FP-33) ([#281](https://github.com/gofhir/fhirpath/issues/281)) ([8c3bda7](https://github.com/gofhir/fhirpath/commit/8c3bda70908dcbc9aff9975b3baa26a40675e1b5))
* pair the items of collections under ~ whatever their order (FP-48, FP-49) ([#311](https://github.com/gofhir/fhirpath/issues/311)) ([f24090b](https://github.com/gofhir/fhirpath/commit/f24090bc5bc641a53a83e229e0b48f01cdbed0c0))
* type a complex value's children under ~ as navigation does ([#272](https://github.com/gofhir/fhirpath/issues/272)) ([2905311](https://github.com/gofhir/fhirpath/commit/2905311d5e8009ec9f2524be05233c690dec68b5)), closes [#263](https://github.com/gofhir/fhirpath/issues/263)
* write a computed decimal at the scale it carries, and keep an exact quotient exact (FP-12, FP-15) ([#293](https://github.com/gofhir/fhirpath/issues/293)) ([34f4212](https://github.com/gofhir/fhirpath/commit/34f42120ce51553283b0dab22509747b13db6655))
* write a decimal read with an exponent in FHIRPath's String form (FP-14) ([#291](https://github.com/gofhir/fhirpath/issues/291)) ([191b571](https://github.com/gofhir/fhirpath/commit/191b571773506eac0015fe49cbc91228ecaf934d))
* write a negated decimal zero without a sign (FP-11) ([#292](https://github.com/gofhir/fhirpath/issues/292)) ([68e419a](https://github.com/gofhir/fhirpath/commit/68e419aac16f15e21de3e7224eab9042b1d13064))

## [1.16.8](https://github.com/gofhir/fhirpath/compare/v1.16.7...v1.16.8) (2026-11-15)


### Bug Fixes

* compare objects the same way in both directions ([#265](https://github.com/gofhir/fhirpath/issues/265)) ([#269](https://github.com/gofhir/fhirpath/issues/269)) ([81a4b67](https://github.com/gofhir/fhirpath/commit/81a4b677877de38cf48b22e9149b2b300ad924ea))
* make object equality transitive ([#271](https://github.com/gofhir/fhirpath/issues/271)) ([579a581](https://github.com/gofhir/fhirpath/commit/579a581fc634c09908c9acd9ef18ed43b01c955f))


### Performance Improvements

* find equal items through a bucket index in set operations ([#243](https://github.com/gofhir/fhirpath/issues/243)) ([#266](https://github.com/gofhir/fhirpath/issues/266)) ([fd9597b](https://github.com/gofhir/fhirpath/commit/fd9597bb997193b5b3f06c63bc2b2e4ddba51d6d))

## [1.16.7](https://github.com/gofhir/fhirpath/compare/v1.16.6...v1.16.7) (2026-11-05)


### Bug Fixes

* decode decimals with the engine's own decoder, on shopspring/decimal v1.6.0 ([#239](https://github.com/gofhir/fhirpath/issues/239)) ([f0d05d5](https://github.com/gofhir/fhirpath/commit/f0d05d55508c6a534d387e28b3350862cc06100c)), closes [#235](https://github.com/gofhir/fhirpath/issues/235)
* give a decimal's exact boundaries however many places it has ([#247](https://github.com/gofhir/fhirpath/issues/247)) ([576cb44](https://github.com/gofhir/fhirpath/commit/576cb440f1f6bd04b3a388d2915b5c3251830a91)), closes [#244](https://github.com/gofhir/fhirpath/issues/244)
* give the same results whatever a program sets in shopspring/decimal ([#245](https://github.com/gofhir/fhirpath/issues/245)) ([36c4026](https://github.com/gofhir/fhirpath/commit/36c4026b5bd2a2f9a4b7e59dcf43eae1144b9281)), closes [#237](https://github.com/gofhir/fhirpath/issues/237)
* keep a FHIR primitive in ofType() by the System type it converts to ([#258](https://github.com/gofhir/fhirpath/issues/258)) ([e577472](https://github.com/gofhir/fhirpath/commit/e57747221962eb745edf50753d014105507f96d1))
* let a model mark abstract types so Analyze stops faulting through them ([#260](https://github.com/gofhir/fhirpath/issues/260)) ([10e8fc5](https://github.com/gofhir/fhirpath/commit/10e8fc5dbfe215e4dccd765b7ab09cade39009ad))
* place a date-precision DateTime at the evaluation offset ([#256](https://github.com/gofhir/fhirpath/issues/256)) ([#261](https://github.com/gofhir/fhirpath/issues/261)) ([68fa7e5](https://github.com/gofhir/fhirpath/commit/68fa7e54e64b5883c183dfe065854c0cea8d37b2))
* read a decimal written with an exponent by its last digit ([#246](https://github.com/gofhir/fhirpath/issues/246)) ([#250](https://github.com/gofhir/fhirpath/issues/250)) ([da80cd9](https://github.com/gofhir/fhirpath/commit/da80cd9e0f983da3deb04d885b1add645375ef76))
* read a FHIR date, dateTime, instant or time by FHIR's form ([#233](https://github.com/gofhir/fhirpath/issues/233)) ([db11c48](https://github.com/gofhir/fhirpath/commit/db11c487a0fbb7948f54b0238206108537ccde91)), closes [#231](https://github.com/gofhir/fhirpath/issues/231)
* read a FHIR decimal beyond DecimalDigits instead of as absent ([#236](https://github.com/gofhir/fhirpath/issues/236)) ([2e1f2b1](https://github.com/gofhir/fhirpath/commit/2e1f2b1663a0c3e4dda573c5942cf01685db60f2)), closes [#232](https://github.com/gofhir/fhirpath/issues/232)
* read a resource's number by JSON's grammar ([#238](https://github.com/gofhir/fhirpath/issues/238)) ([#252](https://github.com/gofhir/fhirpath/issues/252)) ([84be8dc](https://github.com/gofhir/fhirpath/commit/84be8dc4520ba82bdc2706c27e152b6d51774263))
* read an R5 integer64 written as the JSON string FHIR requires ([#251](https://github.com/gofhir/fhirpath/issues/251)) ([#253](https://github.com/gofhir/fhirpath/issues/253)) ([ff874fc](https://github.com/gofhir/fhirpath/commit/ff874fce1025ec7da6eee5d12b33bd55a4de24da))

## [1.16.6](https://github.com/gofhir/fhirpath/compare/v1.16.5...v1.16.6) (2026-10-18)


### Bug Fixes

* answer now(), today() and timeOfDay() from one instant per evaluation ([#226](https://github.com/gofhir/fhirpath/issues/226)) ([0be3c80](https://github.com/gofhir/fhirpath/commit/0be3c80395efaceda8beac440f6f2a69a2c2a47b)), closes [#225](https://github.com/gofhir/fhirpath/issues/225)
* read a choice element only by the suffixes the model allows ([#227](https://github.com/gofhir/fhirpath/issues/227)) ([0cdf188](https://github.com/gofhir/fhirpath/commit/0cdf188c5d2f1f0d9d58d37d41ffab0dc7588c65)), closes [#219](https://github.com/gofhir/fhirpath/issues/219)
* read getExtensionValue(url) as extension(url).value ([#220](https://github.com/gofhir/fhirpath/issues/220)) ([42d50d4](https://github.com/gofhir/fhirpath/commit/42d50d41818e7953420a1db2834baae2d6fdab1f)), closes [#218](https://github.com/gofhir/fhirpath/issues/218)
* type extension(url) items as .extension.where(url = ...) does ([#217](https://github.com/gofhir/fhirpath/issues/217)) ([067c1de](https://github.com/gofhir/fhirpath/commit/067c1de0cfed1630572a7b365c3d2c12340e9fdc)), closes [#214](https://github.com/gofhir/fhirpath/issues/214)

## [1.16.5](https://github.com/gofhir/fhirpath/compare/v1.16.4...v1.16.5) (2026-10-18)


### Bug Fixes

* static analysis gaps and type operators that skip the specifier check ([#211](https://github.com/gofhir/fhirpath/issues/211)) ([97436d1](https://github.com/gofhir/fhirpath/commit/97436d19119d4e648240bcec01003e5b4188a886)), closes [#188](https://github.com/gofhir/fhirpath/issues/188)

## [1.16.4](https://github.com/gofhir/fhirpath/compare/v1.16.3...v1.16.4) (2026-10-18)


### Performance Improvements

* parse with SLL prediction first, falling back to LL ([#209](https://github.com/gofhir/fhirpath/issues/209)) ([461aaa1](https://github.com/gofhir/fhirpath/commit/461aaa190d8812e599a6dc789c10e1a87a339422)), closes [#176](https://github.com/gofhir/fhirpath/issues/176)

## [1.16.3](https://github.com/gofhir/fhirpath/compare/v1.16.2...v1.16.3) (2026-10-18)


### Bug Fixes

* ~ pairs a primitive's value with the element beside it ([#206](https://github.com/gofhir/fhirpath/issues/206)) ([22b7251](https://github.com/gofhir/fhirpath/commit/22b72516c40038704357fc36e510b0f7838d54e4)), closes [#175](https://github.com/gofhir/fhirpath/issues/175)

## [1.16.2](https://github.com/gofhir/fhirpath/compare/v1.16.1...v1.16.2) (2026-10-17)


### Bug Fixes

* memberOf() of more than one item is empty ([#204](https://github.com/gofhir/fhirpath/issues/204)) ([19430bb](https://github.com/gofhir/fhirpath/commit/19430bb793f1ef9d2fa3826984b8fa73ef924f44))

## [1.16.1](https://github.com/gofhir/fhirpath/compare/v1.16.0...v1.16.1) (2026-10-17)


### Bug Fixes

* aggregate() keeps the whole $total and reads init on the outer context, and sum() and avg() take quantities ([#202](https://github.com/gofhir/fhirpath/issues/202)) ([6e2b8ac](https://github.com/gofhir/fhirpath/commit/6e2b8ac66a4d0f4aa88dc8049db57aeaa7f500c2)), closes [#167](https://github.com/gofhir/fhirpath/issues/167)

## [1.16.0](https://github.com/gofhir/fhirpath/compare/v1.15.1...v1.16.0) (2026-10-17)


### Bug Fixes

* conversions as the text has them, toDate and toDateTime take 3.0.0's format, and toLong reads as toInteger ([#200](https://github.com/gofhir/fhirpath/issues/200)) ([ebf2b67](https://github.com/gofhir/fhirpath/commit/ebf2b67e2127f8eeb2536ba1710e47248e636e1d)), closes [#167](https://github.com/gofhir/fhirpath/issues/167)


### Miscellaneous Chores

* release 1.16.0 ([d232ea5](https://github.com/gofhir/fhirpath/commit/d232ea59700ef8ba53af58281543f7a418531714))

## [1.15.1](https://github.com/gofhir/fhirpath/compare/v1.15.0...v1.15.1) (2026-10-16)


### Bug Fixes

* the Math functions refuse what is no number, round quantities, and arithmetic takes the unit the text names ([#197](https://github.com/gofhir/fhirpath/issues/197)) ([74cbcda](https://github.com/gofhir/fhirpath/commit/74cbcdab746f9baf5307adee23b7fd34b18707ae)), closes [#167](https://github.com/gofhir/fhirpath/issues/167)

## [1.15.0](https://github.com/gofhir/fhirpath/compare/v1.14.7...v1.15.0) (2026-10-16)


### Features

* FHIR functions subsumes, subsumedBy, htmlChecks, checkModifiers, elementDefinition and slice, and each FHIR function as its version's page says ([#195](https://github.com/gofhir/fhirpath/issues/195)) ([5a723da](https://github.com/gofhir/fhirpath/commit/5a723dad1a8a2555dffe886ef58b75e9f2db635d))

## [1.14.7](https://github.com/gofhir/fhirpath/compare/v1.14.6...v1.14.7) (2026-10-15)


### Bug Fixes

* combine takes preserveOrder, single of empty is empty, and skip and take refuse a num of several items ([#193](https://github.com/gofhir/fhirpath/issues/193)) ([f2b9dcf](https://github.com/gofhir/fhirpath/commit/f2b9dcf5c275b5c93fea0b08fcfe3c9c6a8ece32)), closes [#167](https://github.com/gofhir/fhirpath/issues/167)

## [1.14.6](https://github.com/gofhir/fhirpath/compare/v1.14.5...v1.14.6) (2026-10-14)


### Bug Fixes

* string functions refuse an argument of several items, read a surrogate pair escape as one character, and trim as both engines do ([#191](https://github.com/gofhir/fhirpath/issues/191)) ([6f0e256](https://github.com/gofhir/fhirpath/commit/6f0e256f74bd5fbdc633a6caf666afc2d56077e4))

## [1.14.5](https://github.com/gofhir/fhirpath/compare/v1.14.4...v1.14.5) (2026-10-14)


### Bug Fixes

* static analysis follows paths as evaluation does, and System.Any is every value ([#189](https://github.com/gofhir/fhirpath/issues/189)) ([68a1ab8](https://github.com/gofhir/fhirpath/commit/68a1ab821f711e1bc9550e3304205871d0f9326f))

## [1.14.4](https://github.com/gofhir/fhirpath/compare/v1.14.3...v1.14.4) (2026-10-14)


### Bug Fixes

* = over collections answers false past an unknown pair, a number compares with a quantity, and in finds a FHIR Quantity ([#186](https://github.com/gofhir/fhirpath/issues/186)) ([547dd31](https://github.com/gofhir/fhirpath/commit/547dd3126ee55f49b96b8a7d801524abe0d496e2))

## [1.14.3](https://github.com/gofhir/fhirpath/compare/v1.14.2...v1.14.3) (2026-10-14)


### Bug Fixes

* a criteria of several items ends where(), exists() and all() with an error, and the existence cases measure three engines ([#183](https://github.com/gofhir/fhirpath/issues/183)) ([0d8de83](https://github.com/gofhir/fhirpath/commit/0d8de83ef2128134bdbaae44ebacffb477c832ac))

## [1.14.2](https://github.com/gofhir/fhirpath/compare/v1.14.1...v1.14.2) (2026-10-14)


### Bug Fixes

* where fhirpath.js and HL7's Java engine agree, answer as they do on offsets, leap seconds, as() and comparable() ([#181](https://github.com/gofhir/fhirpath/issues/181)) ([4f6b85b](https://github.com/gofhir/fhirpath/commit/4f6b85b378b2b7dc0f06f058ac48d09337bd80e3))

## [1.14.1](https://github.com/gofhir/fhirpath/compare/v1.14.0...v1.14.1) (2026-10-14)


### Bug Fixes

* type Resource.id, Element.id and Extension.url by the FHIR type their definitions name ([#178](https://github.com/gofhir/fhirpath/issues/178)) ([fab7ab1](https://github.com/gofhir/fhirpath/commit/fab7ab1ca28644606543e5586e695615d2c2ef88))

## [1.14.0](https://github.com/gofhir/fhirpath/compare/v1.13.6...v1.14.0) (2026-10-13)


### Features

* **difftest:** compare a battery across this engine, fhirpath.js and HL7's Java engine ([#173](https://github.com/gofhir/fhirpath/issues/173)) ([de05b21](https://github.com/gofhir/fhirpath/commit/de05b214f3bbb0e2b217032380c8aee23f44ce87))


### Bug Fixes

* = between complex values finds each child by its key, as fhirpath.js and HL7's Java engine do ([#174](https://github.com/gofhir/fhirpath/issues/174)) ([81a2168](https://github.com/gofhir/fhirpath/commit/81a216869eb03df2ef4f1e0107c2fe6e2d216101))

## [1.13.6](https://github.com/gofhir/fhirpath/compare/v1.13.5...v1.13.6) (2026-10-13)


### Bug Fixes

* date and time arithmetic reads its amount as a decimal, and does not wrap ([#170](https://github.com/gofhir/fhirpath/issues/170)) ([403a0fd](https://github.com/gofhir/fhirpath/commit/403a0fd7e1fa6fd2500c77a93b009a67e13a42b5))
* where the two reference libraries part ways, follow the one the text bears out ([#171](https://github.com/gofhir/fhirpath/issues/171)) ([01581ca](https://github.com/gofhir/fhirpath/commit/01581ca32bebc565ae8d0f534996d8dd4378b610))

## [1.13.5](https://github.com/gofhir/fhirpath/compare/v1.13.4...v1.13.5) (2026-10-12)


### Bug Fixes

* an object typed as a FHIR primitive has no value, however it was made ([#168](https://github.com/gofhir/fhirpath/issues/168)) ([b169b0f](https://github.com/gofhir/fhirpath/commit/b169b0fd67cddc35bf0a1fdd85bb6c7655d0e017))
* Integer arithmetic past the int64 range answers empty ([#162](https://github.com/gofhir/fhirpath/issues/162)) ([efe4101](https://github.com/gofhir/fhirpath/commit/efe41018a90bf4581161a867f077b1d565841f78))

## [1.13.4](https://github.com/gofhir/fhirpath/compare/v1.13.3...v1.13.4) (2026-10-12)


### Bug Fixes

* a primitive written with no value is of the primitive's type ([#160](https://github.com/gofhir/fhirpath/issues/160)) ([7bc803a](https://github.com/gofhir/fhirpath/commit/7bc803aad1dc5578f92ec683b5bf1e6907794851))
* follow the HL7 validator where it answers, and record where it does not ([#157](https://github.com/gofhir/fhirpath/issues/157)) ([6772986](https://github.com/gofhir/fhirpath/commit/6772986bd15c3faee171aafae9e9351f9be5a684))

## [1.13.3](https://github.com/gofhir/fhirpath/compare/v1.13.2...v1.13.3) (2026-10-12)


### Bug Fixes

* a primitive's value is not a child, as in the HL7 validator ([#154](https://github.com/gofhir/fhirpath/issues/154)) ([1c54260](https://github.com/gofhir/fhirpath/commit/1c542604d74b49d52dbc3933b2d70739c8926417))
* an element that holds no value is an item that does not exist, as in the HL7 validator ([#151](https://github.com/gofhir/fhirpath/issues/151)) ([386be6c](https://github.com/gofhir/fhirpath/commit/386be6c36d935775510473e8aa0968c83a210fab))

## [1.13.2](https://github.com/gofhir/fhirpath/compare/v1.13.1...v1.13.2) (2026-10-12)


### Bug Fixes

* a quantity finer than a partial date is truncated to its precision before the shift ([#150](https://github.com/gofhir/fhirpath/issues/150)) ([b85edcf](https://github.com/gofhir/fhirpath/commit/b85edcfb603df0fef9a5d3ba3e98019726abf73e))
* dates off the calendar and times off the clock are not dates or times ([#147](https://github.com/gofhir/fhirpath/issues/147)) ([330ac94](https://github.com/gofhir/fhirpath/commit/330ac94781cdc5045d899725c30b8b7ef6b9ed4a))

## [1.13.1](https://github.com/gofhir/fhirpath/compare/v1.13.0...v1.13.1) (2026-10-12)


### Bug Fixes

* an element written as an empty JSON object is not there ([#142](https://github.com/gofhir/fhirpath/issues/142)) ([4c99e0e](https://github.com/gofhir/fhirpath/commit/4c99e0e927ffe2b73d01172975c5cf35a371dd74))
* min() and max() compare as &lt; does, and answer only an extreme that orders against all ([#144](https://github.com/gofhir/fhirpath/issues/144)) ([eaa5a74](https://github.com/gofhir/fhirpath/commit/eaa5a7480c71c271d434cefdb43cb70af6f76d1b))
* temporals at different offsets compare as the spans of time they name ([#140](https://github.com/gofhir/fhirpath/issues/140)) ([b3d1c25](https://github.com/gofhir/fhirpath/commit/b3d1c25023feb7b9dac73f8e35b18b1ad9cb3f74))

## [1.13.0](https://github.com/gofhir/fhirpath/compare/v1.12.4...v1.13.0) (2026-10-12)


### Features

* a decimal beyond 1000 digits on either side of the point overflows to empty ([#135](https://github.com/gofhir/fhirpath/issues/135)) ([d6f9fdb](https://github.com/gofhir/fhirpath/commit/d6f9fdbbb71958c51c09e89106b75613f381e4bc))


### Bug Fixes

* ~, union(), distinct() and in compare temporals as = does, across precision and offset ([#137](https://github.com/gofhir/fhirpath/issues/137)) ([f57cc51](https://github.com/gofhir/fhirpath/commit/f57cc5157ce8d10979a482e0cd6dcac39a3ea8c5))

## [1.12.4](https://github.com/gofhir/fhirpath/compare/v1.12.3...v1.12.4) (2026-10-12)


### Bug Fixes

* ~ between complex values compares each child with the equivalence of its type ([#131](https://github.com/gofhir/fhirpath/issues/131)) ([7bebf06](https://github.com/gofhir/fhirpath/commit/7bebf068bfd17559fed3708a12936efd76878dab))
* ~ between quantities compares in the less granular unit, so 1 year ~ 1 'a' ([#132](https://github.com/gofhir/fhirpath/issues/132)) ([56a2743](https://github.com/gofhir/fhirpath/commit/56a2743b928507f6154707a298352f1d6e234ca4))

## [1.12.3](https://github.com/gofhir/fhirpath/compare/v1.12.2...v1.12.3) (2026-10-11)


### Bug Fixes

* ordering a calendar duration against a UCUM year or month answers empty, as = does ([#128](https://github.com/gofhir/fhirpath/issues/128)) ([4402c67](https://github.com/gofhir/fhirpath/commit/4402c67105195cb5628aca28087eed5a33427bef))
* resolve() reads a reference from where it is written ([#124](https://github.com/gofhir/fhirpath/issues/124)) ([33b4546](https://github.com/gofhir/fhirpath/commit/33b45463cbd63afb465d2d72a22bcc915eb5c747))
* sort() follows FHIRPath 3.0.0 on empty, several-item and incomparable keys ([#127](https://github.com/gofhir/fhirpath/issues/127)) ([3b2bb8d](https://github.com/gofhir/fhirpath/commit/3b2bb8d711649229acde8106818d9c5737ed134f))

## [1.12.2](https://github.com/gofhir/fhirpath/compare/v1.12.1...v1.12.2) (2026-10-08)


### Bug Fixes

* complex values compare by content, apart from layout ([#120](https://github.com/gofhir/fhirpath/issues/120)) ([1b7c081](https://github.com/gofhir/fhirpath/commit/1b7c081dce26f3e110ea58e46c15c21b0309dd29)), closes [#118](https://github.com/gofhir/fhirpath/issues/118)

## [1.12.1](https://github.com/gofhir/fhirpath/compare/v1.12.0...v1.12.1) (2026-10-07)


### Bug Fixes

* a Money is not a quantity, and a comparator is refused ([#116](https://github.com/gofhir/fhirpath/issues/116)) ([8b20eb5](https://github.com/gofhir/fhirpath/commit/8b20eb57123dc1ecd218f16f851ba6da9144e4e6)), closes [#112](https://github.com/gofhir/fhirpath/issues/112)
* iif refuses a criterion of more than one item ([#115](https://github.com/gofhir/fhirpath/issues/115)) ([05dada2](https://github.com/gofhir/fhirpath/commit/05dada2b5f31e873c117310588b42c4fcedcca9f)), closes [#113](https://github.com/gofhir/fhirpath/issues/113)

## [1.12.0](https://github.com/gofhir/fhirpath/compare/v1.11.0...v1.12.0) (2026-10-07)


### Features

* a boolean operator refuses an operand of more than one item ([#111](https://github.com/gofhir/fhirpath/issues/111)) ([fd86515](https://github.com/gofhir/fhirpath/commit/fd865154fb895bfada9c72c0e600455ed9c5c8a4)), closes [#109](https://github.com/gofhir/fhirpath/issues/109)


### Bug Fixes

* lowBoundary and highBoundary read a FHIR Quantity ([#110](https://github.com/gofhir/fhirpath/issues/110)) ([ca39065](https://github.com/gofhir/fhirpath/commit/ca390659fb5c9f2b111c85b5cafb4b00a526818e)), closes [#108](https://github.com/gofhir/fhirpath/issues/108)

## [1.11.0](https://github.com/gofhir/fhirpath/compare/v1.10.5...v1.11.0) (2026-10-06)


### Features

* with a model that knows it, children come in the definition's order ([#105](https://github.com/gofhir/fhirpath/issues/105)) ([13bd7cc](https://github.com/gofhir/fhirpath/commit/13bd7cc35cdc3e6d05ba7492b5dfdc04da4f5388))

  The specification leaves the order of `children()` and `descendants()`
  undefined and allows "the logical order implied by the object model", the
  order the HL7 validator builds. They came in the order the JSON writes them,
  so one instance written two ways answered `children().first()` two ways. A
  model may now implement `fhirpath.ElementOrder`:

  ```go
  ChildElements(path string) []string // "Reference" → id, extension, reference, type, identifier, display
  ```

  and children then come in that order: a backbone element by its path, a
  resource by its own type (also in an entry or `contained`), a choice by its
  name with `[x]`, an array in its own order, a field the definition does not
  list last. A primitive's element, `_birthDate`, takes its primitive's type,
  so it is ordered `id`, `extension`, then the value, and an extension in it is
  typed `Extension`. An object the model does not know, or whose type is only
  guessed, stays as written; so does everything with a model that does not
  implement it. An instance already in the definition's order costs no
  allocation.


### Bug Fixes

* resourceType is not a child ([#104](https://github.com/gofhir/fhirpath/issues/104)) ([70d51ff](https://github.com/gofhir/fhirpath/commit/70d51ff3e764f50c54127b723ad04980bc0165a2))

  `resourceType` is how JSON names a resource, not an element of it, and HL7
  skips it. `children()` returned it, so `children().first()` on a resource
  was its type name. A resource's own `resourceType` is no longer a child; an
  element's field of that name, R4's `ExampleScenario.instance.resourceType`,
  still is.

## [1.10.5](https://github.com/gofhir/fhirpath/compare/v1.10.4...v1.10.5) (2026-10-06)


### Bug Fixes

* a primitive's value is a child, and a System value is only a System type ([#102](https://github.com/gofhir/fhirpath/issues/102)) ([8f68e52](https://github.com/gofhir/fhirpath/commit/8f68e52b0cb8e5c8531429a6db347b06956a038a))

  FHIR says a primitive's value "will be included in the set returned by
  children() or descendants()". It is now, as a System value after the
  primitive's `id` and `extension`. The HL7 validator leaves it out, so
  counts differ from it:

  | expression | HL7 | here |
  |---|---|---|
  | `birthDate.children().count()` (with an `_birthDate` id and extension) | 2 | 3 |
  | `descendants().where($this = 'b').count()` | 1 | 2 |
  | `descendants().where(hasValue() and $this = 'b').count()` | 1 | 1 |

  A System value (a literal, a function's result, a primitive's value) is now
  only a System type for `is()`, `as()` and `ofType()`, with or without a
  model: `'abc'.is(string)` is false, `'abc'.is(String)` true. A value read
  from the resource, or built with a FHIR type, matches as before. Answers
  over the R4, R4B and R5 example corpora are unchanged; `descendants()`
  allocates about 15% more.

## [1.10.4](https://github.com/gofhir/fhirpath/compare/v1.10.3...v1.10.4) (2026-10-06)


### Bug Fixes

* a FHIR primitive has a value property, as hasValue and getValue read it ([#100](https://github.com/gofhir/fhirpath/issues/100)) ([c84ac69](https://github.com/gofhir/fhirpath/commit/c84ac69b785445a09416c69c21f6e30fa22cdb01))

  FHIR gives every primitive "the implicit value property that is actually of
  type of System.String" for a string, and `value` navigated to nothing:
  `Patient.birthDate.value` was empty, and DEQM's `ra-3`,
  `value.startsWith(...)` on a `valueString`, could not hold. `value` on a FHIR
  primitive is now its System value, so `birthDate.value is System.Date`.

  What is a FHIR primitive is decided by where the value came from: one read
  from the resource is one, with or without a model, and also where R4 types
  `Resource.id` or `Extension.url` `System.String` (the HL7 validator reads
  their FHIR type from `structuredefinition-fhir-type`); a literal or a
  function's result is a System value. `hasValue()` and `getValue()` follow
  the same rule and ask for a single value, as FHIR's text says, so these
  answer differently than before:

  | expression | was | is |
  |---|---|---|
  | `given.first().getValue().is(System.String)` with a model | `false` | `true` |
  | `'abc'.hasValue()` | `true` | `false` |
  | `'abc'.getValue()` | `abc` | empty |
  | `given.hasValue()` over two items | `true` | `false` |
  | `active.toBoolean().hasValue()` | `true` | `false` |

  Answers over the R4, R4B and R5 example corpora are unchanged, and so are
  bytes and allocations.

## [1.10.3](https://github.com/gofhir/fhirpath/compare/v1.10.2...v1.10.3) (2026-10-05)


### Bug Fixes

* a root's name and a Quantity's unit are read decoded ([#98](https://github.com/gofhir/fhirpath/issues/98)) ([d8e5cd7](https://github.com/gofhir/fhirpath/commit/d8e5cd7db2dfe8e2caa3913f5a378430ea83636b))

  A JSON string written with escapes is the same string, but two places read
  one as written. `Location()` named a root whose `resourceType` was written
  `"Pati\u0065nt"` as `Pati\\u0065nt`, where navigation typed it `Patient`.
  And `ToQuantity` read a Quantity's `code`, `unit` and `system` undecoded: a
  `system` written `http:\/\/unitsofmeasure.org`, as PHP writes a slash, was
  not UCUM, so a `code` of `a` was not a year, and a unit `\u00b5g`, as Python
  writes what is not ASCII, was not `µg`. Both are read decoded now, the
  root's name as navigation reads it. A `code` that is `null` or a number,
  which FHIR does not allow, no longer names the unit `'null'` or `'7'`, and
  leaves it to `unit`.

## [1.10.2](https://github.com/gofhir/fhirpath/compare/v1.10.1...v1.10.2) (2026-10-05)


### Performance Improvements

* a root read without a declared type is typed when it is read ([#96](https://github.com/gofhir/fhirpath/issues/96)) ([60a9d8e](https://github.com/gofhir/fhirpath/commit/60a9d8e9a1142e7583c2bd91b15dcc9c672bce83))

  A root read once and shared between evaluations worked its type out each
  time it was asked, by reading as far as its `resourceType`. JSON does not
  order keys, and where a producer writes `resourceType` after a large array,
  as Go's `encoding/json` does sorting a map's keys, every evaluation read past
  the array: `%resource is Bundle` asked once per entry was quadratic. A root
  read by `JSONToCollection` or `ReadRoot` has its type worked out when it is
  read. Over the R4 sample and the navigation benchmarks nothing else moves.
* a root's name is read once, wherever its resourceType is written ([#95](https://github.com/gofhir/fhirpath/issues/95)) ([e325efc](https://github.com/gofhir/fhirpath/commit/e325efc3b39f76e458eee33012739b6c922db460))

  `Location()` read the root's `resourceType` on every call, so with
  `resourceType` written after the entries, locating every entry of a Bundle
  was quadratic again: 871 ms for 4,000 entries. The name is now read the first
  time anything under the root is located, and kept, safely for a root shared
  by goroutines: 20 ns an entry wherever `resourceType` is.

## [1.10.1](https://github.com/gofhir/fhirpath/compare/v1.10.0...v1.10.1) (2026-10-05)


### Bug Fixes

* a number read as decimal is a Decimal as it is written ([#91](https://github.com/gofhir/fhirpath/issues/91)) ([f61f446](https://github.com/gofhir/fhirpath/commit/f61f44694cd6241365e8a71a8cd89e5784858498))

  A FHIR `decimal` keeps its representation, but read under the `decimal` type
  a JSON number without a fraction was an `Integer` by its shape, labelled
  decimal: `-0` lost its sign, so `toString()` gave `'0'` where the HL7
  validator gives `'-0'`, and `100` was a `types.Integer` to Go code checking
  the type. Such a number is now a `Decimal` as written, through a model, a
  `Document`, `JSONToCollectionWithType` and `ReadRootWithType`, and an
  extension's `value` read from `valueDecimal` without a model. A field read
  with no type at all is still read by its shape.


### Performance Improvements

* Location reads no JSON but the root's type, so locating an array is linear ([#93](https://github.com/gofhir/fhirpath/issues/93)) ([c8ec0d6](https://github.com/gofhir/fhirpath/commit/c8ec0d6425b8577f5f19cc94f8e3977dcb1f6aca))

  `Location()` found an object's field and index by reading its parent's JSON,
  so locating every entry of a Bundle was quadratic: 84 ms for 1,000 entries,
  5.3 s for 8,000. A read now records the field and index on the object, in
  room the struct already had, and `Location()` reads no JSON but the root's
  `resourceType`: about 42 ns an entry at either size. Navigation allocates
  nothing more, and is about 1% slower for what it records.

## [1.10.0](https://github.com/gofhir/fhirpath/compare/v1.9.12...v1.10.0) (2026-10-04)


### Features

* an object read from the input knows where it sits in it (Location) ([#88](https://github.com/gofhir/fhirpath/issues/88)) ([48264d0](https://github.com/gofhir/fhirpath/commit/48264d077b0d46fea8dffb3efb14ae1f16645607))

  `(*types.ObjectValue).Location()` spells where an object sits in the input it
  was read from: `Patient`, `Patient.contact[1]`,
  `Bundle.entry[0].resource.contact[2].name`. Two equal elements in different
  places are told apart, which is what checking an extension's `fhirpath`
  context takes: the element holding the extension has to be one of the nodes
  the expression returns, as the HL7 validator checks it.

  The root is named by its `resourceType`. A primitive's element, reached with
  `types.ElementOf`, is located as the primitive is named
  (`Patient.name[0].given[1]`), and an index counts every position of the JSON
  array, nulls included. It is `""` for an object not read from the input: one
  a function made, or a resource a `Resolver` returned. Navigation costs
  nothing more; `Location()` on a Patient takes about half a microsecond and
  one allocation, and only reads, so it is safe on results other goroutines
  read.

## [1.9.12](https://github.com/gofhir/fhirpath/compare/v1.9.11...v1.9.12) (2026-10-04)


### Bug Fixes

* trace() writes nothing unless a logger is configured ([#84](https://github.com/gofhir/fhirpath/issues/84)) ([116b2b2](https://github.com/gofhir/fhirpath/commit/116b2b2d7388dca24914697d21e7e3abb13c669f))

  `trace()` wrote a line to stderr on every call by default, and R4's `dom-3`, a
  SHALL invariant on every DomainResource, ends in `.trace('unmatched', id)`: a
  validator with the defaults wrote one line per resource it validated. The
  default logger now discards, as the HL7 validator traces only when a tracer
  is set, and `trace()` builds no entry when there is nowhere to write it. It
  still returns its input unchanged.

  **To see traces on stderr as before**, set a logger once:
  `funcs.SetTraceLogger(funcs.NewDefaultTraceLogger(os.Stderr, false))`.


### Performance Improvements

* a checked root placed under a model's type is not scanned again ([#85](https://github.com/gofhir/fhirpath/issues/85)) ([d442f9d](https://github.com/gofhir/fhirpath/commit/d442f9dc45369b072a7c4318b539c0916cba9307))

  A context from `eval.NewContextForValidJSON` given a model and a path read its
  root again with a full scan when placing it under the model's type, the scan
  that function exists to skip. It reads it as it stands now, through the new
  `types.ReadRootWithType`: a 200 KB element, 140 to 70 µs. Contexts from
  `NewContext` are placed as before.

## [1.9.11](https://github.com/gofhir/fhirpath/compare/v1.9.10...v1.9.11) (2026-10-04)


### Performance Improvements

Together, against 1.9.10 over a sample of the R4 examples: a `Document` with the
model 6.37 to 4.77 µs per evaluation (−25%, 21% less memory); a fresh context
per evaluation, as a validator makes, 57.0 to 39.9 µs (−30%) for a caller that
moves to `NewContextForValidJSON`, and unchanged with `NewContext`; one-shot
`Evaluate` 1% faster.

* an evaluation's setup costs no timer, map or options allocation ([#82](https://github.com/gofhir/fhirpath/issues/82)) ([2596062](https://github.com/gofhir/fhirpath/commit/25960628a30c565fb76303694fd9cd674e7a22f4))

  `EvaluateWithOptions` allocated its options with a map for variables, kept its
  limits in a map and started a timer for the default five-second timeout: 391
  to 168 ns and 12 to 7 allocations before evaluating anything. The timeout is
  now a deadline the context checks; the Go context carrying it is made only
  when a resolver, terminology service or regular expression asks, so they
  still receive it, and the error past it is still `context.DeadlineExceeded`.
  New: `eval.Context.SetDeadline`.
* look for a choice's variants in the field index ([#80](https://github.com/gofhir/fhirpath/issues/80)) ([864dbd5](https://github.com/gofhir/fhirpath/commit/864dbd56003cde38015cad898378bd62377a50ec))

  Trying a missing field as a choice element read the object's keys with a scan
  of its own; it reads them from the field index now. A `Document`: 6.40 to
  5.59 µs per evaluation.
* NewContextForValidJSON reads a checked document without scanning it first ([#79](https://github.com/gofhir/fhirpath/issues/79)) ([6f21f7d](https://github.com/gofhir/fhirpath/commit/6f21f7d51c92a2b9dff8d40e347fc699262d7847))

  The commit is titled "NewContext reads its root without scanning the whole
  document", after a first version the review turned back; it is not what
  shipped. **`NewContext` is unchanged**: it checks the document and answers a
  malformed one empty. The new `eval.NewContextForValidJSON` skips that scan
  for a document its caller has already decoded or checked, as a validator
  does, and answers exactly as `NewContext` for a well-formed one; on one that
  is not, it reads what it can. `types.ReadRoot` is the read behind it. In the
  corpus benchmark's context mode, a fresh context per evaluation: 57.0 to
  40.9 µs per evaluation.
* unescape JSON strings with the parser that read them ([#81](https://github.com/gofhir/fhirpath/issues/81)) ([4e9944e](https://github.com/gofhir/fhirpath/commit/4e9944ea3a9c67c87af077a5ec290823a6f6e085))

  A string with an escape, a narrative above all, was decoded through
  `encoding/json`; plain content is now unescaped by jsonparser, 734 to about
  206 ns, and anything else, a surrogate escape, invalid UTF-8 or a control
  character, still by `encoding/json`, so every string decodes as it did,
  checked by fuzzing against `encoding/json`.

## [1.9.10](https://github.com/gofhir/fhirpath/compare/v1.9.9...v1.9.10) (2026-10-04)


### Bug Fixes

* a shared root can be read from several goroutines ([#74](https://github.com/gofhir/fhirpath/issues/74)) ([718ac2c](https://github.com/gofhir/fhirpath/commit/718ac2c969db51363d888cabb64724db5fb86008))

  Two data races, both found with `go test -race`:

  - **A shared root.** A root read once with `types.JSONToCollection` and
    evaluated against from several goroutines (`eval.NewContextForRoot`) was
    written to: `Type()` kept the type it worked out on the object, and `Get()`
    kept the fields it read. Navigation alone raced. Only an object one
    goroutine reads keeps what it works out now, and what an evaluation returns
    is handed over shared, so results can be shared too.
  - **The regex cache.** A hit wrote when the pattern was last used under the
    read lock, so two goroutines evaluating `matches()` with the same pattern
    raced (fixed in #76).

  **New:** `ObjectValue.MarkPrivate()` and `MarkShared()`. A root built by a
  caller is shared and only ever read; one read by `eval.NewContext` belongs to
  that context, and `Context.Root()` documents how to share it.


### Performance Improvements

* Evaluate reuses compiled expressions, and a cache hit is a read ([#76](https://github.com/gofhir/fhirpath/issues/76)) ([429d881](https://github.com/gofhir/fhirpath/commit/429d88136ec548654917435f5ed7c91e5087bcbd))

  `fhirpath.Evaluate`, the call the README starts with, compiled its expression
  on every call; it goes through `DefaultCache` now: 6.7 µs to 2.2 µs, 123
  allocations to 36. A cache hit takes only the read lock instead of the write
  lock, so goroutines evaluating in parallel no longer queue on it, and the
  expression cache evicts the way CLOCK does, in a few steps rather than a
  pass over every entry.
* index an object's fields on its second read ([#78](https://github.com/gofhir/fhirpath/issues/78)) ([c0fe42a](https://github.com/gofhir/fhirpath/commit/c0fe42aa45f83d3c58b11593b326624515db4027))

  A field read scanned its object to the end, so an object read k times was
  scanned k times; over the R4 examples 88% of what a `Document` scanned was
  such re-reads. An object now indexes its fields on its second read:

  | over the whole R4 example corpus | before | after |
  |---|---|---|
  | `Document` with the R4 model | 5.06 s | 2.45 s |
  | one-shot `Evaluate` | 50.7 s | 20.8 s |
  | `bdl-3` on the 2 MB `Bundle-searchParams` example | timed out at 5 s | 11 ms |

  Memory grows 3–6%. `make bench-corpus` (#73) measures evaluation over a
  sample of the official examples.

## [1.9.9](https://github.com/gofhir/fhirpath/compare/v1.9.8...v1.9.9) (2026-10-03)


### Bug Fixes

* a primitive's id and extensions are reached by navigation ([#71](https://github.com/gofhir/fhirpath/issues/71)) ([e485f9f](https://github.com/gofhir/fhirpath/commit/e485f9f9a38a6f05780756455c9fed925f889af2))

  FHIR writes a primitive's `id` and extensions in the element beside it,
  under `_name`. `extension(url)` reached them; the `extension` property and
  `children()` did not:

  | on `"birthDate":"2020","_birthDate":{"id":"b1","extension":[…]}` | was | is |
  |---|---|---|
  | `birthDate.extension.count()` | 0 | 1 |
  | `birthDate.id` | empty | `b1` |
  | `name.family.extension.count()` | 0 | 1 |
  | `birthDate.children().count()` | 0 | 2 |

  CH Core's `ch-core-hm-3` and `ch-core-hm-4`, which compare
  `descendants().extension` with `family.extension` and `given.extension`,
  failed on every example that puts the eCH-11 name extension there.

  **`children()` and `descendants()` count differently.** An object's children
  read a primitive and its `_name` element together, as navigation does: one
  child carrying the `id` and extensions, and no `_name` node beside it, so
  `children().count()` on a Patient with `birthDate` and `_birthDate` is one
  less than before. `descendants()` reaches the same extensions, now through
  the primitive. A field named with an underscore that is not shaped as an
  element (an object, or an array of objects and nulls) is a child as before.

  Over the official R4, R4B and R5 examples, no answer changes.

## [1.9.8](https://github.com/gofhir/fhirpath/compare/v1.9.7...v1.9.8) (2026-10-02)


### Bug Fixes

* and, or and implies do not evaluate a right operand the left decides ([#69](https://github.com/gofhir/fhirpath/issues/69)) ([f68ddc2](https://github.com/gofhir/fhirpath/commit/f68ddc2b8d583b032ffbf609bf71e70727251698))

  When the left operand alone decides the result, the right one is no longer
  evaluated, as in the HL7 validator (`FHIRPathEngine.preOperate`):

  | | was | is |
  |---|---|---|
  | `true or X`, where `X` raises an error | the error | `true` |
  | `false and X` | the error | `false` |
  | `false implies X` | the error | `true` |

  FHIR's published invariants rely on it: `tim-9` (R4, R4B) failed on a timing
  with two `when` values and no offset, and `eld-11` (R5) on every element with
  more than one type. Over the R4B examples, two `StructureDefinition`
  constraints that raised a `TypeError` behind a false left operand now hold.

  Only a single Boolean decides. An empty left operand, or one that is not a
  Boolean, still evaluates the right one, so `{} or true` is `true` as before,
  and `xor` evaluates both. The official suite is unchanged.

  **An error on the right of a deciding left operand is no longer reported.**
  fhirpath.js evaluates both operands, so this is a divergence taken on
  purpose, recorded in `CONFORMANCE.md`; an expression that must behave the
  same on every engine should guard its right side with `iif()`.

## [1.9.7](https://github.com/gofhir/fhirpath/compare/v1.9.6...v1.9.7) (2026-10-01)


### Bug Fixes

* a root takes the type the model gives the path set with SetPath ([#67](https://github.com/gofhir/fhirpath/issues/67)) ([8d2ca02](https://github.com/gofhir/fhirpath/commit/8d2ca02fed4b4cccad2169a6c57b84840b7fa955))

  A validator evaluates an element's invariants with the element as the root,
  and gives the root's path with `SetPath` so that a model can type it. A
  primitive root was typed from its shape anyway:

  | root, with a model and `SetPath` | was | is |
  |---|---|---|
  | `"2019-12-08"` at `Observation.effectiveDateTime` | `Date` | `dateTime` |
  | `"2019-12-08"` at `Patient.birthDate` | `Date` | `date` |
  | `"final"` at `Observation.status` | `String` | `code` |

  AU Core's `au-core-obs-02` starts with `$this is dateTime`, and failed on a
  dateTime of day precision. A root read by `NewContext` is now read again as
  the type the model gives its path, once both are set, in either order; a
  choice the model knows only by its base name is resolved through its choice
  types. With no model, no path, or a path the model does not know, the root
  is read as before.

  **New:** `types.JSONToCollectionWithType(data, fhirType)` reads JSON as a
  declared type. A root given through `NewContextForRoot` is not retyped, so a
  caller that builds its own root should build it with this.

  **Types change with a model and a path.** An expression evaluated on such a
  root that relied on the guessed type answers differently.

## [1.9.6](https://github.com/gofhir/fhirpath/compare/v1.9.5...v1.9.6) (2026-10-01)


### Bug Fixes

* a resource takes the type it names, not the element's Resource ([#64](https://github.com/gofhir/fhirpath/issues/64)) ([c90d523](https://github.com/gofhir/fhirpath/commit/c90d5234d32eea82a9999baffd7a90d536941fca))

  With a model, a resource held by an element declared as the abstract
  `Resource` — `Bundle.entry.resource`, every `contained`,
  `Parameters.parameter.resource` — was typed as `Resource`, not as the type
  its `resourceType` names:

  | with a model | was | is |
  |---|---|---|
  | `entry.resource.type().name` | `Resource` | `Patient` |
  | `entry.resource is Patient` | `false` | `true` |
  | `entry.resource.ofType(Patient)` | empty | the Patient |
  | a field of it, `contained.birthDate.type().name` | guessed, `Date` | `date`, from the model |
  | `contained.id.type().name`, id `"2020"` | `Date` | `String` |

  FHIR's `bdl-11` failed on every document Bundle, `bdl-12` on every message,
  and `dom-3` raised an error where a contained resource's id looked like a
  date. Over the official R4, R4B and R5 examples, those invariants now hold
  and nothing else changes.

  **Types change with a model.** An expression that asked for `Resource`
  where it meant the resource, or that read a `System.String` element
  (`Resource.id`, `Extension.url`) as the date it looked like, answers
  differently. Such an element is now the System type its type code names, as
  `http://hl7.org/fhirpath/System.String` says, rather than a FHIR type named
  by that URL. Without a model nothing changes.

## [1.9.5](https://github.com/gofhir/fhirpath/compare/v1.9.4...v1.9.5) (2026-09-30)


### Bug Fixes

* functions that take one value end with an error when given more ([#60](https://github.com/gofhir/fhirpath/issues/60)) ([190d543](https://github.com/gofhir/fhirpath/commit/190d54314ad867f1e22f81423235033d04181490))

  Eighteen functions defined on a single value answered for the first item of
  a collection, or answered empty, instead of ending with the error the
  specification requires, as the conversions already did in 1.9.2:

  | | was | is |
  |---|---|---|
  | `abs`, `ceiling`, `exp`, `floor`, `ln`, `log`, `power`, `round`, `sqrt`, `truncate` | the first item's answer: `(1 \| -2).abs()` is `1` | `SingletonExpectedError` |
  | `lowBoundary`, `highBoundary`, `precision` | the first item's answer | `SingletonExpectedError` |
  | `encode`, `decode`, `escape`, `unescape`, `comparable` | empty | `SingletonExpectedError` |

  **An expression that relied on the first item now fails.** Where the first
  item was meant, say so: `first().abs()`. A single item or an empty
  collection answers as before, and no R4 or R5 example relied on it.

  `as()` over a collection is unchanged: it filters by type rather than
  raising the error, a divergence taken on purpose and recorded in
  `CONFORMANCE.md`.

## [1.9.4](https://github.com/gofhir/fhirpath/compare/v1.9.3...v1.9.4) (2026-09-30)


### Performance Improvements

* with a model, an absent field costs one read, and an absent choice two ([#56](https://github.com/gofhir/fhirpath/issues/56)) ([0d01d45](https://github.com/gofhir/fhirpath/commit/0d01d4540e1e5cdb1b585a7240454cc02d5c8eac))

  With a model, a field the model types was read again untyped when it was
  absent, and a choice element was tried one read per choice type. Both now
  cost what 1.9.2 made them cost without a model:

  | on a 1.1 MB resource, with a model | was | is |
  |---|---|---|
  | an absent field | 1.7 ms | 1.1 ms, as a present one |
  | an absent choice (Observation.value's 11 types) | 7.4 ms | 1.7 ms |

  No answer changes: the R4 examples give the same results as 1.9.3.

## [1.9.3](https://github.com/gofhir/fhirpath/compare/v1.9.2...v1.9.3) (2026-09-30)


### Bug Fixes

* an operator given more than one item says which side ([#55](https://github.com/gofhir/fhirpath/issues/55)) ([6b94798](https://github.com/gofhir/fhirpath/commit/6b9479893c132302c34ce4d43af729ba39e682d9))

  `(1 | 2) + 1` reported "got 3 elements", the two operands' counts added
  together. The arithmetic and comparison operators now say which side held
  what: "+ expects a single item on each side, got 2 on the left and 1 on the
  right". The error is the same `SingletonExpectedError`.
* each step of a path resolves against the element before it ([#54](https://github.com/gofhir/fhirpath/issues/54)) ([cbd485d](https://github.com/gofhir/fhirpath/commit/cbd485d8830ad2975ee86fc3113cedbcba8217a9))

  **This corrects a regression in 1.9.2.** With a model, four choice elements
  across the R4 examples answered empty:

  | | 1.9.1 | 1.9.2 | 1.9.3 |
  |---|---|---|---|
  | `Claim.diagnosis.diagnosis` | the variant | empty | the variant |
  | `Claim.procedure.procedure` | the variant | empty | the variant |
  | `ExplanationOfBenefit.procedure.procedure` | the variant | empty | the variant |
  | `ImplementationGuide.definition.page.name` | the variant | empty | the variant |

  The cause is older. A backbone's fields are resolved beneath the path the
  backbone was reached by, and that path was lost between steps, so in `a.b.c`
  the third step was resolved against `a`: `Claim.diagnosis.diagnosis` looked
  up `Claim.diagnosis`, the backbone itself. Guessing type suffixes covered for
  it on choice elements until 1.9.2 stopped guessing for elements the model
  knows. The path now travels with each object, so every step resolves beneath
  the element before it.

  **Types change, not only choices.** The same lost path typed fields three
  levels down, and the children of `children()` and `descendants()`, as if they
  sat under the first step. With a model they now take their own element's
  type: a `date` beneath a backbone is a `date`, not the `string` of a
  same-named field of the resource. One more field stops answering for its
  sibling, as `form` and `conclusion` did in 1.9.2: `TestScript`'s
  `assert.response` no longer returns `responseCode`.

  Without a model nothing changes. Over 505,426 evaluations of the R4 examples
  with the R4 model, the only answers that differ from before 1.9.2's change
  to absent fields are the sibling corrections named here and in 1.9.2; the
  official suite is unchanged at 927/935 (R4) and 1034/1048 (R5).

## [1.9.2](https://github.com/gofhir/fhirpath/compare/v1.9.1...v1.9.2) (2026-09-30)


### Bug Fixes

* conversions end with an error when given more than one item ([#49](https://github.com/gofhir/fhirpath/issues/49)) ([dc78783](https://github.com/gofhir/fhirpath/commit/dc7878352073633ec778259d6e72fc60e489722b))

  `toBoolean`, `toInteger`, `toDecimal`, `toString`, `toDate`, `toDateTime`,
  `toTime` and their `convertsTo` pairs read the first item of a collection and
  answered for it. The specification says more than one item ends the
  evaluation with an error, as `toQuantity` already did here and as fhirpath.js
  does:

  | | was | is |
  |---|---|---|
  | `(1 \| 2).toString()` | `'1'` | `SingletonExpectedError` |
  | `(1 \| 2).toInteger()` | `1` | `SingletonExpectedError` |

  **An expression that relied on the first item now fails.** Where the first
  item was meant, say so: `first().toString()`. A single item or an empty
  collection answers as before.


### Performance Improvements

* an absent field costs two reads of the object, not fifty-four ([#50](https://github.com/gofhir/fhirpath/issues/50)) ([5f8c96c](https://github.com/gofhir/fhirpath/commit/5f8c96cfd4fa5d76e9e7afe4c1df10ee40367bc3))

  A name the object does not hold was tried as a choice element with each of 53
  type suffixes before it was answered empty, and each try read to the end of
  the object. The variants are now found in one read of the keys:

  | | was | is |
  |---|---|---|
  | `subject.exists()`, absent, on a 1.1 MB resource | 29 ms | 1.7 ms |
  | `ref-1` over the 12,085 references of the R4 core ImplementationGuide | 18 min | 42 s |
  | the same, with the root read once through a `Document` or `EnableCaching()` | 126 ms | 18 ms |

  **One answer changes with a model.** An element the model knows and gives no
  choice types is no longer tried as one: `subject` on a Basic holding
  `subjectString` used to answer the string, and is empty now. Without a model,
  and for real choice elements, answers are unchanged; the official suite is
  unchanged at 927/935 (R4) and 1034/1048 (R5).

  *Corrected in 1.9.3:* four choice elements beneath a backbone did change, and
  answered empty. See 1.9.3.

## [1.9.1](https://github.com/gofhir/fhirpath/compare/v1.9.0...v1.9.1) (2026-08-30)


### Bug Fixes

* extraction reads the offset a value is placed at ([#47](https://github.com/gofhir/fhirpath/issues/47)) ([21f8b38](https://github.com/gofhir/fhirpath/commit/21f8b380937e66896480c79bb3af5cf0c6436eda))

  A value given a default offset through `WithDefaultOffset` in 1.9.0 was placed
  by some operators and not by others, so it meant different things depending on
  which one was asked. Four places, all now reading the offset the value is
  placed at:

  | | was | is |
  |---|---|---|
  | `timezoneOffsetOf()` | empty | the offset it is placed at |
  | arithmetic — `v + 1 day` | dropped the default, and durations from the result measured from elsewhere | carries it |
  | `~`, `in`, `\|`, `distinct()` | ignored it, while `=` honoured it — one instant written two ways counted as two | agree with `=` |
  | `lowBoundary` / `highBoundary` | the full 26-hour span of every offset the value might have had | the instant it names |

  **Nothing changes without a default.** A value that states no offset and was
  given none answers exactly as it did in 1.9.0, and the official suite is
  unchanged at 927/935 (R4) and 1034/1048 (R5).

  Found by the CQL engine that asked for defaults: it mapped which of its own
  operators consult one and sent the table, and checking this engine against it
  turned up all four. Three of them predate the feature — writing down what a
  default should reach is what made them checkable.

## [1.9.0](https://github.com/gofhir/fhirpath/compare/v1.8.1...v1.9.0) (2026-08-27)


### Features

* let a caller say what a bare value's offset is ([#44](https://github.com/gofhir/fhirpath/issues/44)) ([ba9242f](https://github.com/gofhir/fhirpath/commit/ba9242f727261075408b24f833df24bcff31a87f))

  Comparing a `DateTime` that states a timezone offset with one that does not has
  no answer, because FHIRPath makes the default offset "a policy decision" and
  this engine picks none. A caller whose own language settles the question can
  now say what the bare value's offset is:

  ```go
  period, _ := types.NewDateTime("2020-01-01T00:00:00.0")
  encounter.Compare(period.WithDefaultOffset(-5 * time.Hour))   // answers
  ```

  | | |
  |---|---|
  | `DateTime.WithDefaultOffset(time.Duration)` | the offset to assume when the value states none; a stated one wins |
  | `DateTime.EffectiveOffset() (int, bool)` | the offset to place the value at — stated, else defaulted, else none |

  Nothing applies a default on its own, so FHIRPath callers see no change: such
  a comparison still yields `{ }`.

  **The default is remembered apart from what was written.** `String`, `HasTZ`
  and `TZOffset` answer about the value as written, so a literal written without
  an offset still evaluates to itself; `EffectiveOffset` answers what to place it
  at, and is what ordering, equality, `difference` and `duration` all read — one
  lookup, so they cannot disagree about one value.

  This came from a CQL engine built on this library, which needs it because CQL
  closes what FHIRPath leaves open: "If no timezone offset is supplied, the
  timezone offset of the evaluation request timestamp is assumed". Every
  published eCQM library declares its measurement period without an offset,
  while FHIR requires one on served data, so an encounter two hours into the
  period compared against a bare bound — and a `where` dropping what it cannot
  confirm took the patient out of the population.

  The shape is theirs as much as ours: they implemented two candidate designs
  against their conformance corpus and reported what broke. A first version
  wrote the default into the value's own offset and cost them twenty-two cases,
  because the value then printed with an offset it was never written with. A
  first signature took minutes as an `int`, where no range can tell "five
  minutes west" from "five hours west written wrong" — `time.Duration` puts the
  unit in the call. Their corpus passes 2084/0 on the merged shape, unchanged
  across four process timezones.

## [1.8.1](https://github.com/gofhir/fhirpath/compare/v1.8.0...v1.8.1) (2026-08-23)


### Bug Fixes

* an offset that is missing is not a precision that is missing ([#41](https://github.com/gofhir/fhirpath/issues/41)) ([09634a0](https://github.com/gofhir/fhirpath/commit/09634a07f9274852c78332668b6886b8fc1220e0))

  Comparing two DateTime values where one writes a timezone offset and the
  other does not reported `ErrPrecisionMismatch` — "temporal values are
  specified to different precisions" — with both values specified to the
  millisecond.

  ```
  2020-03-05T10:00:00.0Z  vs  2021-01-01T00:00:00.0
    err=temporal values are specified to different precisions   // both to the ms
  ```

  Expression results are unchanged: such a comparison has no answer and yields
  `{ }`, which is what a FHIRPath caller already saw. The specification makes
  the default offset "a policy decision" and this engine provides none.

  What changed is what a Go caller of `types.Compare` is told. Two additions:

  | | |
  |---|---|
  | `types.ErrOffsetMismatch` | reported when one value carries an offset and the other does not |
  | `types.IsUnknownTemporalComparison(err)` | true for either sentinel — both mean the comparison has no answer |

  A genuine difference in precision still reports `ErrPrecisionMismatch`, and
  neither sentinel stands in for the other. Reported by a user reading the
  message and looking, reasonably, at precision.

## [1.8.0](https://github.com/gofhir/fhirpath/compare/v1.7.0...v1.8.0) (2026-08-17)


### Features

* the component extractors, under names that can be called ([#37](https://github.com/gofhir/fhirpath/issues/37)) ([9e68aac](https://github.com/gofhir/fhirpath/commit/9e68aac9390394020d6b2f49027299b72c298fb1))

  The ten functions FHIRPath 3.0.0 defines for reading a component out of a
  temporal value: `yearOf`, `monthOf`, `dayOf`, `hourOf`, `minuteOf`,
  `secondOf`, `millisecondOf`, `timezoneOffsetOf`, `dateOf` and `timeOf`.

  ```
  @2024-06-15.monthOf()                              // 6
  @2024.monthOf()                                    // { } -- no month was written
  @2012-01-01T12:30:00.000+08:45.timezoneOffsetOf()  // 8.75
  @2012.dateOf()                                     // @2012 -- the input precision is kept
  ```

  Seven of them were already implemented under the names the specification used
  before — `year`, `month`, `day`, `hour`, `minute`, `second`, `millisecond` —
  and could not be called: those words are calendar units in the grammar, so
  `Patient.birthDate.month()` does not parse and only ``birthDate.`month`()``
  reaches the function. The `Of` names are what 3.0.0 renamed them to, and are
  the ones to use. The older spellings are kept and share the same
  implementations.

  Two answers changed in the process. A component the value does not carry is
  now empty rather than zero — `@2012-01-01.hourOf()` is `{ }`, where `hour()`
  used to answer `0`, which says midnight — and a collection of more than one
  item is an error, as the specification states for all ten.

## [1.7.0](https://github.com/gofhir/fhirpath/compare/v1.6.0...v1.7.0) (2026-08-16)


### Features

* read a resource once for many expressions, with `Document` ([#32](https://github.com/gofhir/fhirpath/issues/32)) ([83244fd](https://github.com/gofhir/fhirpath/commit/83244fd6498b8c13481c78af5bf14a6bb6a63a58))

  `Evaluate` reads the resource it is given, so the invariants of one resource
  each read it again from the top. A `Document` reads it once and shares that
  reading.

  ```go
  doc, err := fhirpath.NewDocument(resource)
  for _, invariant := range invariants {
      result, err := doc.EvaluateCompiled(invariant)
  }
  ```

  Eight invariants over a Bundle of 50 entries: 0.55ms against 0.24ms, and
  under an R4 model 0.54ms against 0.27ms. A document keeps what it reads, so
  it costs memory in proportion to what is navigated and must not be shared
  between goroutines — see the reference page for both.


### Performance Improvements

* compile expressions instead of walking the parse tree ([#32](https://github.com/gofhir/fhirpath/issues/32)) ([83244fd](https://github.com/gofhir/fhirpath/commit/83244fd6498b8c13481c78af5bf14a6bb6a63a58))

  An expression kept the ANTLR tree and walked it on every call, so literals
  were re-parsed, identifiers rebuilt and operators recognised by comparing
  strings — per evaluation. That is settled once at compile time now.

* read an object's type in one pass, and try dates only on dates ([#34](https://github.com/gofhir/fhirpath/issues/34)) ([a18ed4f](https://github.com/gofhir/fhirpath/commit/a18ed4f32b6c400e3d197feb296589e33b7299a7))

  A type that is not written down was worked out by asking the object for one
  field after another, each a scan; and every string was offered to the date
  parsers, which try a regular expression per shape. Both are one pass now.

  Together with the above, against 1.6.0 on an Apple M4 Pro: navigating a
  Bundle of 100 entries takes 0.18ms where it took 0.70ms, and eight
  invariants over a Bundle of 50 take 0.60ms where they took 2.00ms — 3.9x
  and 3.3x. Through a `Document`, those invariants take 0.26ms, 7.8x. No
  conformance case moved.


### Documentation

* write down what a Document is for, and release it as a minor ([#35](https://github.com/gofhir/fhirpath/issues/35)) ([5abfbd0](https://github.com/gofhir/fhirpath/commit/5abfbd0cae92f36b6e0b830fe741879bb8123f45))

## [1.6.0](https://github.com/gofhir/fhirpath/compare/v1.5.3...v1.6.0) (2026-08-03)


### Features

* the regex functions take the flags parameter, and matchesFull is documented ([#28](https://github.com/gofhir/fhirpath/issues/28)) ([6a83f52](https://github.com/gofhir/fhirpath/commit/6a83f52185880a631308125721603eb80f7dacb6))

## [1.5.3](https://github.com/gofhir/fhirpath/compare/v1.5.2...v1.5.3) (2026-08-03)


### Bug Fixes

* string functions count characters, and substring no longer panics ([#25](https://github.com/gofhir/fhirpath/issues/25)) ([82b2264](https://github.com/gofhir/fhirpath/commit/82b22646e574ff1176e1d42eed0797da26fa3232))
* writing the FHIR namespace no longer changes what a type is ([#23](https://github.com/gofhir/fhirpath/issues/23)) ([838d781](https://github.com/gofhir/fhirpath/commit/838d78185c5bc6f5db55baba30ad745445b7c188))

## [1.5.2](https://github.com/gofhir/fhirpath/compare/v1.5.1...v1.5.2) (2026-08-03)


### Bug Fixes

* stop refusing valid regular expressions ([#20](https://github.com/gofhir/fhirpath/issues/20)) ([be2563b](https://github.com/gofhir/fhirpath/commit/be2563b795af5fbcdfb50374507f71e5065cd5a5))

## [1.5.1](https://github.com/gofhir/fhirpath/compare/v1.5.0...v1.5.1) (2026-08-03)


### Bug Fixes

* correct conversion of prefixed temperature units ([#18](https://github.com/gofhir/fhirpath/issues/18)) ([2d64365](https://github.com/gofhir/fhirpath/commit/2d64365f44b5e20d7b166d138c0fdc43afeb7e96))

  A prefix on a unit sitting on an affine scale multiplies the argument of the
  scale's function, not its result (UCUM §22.4). A milli-Celsius is a thousandth
  of a degree, not a thousandth of the distance from absolute zero.

  | Conversion | v1.5.0 | v1.5.1 |
  |---|---|---|
  | `1 'mCel'` in `'Cel'` | -272.87585 | **0.001** |
  | `1 'kCel'` in `'Cel'` | 273876.85 | **1000** |
  | `1 'cCel'` in `'K'` | 2.7415 | **273.16** |

  Only prefixed special units are affected; `Cel`, `[degF]` and `K` on their own
  were always correct. Neither conformance suite prefixes a special unit, so the
  measurement is unchanged at 919/928 (R4) and 1022/1037 (R5).

## [1.5.0](https://github.com/gofhir/fhirpath/compare/v1.4.0...v1.5.0) (2026-08-03)

Conformance against the official HL7 suites went from 91.7% to 99.0% (R4), and
the R5 suite is now measured as well at 98.6%. Both are checked in CI against
vendored copies, with a baseline that can only shrink.

| Suite | v1.4.0 | v1.5.0 |
|---|---|---|
| R4, with the R4 model | 864 / 928 (93.1%) | **919 / 928 (99.0%)** |
| R5, with the R5 model | not measured | **1022 / 1037 (98.6%)** |

### ⚠ Behaviour changes

No API changed and nothing stops compiling, but expressions that already run may
now answer differently. Each of these corrected a departure from the
specification, and every one is cited in `CONFORMANCE.md`.

| Expression | v1.4.0 | v1.5.0 | Why |
|---|---|---|---|
| `1 'kg' = 1 'm'` | `false` | `{ }` | "If this process returns empty … the result of the equality comparison is empty" |
| `1 year = 1 'a'` | `false` | `{ }` | A calendar year and a UCUM year are not comparable |
| `'2015'.toDateTime()` | a `String` | a `DateTime` | It did not convert at all |
| `1 / 0`, `5 div 0`, `5 mod 0` | error | `{ }` | "12 / 0 // empty ({ })" |
| `2.2 div 1.8` | error | `1` | div and mod accept Decimal |
| `('a' \| 'b') in 'c'` | `{ }` | error | "If the left operand has multiple items, an exception is thrown" |
| `Appointment.identifier.startsWith('x')` | `false` | error | A non-String input is not a string to test |
| `(1 \| 2 \| 3) & 'b'` | `'b'` | error | The singleton rule ends in an error |
| `(true \| 'foo').allTrue()` | `false` | error | "Takes a collection of Boolean values" |
| `@2012-04-15T15:00:00Z = @2012-04-15T10:00:00` | `false` | `{ }` | One offset, one none: nothing to convert into |

The pattern is the same throughout: an answer that looked confident where the
specification calls for empty or for an error. A `false` that should have been
empty makes an invariant pass when it should not decide.

### Features

* static analysis against a model ([#15](https://github.com/gofhir/fhirpath/issues/15)) — `Expression.Analyze(model, contextType)` reports faults evaluation cannot see: navigation the model contradicts (`Patient.name.given1`), a positional read of an unordered collection (`children().skip(1)`), and an `iif` criterion that cannot be a Boolean. Opt-in and separate from evaluation, which stays lenient
* read the FHIR element a primitive carries beside its value — `Patient.birthDate.extension(url)` now finds what FHIR stores in `_birthDate`, including a position that has extensions and no value at all
* resolve references that point inside the document — a fragment naming a contained resource, or a relative reference naming a Bundle entry, no longer needs an injected resolver
* cyclic `Time` arithmetic — `@T23:30:00 + 1 hour` wraps to `@T00:30:00`; `Time` had no arithmetic at all
* the functions FHIRPath 3.0.0 adds: `coalesce`, `defineVariable`, `difference`, `duration`, `lastIndexOf`, `repeatAll`
* `conformsTo()` answers for the profiles a model can resolve, without needing a validator
* reject a type specifier that resolves to no type, through the optional `TypeRegistry` interface
* measure against the R5 conformance suite as well ([#14](https://github.com/gofhir/fhirpath/issues/14))

### Bug Fixes

* function arguments are navigated from the scope the call sits in, not from its input — `name.given.combine(name.family)` was looking for `family` inside `given` and silently returning its input
* `repeat()` was registered but never implemented; it returned its input unchanged
* `defineVariable` scoped its variables to the whole expression rather than to the branch that defined them
* quantity conversion and the two duration systems: the calendar puts 365 days in a year against UCUM's 365.25, and the two meet only at a week and below
* `toQuantity()` follows the list the specification gives — a Boolean, the UCUM default unit `'1'`, and the published regex for strings, anchored
* the singleton evaluation rule, which was missing its error branch in three places
* regular expressions run in single line mode, so `.` matches a newline
* calendar arithmetic clamps to the end of the month: a year after the 29th of February is the 28th
* `union()` eliminated duplicates from its argument but not from its input
* `~` on decimals compares at the precision of the less precise operand
* `abs()` reaches Quantity and no longer rounds through a float
* a delimited identifier is read as the name it escapes: ``FHIR.`Patient` ``
* FHIR quantities map onto FHIRPath's calendar units, so `Patient.birthDate + Observation.value` works on data FHIR considers well formed

### Build

* the parser is generated from `grammar/fhirpath.g4`, and CI fails if the committed parser drifts from it — the previous grammar rejected `\"` inside a string
* the hardcoded UCUM table is gone, replaced by `gofhir/ucum`, which fixed a silent wrong answer on `100 '[degF]' > 50 'Cel'`
* golangci-lint migrated to v2 and pinned; CI asked for `latest` through an action that resolves within v1, so it passed while any current install rejected the config outright

## [1.4.0](https://github.com/gofhir/fhirpath/compare/v1.3.1...v1.4.0) (2026-03-09)


### Features

* auto-infer precision for lowBoundary/highBoundary on Decimal and Quantity ([18ce1ef](https://github.com/gofhir/fhirpath/commit/18ce1efa30bb5738fa917c46a359996ee99e1ff4))


### Bug Fixes

* preserve original string representation in Decimal type ([8878874](https://github.com/gofhir/fhirpath/commit/8878874da02ae97c4dbb13d9b7ee143b37cf9225))

## [1.3.1](https://github.com/gofhir/fhirpath/compare/v1.3.0...v1.3.1) (2026-03-09)


### Bug Fixes

* add spec-mandated timezone offsets to DateTime boundary functions ([803d23f](https://github.com/gofhir/fhirpath/commit/803d23f724da24afe900ce5f49cc25282d903a3e))
* discriminate URI subtypes and complex types in ofType() resolution ([27c77f3](https://github.com/gofhir/fhirpath/commit/27c77f32ac51ceeadb81ad37fc3c819a72957f81))

## [1.3.0](https://github.com/gofhir/fhirpath/compare/v1.2.0...v1.3.0) (2026-03-09)


### Features

* add type-aware polymorphic field resolution for ofType() ([8a2fe45](https://github.com/gofhir/fhirpath/commit/8a2fe45808e0f16ffd8e8b319abe2ef6fc839cb0))
* add TypeArgs support for type specifier function arguments ([0caf6e4](https://github.com/gofhir/fhirpath/commit/0caf6e4b5cc715f2f9b062a992a542088e0c14e0))
* implement lowBoundary() and highBoundary() FHIRPath 2.0 functions ([8869165](https://github.com/gofhir/fhirpath/commit/886916574a4a600d1d5803a2f17165995c57d4a8))

## [1.2.0](https://github.com/gofhir/fhirpath/compare/v1.1.0...v1.2.0) (2026-03-01)


### Features

* add FHIR Model interface for version-specific type resolution ([7f6e07f](https://github.com/gofhir/fhirpath/commit/7f6e07f54c2747f9bbe1b3fe157476deefde10d9))
* wire model.IsResource() via isResourceType helper ([c8e76e2](https://github.com/gofhir/fhirpath/commit/c8e76e2c55548382ec90b52c7603e91cc2431b44))

## [1.1.0](https://github.com/gofhir/fhirpath/compare/v1.0.3...v1.1.0) (2026-03-01)


### Features

* add %rootResource built-in variable support ([#6](https://github.com/gofhir/fhirpath/issues/6)) ([9e8f4cc](https://github.com/gofhir/fhirpath/commit/9e8f4ccab3bc6d6338eb8a489b57c5c3cd80fc72))
* implement aggregate() with $total and $index support ([#8](https://github.com/gofhir/fhirpath/issues/8)) ([382ae63](https://github.com/gofhir/fhirpath/commit/382ae63eec3bde180d5b8dcffe4d382392c73bcc))


### Bug Fixes

* as operator now filters collections instead of requiring singleton ([#7](https://github.com/gofhir/fhirpath/issues/7)) ([b5d4f80](https://github.com/gofhir/fhirpath/commit/b5d4f807b6bd7f7f45868fcdedd024b6435162e0))
* **docs:** per-language menus and improved Quick Start styling ([54d0422](https://github.com/gofhir/fhirpath/commit/54d0422d01b59fa3b5ae11a3e0c79f7c83bdf499))
* **docs:** upgrade Hugo to v0.155.3 and add npm ci step ([8d4a255](https://github.com/gofhir/fhirpath/commit/8d4a2556b61510465d105f9557f5f7d80ba2864b))

## [1.0.3](https://github.com/gofhir/fhirpath/compare/v1.0.2...v1.0.3) (2026-02-17)


### Bug Fixes

* remove gofhir/fhir/r4 dependency from tests ([c3bf7e3](https://github.com/gofhir/fhirpath/commit/c3bf7e3b1a025fccf29ee2c1cda2bfe28dd5f022))

## [1.0.2](https://github.com/gofhir/fhirpath/compare/v1.0.1...v1.0.2) (2026-01-26)


### Bug Fixes

* allow as() function to work on collections ([cf3042e](https://github.com/gofhir/fhirpath/commit/cf3042e3a3eb24f0c17a7b863ed0902707eb0998)), closes [#2](https://github.com/gofhir/fhirpath/issues/2)

## [1.0.1](https://github.com/gofhir/fhirpath/compare/v1.0.0...v1.0.1) (2026-01-24)


### Bug Fixes

* resolve golangci-lint issues ([6021b6e](https://github.com/gofhir/fhirpath/commit/6021b6ee2d6fdaf5985529d64cf295ec949fdf62))

## [0.2.0](https://github.com/robertoAraneda/gofhir/compare/fhirpath/v0.1.0...fhirpath/v0.2.0) (2026-01-17)


### ⚠ BREAKING CHANGES

* Package import paths have changed.

### Features

* initial release ([82ec28c](https://github.com/robertoAraneda/gofhir/commit/82ec28c30a38afb26bbf7b2503945573606da517))


### Code Refactoring

* migrate to multi-module monorepo architecture ([42ae0de](https://github.com/robertoAraneda/gofhir/commit/42ae0de8aa2f98cbe6e94fcef4736a6a0184bfb7))

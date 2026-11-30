package conformance

import (
	"fmt"
	"strings"
)

// Datos de las pruebas de 027 (FP-28). En qmObsFixture, referenceRange[i].low
// es, en orden: mgA, mgB, mg, ug, display, coded, reordered, cm, s, cmp, a, mo,
// bigA, bigB, mg2, bigU (más allá de la cota y sin unidad). El Money y las
// adjudicaciones van aparte, en qmClaimFixture y qmClaimResponseFixture.
const ucumSystem = "http://unitsofmeasure.org"

var qmObsFixture = `{"resourceType":"Observation","status":"final","code":{"text":"c"},"referenceRange":[` + strings.Join([]string{
	`{"low":{"value":1,"unit":"mg","id":"a"}}`,
	`{"low":{"value":1,"unit":"mg","id":"b"}}`,
	`{"low":{"value":1,"unit":"mg"}}`,
	`{"low":{"value":1000,"unit":"ug"}}`,
	`{"low":{"value":1,"unit":"milligram","system":"` + ucumSystem + `","code":"mg"}}`,
	`{"low":{"value":1,"unit":"mg","system":"` + ucumSystem + `","code":"mg"}}`,
	`{"low":{"code":"mg","system":"` + ucumSystem + `","unit":"mg","value":1}}`,
	`{"low":{"value":1,"unit":"cm"}}`,
	`{"low":{"value":1,"unit":"s"}}`,
	`{"low":{"value":1,"unit":"mg","comparator":"<"}}`,
	`{"low":{"value":1,"system":"` + ucumSystem + `","code":"a"}}`,
	`{"low":{"value":12,"system":"` + ucumSystem + `","code":"mo"}}`,
	`{"low":{"value":1e1000,"unit":"mg","id":"a"}}`,
	`{"low":{"value":1e1000,"unit":"mg","id":"b"}}`,
	`{"low":{"value":2,"unit":"mg"}}`,
	`{"low":{"value":1e1000}}`,
}, ",") + `]}`

// qmClaimFixture: item[i].net, en orden: 10 USD id a, 10.0 USD id b, 10 USD con
// la clave currency escrita \u0063urrency, 10 EUR; y item[4].quantity, una
// Quantity de valor 10.
const qmClaimFixture = `{"resourceType":"Claim","status":"active","type":{"text":"c"},"use":"claim","patient":{"reference":"Patient/p"},"created":"2020-01-01","provider":{"reference":"Practitioner/p"},"priority":{"text":"c"},"insurance":[{"sequence":1,"focal":true,"coverage":{"reference":"Coverage/c"}}],"item":[` +
	`{"sequence":1,"productOrService":{"text":"p"},"net":{"value":10,"currency":"USD","id":"a"}},` +
	`{"sequence":2,"productOrService":{"text":"p"},"net":{"value":10.0,"currency":"USD","id":"b"}},` +
	`{"sequence":3,"productOrService":{"text":"p"},"net":{"value":10,"\u0063urrency":"USD","id":"c"}},` +
	`{"sequence":4,"productOrService":{"text":"p"},"net":{"value":10,"currency":"EUR"}},` +
	`{"sequence":5,"productOrService":{"text":"p"},"quantity":{"value":10,"unit":"mg"}}]}`

// qmClaimResponseFixture: adjudication[0] y [1] con el mismo valor y otra
// categoría; [2] con un valor más allá de la cota.
const qmClaimResponseFixture = `{"resourceType":"ClaimResponse","status":"active","type":{"text":"c"},"use":"claim","patient":{"reference":"Patient/p"},"created":"2020-01-01","insurer":{"reference":"Organization/o"},"outcome":"complete","item":[{"itemSequence":1,"adjudication":[` +
	`{"category":{"text":"a"},"value":1},` +
	`{"category":{"text":"b"},"value":1},` +
	`{"category":{"text":"a"},"value":1e1000}]}]}`

// qmRepeatFixture: dos Quantity iguales con una extension cada una.
const qmRepeatFixture = `{"resourceType":"Observation","status":"final","code":{"text":"c"},"referenceRange":[` +
	`{"low":{"value":1,"unit":"mg","extension":[{"url":"http://example.org/first","valueString":"first"}]}},` +
	`{"low":{"value":1,"unit":"mg","extension":[{"url":"http://example.org/second","valueString":"second"}]}}]}`

func qmLow(i int) string { return fmt.Sprintf("Observation.referenceRange[%d].low", i) }
func qmNet(i int) string { return fmt.Sprintf("Claim.item[%d].net", i) }

const qmAdj = "ClaimResponse.item[0].adjudication"

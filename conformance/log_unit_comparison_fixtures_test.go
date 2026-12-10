package conformance

import (
	"fmt"
	"strings"
)

// Datos de las pruebas de 031 (FP-33). En luObsFixture, referenceRange[i].low
// es, en orden: ph (code [pH]), mol (code mol/L), phUnit ([pH] solo en unit),
// molUnit (mol/L solo en unit), phOtherSystem (code [pH] con un system que no
// es UCUM), bare (sin code ni unit: la unidad '1'), bel (code B), phComparator
// (code [pH] con comparator), phNote (code [pH]{x}), phTwo (value 2, code
// [pH]), belNote (code B{y}) y belTwo (value 2, code B). Un SimpleQuantity se
// lee de Claim.item[0].quantity y [1].quantity (luClaimFixture).
const luSystem = "http://unitsofmeasure.org"

const (
	luPH = iota
	luMol
	luPHUnit
	luMolUnit
	luPHOtherSystem
	luBare
	luBel
	luPHComparator
	luPHNote
	luPHTwo
	luBelNote
	luBelTwo
)

var luObsFixture = `{"resourceType":"Observation","status":"final","code":{"text":"c"},"referenceRange":[` + strings.Join([]string{
	`{"low":{"value":1,"unit":"pH","system":"` + luSystem + `","code":"[pH]"}}`,
	`{"low":{"value":0.1,"unit":"mol/L","system":"` + luSystem + `","code":"mol/L"}}`,
	`{"low":{"value":1,"unit":"[pH]"}}`,
	`{"low":{"value":0.1,"unit":"mol/L"}}`,
	`{"low":{"value":1,"system":"http://example.org/units","code":"[pH]"}}`,
	`{"low":{"value":10}}`,
	`{"low":{"value":1,"system":"` + luSystem + `","code":"B"}}`,
	`{"low":{"value":1,"comparator":"<","system":"` + luSystem + `","code":"[pH]"}}`,
	`{"low":{"value":1,"system":"` + luSystem + `","code":"[pH]{x}"}}`,
	`{"low":{"value":2,"system":"` + luSystem + `","code":"[pH]"}}`,
	`{"low":{"value":1,"system":"` + luSystem + `","code":"B{y}"}}`,
	`{"low":{"value":2,"system":"` + luSystem + `","code":"B"}}`,
}, ",") + `]}`

// luClaimFixture: item[0].quantity y item[1].quantity son SimpleQuantity.
var luClaimFixture = `{"resourceType":"Claim","status":"active","type":{"text":"c"},"use":"claim","patient":{"reference":"Patient/p"},"created":"2020-01-01","provider":{"reference":"Practitioner/p"},"priority":{"text":"c"},"insurance":[{"sequence":1,"focal":true,"coverage":{"reference":"Coverage/c"}}],"item":[` +
	`{"sequence":1,"productOrService":{"text":"p"},"quantity":{"value":1,"system":"` + luSystem + `","code":"[pH]"}},` +
	`{"sequence":2,"productOrService":{"text":"p"},"quantity":{"value":0.1,"system":"` + luSystem + `","code":"mol/L"}}]}`

func luLow(i int) string { return fmt.Sprintf("Observation.referenceRange[%d].low", i) }

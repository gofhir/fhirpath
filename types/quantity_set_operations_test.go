package types

import (
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

	ucumlib "github.com/gofhir/ucum/v4"
	ucumfhir "github.com/gofhir/ucum/v4/fhir"

	"github.com/gofhir/fhirpath/internal/ucum"
)

// Plan 028, criterios 2 y 3. El oráculo de 027 (set_operations_diff_test.go)
// compara el índice con el recorrido que decide con stored.Equal(value); aquí
// recibe cantidades generadas en muchas unidades, con las escrituras JSON que
// cambian cómo se lee un objeto (A1, B1). Y = es simétrica y concuerda con el
// orden en los pares generados (criterio 2).

// unitGroups son las unidades del conjunto ucum-common de FHIR que publica
// gofhir/ucum (848 códigos), agrupadas por su forma canónica: dentro de un
// grupo toda unidad convierte a las demás. Quedan fuera las unidades que la
// biblioteca no valida y las que no tienen un factor único (con desfase o
// logarítmicas), que van aparte.
var unitGroups = sync.OnceValue(func() [][]string {
	svc, err := ucumlib.New()
	if err != nil {
		panic(err)
	}
	byCanonical := map[string][]string{}
	for _, code := range ucumfhir.CommonCodes() {
		if svc.Validate(code) != nil || ucum.Special(code) {
			continue
		}
		pair, err := svc.Canonical(1, code)
		if err != nil {
			continue
		}
		byCanonical[pair.Code] = append(byCanonical[pair.Code], code)
	}
	var groups [][]string
	for _, units := range byCanonical {
		if len(units) < 2 {
			continue
		}
		sort.Strings(units)
		groups = append(groups, units)
	}
	// Los grupos más poblados primero, y su código canónico desempata, para que
	// la muestra sea la misma en cada corrida
	sort.Slice(groups, func(i, j int) bool {
		if len(groups[i]) != len(groups[j]) {
			return len(groups[i]) > len(groups[j])
		}
		return groups[i][0] < groups[j][0]
	})
	return groups
})

// spread toma n unidades repartidas a lo largo de la lista, de modo que la muestra
// incluye prefijos pequeños y grandes.
func spread(units []string, n int) []string {
	if len(units) <= n {
		return units
	}
	out := make([]string, 0, n)
	for i := range n {
		out = append(out, units[i*(len(units)-1)/(n-1)])
	}
	return out
}

// generatedValues son valores que convierten exacto, fracciones que se repiten
// con 16 y con 34 lugares, y un número de varios enteros.
var generatedValues = []string{"1", "2.5", "0.001", "1000", "0.0166666666666667", "0.0416666666666666666666666666666667", "3.3333333333333333"}

// familyValues son los valores de las familias del oráculo: uno que convierte
// exacto, y las fracciones que se repiten con 16 y con 34 lugares. Son menos que
// generatedValues porque cada familia se compara con el recorrido completo.
var familyValues = []string{"1", "0.0166666666666667", "0.0416666666666666666666666666666667"}

// writings son las escrituras de una cantidad: la System y los dos objetos FHIR.
func writings(q Quantity) []Value {
	unit := q.Unit()
	return []Value{
		q,
		object(`{"value":` + q.valueText() + `,"unit":"` + unit + `"}`),
		object(`{"value":` + q.valueText() + `,"code":"` + unit + `","system":"` + ucumURL + `"}`),
	}
}

// quantityFamilies arma, por cada grupo de unidades y cada valor, una familia:
// la cantidad en cada unidad (convertida con ConvertTo, que redondea a 34
// lugares donde la conversión repite), cada una en las tres escrituras, y la
// vecina a una unidad en el último lugar. Son los pares exactos y los que
// solo difieren por el redondeo.
func quantityFamilies(groups, perGroup int) [][]Value {
	all := unitGroups()
	families := make([][]Value, 0, len(familyValues)*min(groups, len(all)))
	for _, g := range all[:min(groups, len(all))] {
		units := spread(g, perGroup)
		for _, v := range familyValues {
			base := mustQuantity(v + " '" + units[0] + "'")
			family := writings(base)
			for _, u := range units[1:] {
				converted, ok := base.ConvertTo(u)
				if !ok {
					continue
				}
				family = append(family, writings(converted)...)
				neighbor := NewQuantityFromDecimal(converted.Value().Add(decimal.New(1, -34)), u)
				family = append(family, writings(neighbor)...)
			}
			families = append(families, family)
		}
	}
	return families
}

// extraFamilies son las clases fuera de los grupos lineales: afines, de
// calendario, sin dimensión, sin unidad, más allá de la cota y lo logarítmico.
func extraFamilies() [][]Value {
	return [][]Value{
		{mustQuantity("37 'Cel'"), mustQuantity("310.15 'K'"), mustQuantity("98.6 '[degF]'"), object(`{"value":37,"unit":"Cel"}`), object(`{"value":310.15,"code":"K","system":"` + ucumURL + `"}`)},
		{mustQuantity("0 'Cel'"), mustQuantity("273.15 'K'"), mustQuantity("32 '[degF]'"), mustQuantity("-0 'Cel'")},
		{mustQuantity("1 day"), mustQuantity("1 'd'"), mustQuantity("24 hours"), mustQuantity("24 'h'"), mustQuantity("1440 minutes"), object(`{"value":1,"code":"d","system":"` + ucumURL + `"}`), object(`{"value":24,"unit":"hours"}`)},
		{mustQuantity("1 week"), mustQuantity("1 'wk'"), mustQuantity("7 days"), mustQuantity("7 'd'"), mustQuantity("168 hours")},
		{mustQuantity("1 year"), mustQuantity("12 months"), mustQuantity("365 days"), mustQuantity("365 'd'"), mustQuantity("1 'a'"), mustQuantity("360 days"), mustQuantity("1 month"), mustQuantity("30 days")},
		{mustQuantity("1 hour"), mustQuantity("1 'h'"), mustQuantity("0.0416666666666666666666666666666667 'd'"), mustQuantity("0.0416666666666666666666666666666667 day"), mustQuantity("60 minutes")},
		{mustQuantity("1 minute"), mustQuantity("0.0166666666666667 hours"), mustQuantity("0.0166666666666667 'h'"), mustQuantity("1 'min'"), mustQuantity("60 seconds")},
		{mustQuantity("1 month"), mustQuantity("0.0833333333333333 year"), mustQuantity("1 year")},
		{mustQuantity("500 '%'"), NewInteger(5), mustDecimal("5.0"), mustQuantity("5 '1'"), mustQuantity("0.005 '10*3'"), object(`{"value":500,"unit":"%"}`)},
		{mustQuantity("1 '%'"), mustDecimal("0.01"), mustDecimal("0.0100000000000000000000000000000000001"), mustQuantity("0.01 '1'")},
		{NewQuantityFromDecimal(mustDecimal("5").Value(), ""), mustQuantity("5 'mg'"), mustQuantity("5 'kg'"), NewInteger(5)},
		{mustQuantity("1 '[pH]'"), mustQuantity("0.1 'mol/L'"), mustQuantity("2 '[pH]'"), object(`{"value":1,"code":"[pH]","system":"` + ucumURL + `"}`)},
		{NewQuantityFromDecimal(mustReadDecimal("1e1000").Value(), "mg"), object(`{"value":1e1000,"unit":"mg"}`), object(`{"value":1e1000,"unit":"mg","id":"b"}`), object(`{"value":1e1000,"unit":"g"}`)},
	}
}

// jsonRewrites son las escrituras de un mismo objeto de cantidad: arreglo de un
// elemento por miembro, miembros nulos, miembros repetidos con y sin escape y con
// un primero nulo o un arreglo de nulos, y con tipo distinto (A1 y B1 de 028).
func jsonRewrites() [][]Value {
	const sys = `"system":"` + ucumURL + `"`
	return [][]Value{{
		mustQuantity("5 'mg'"), mustQuantity("0.005 'g'"), mustQuantity("5000 'ug'"),
		object(`{"value":5,"code":"mg",` + sys + `}`),
		object(`{"value":5,"unit":"mg"}`),
		object(`{"value":5,"code":"mg",` + sys + `,"id":"z"}`),
		object(`{"value":[5],"code":"mg",` + sys + `}`),
		object(`{"value":5,"code":["mg"],` + sys + `}`),
		object(`{"value":5,"code":"mg","system":["` + ucumURL + `"]}`),
		object(`{"value":5,"unit":["mg"]}`),
		object(`{"value":5,"code":"mg",` + sys + `,"unit":null}`),
		object(`{"value":5,"code":"mg","system":null}`),
		object(`{"value":5,"code":null,"unit":"mg"}`),
		object(`{"value":5,"code":null,"code":"mg",` + sys + `}`),
		object(`{"value":null,"value":5,"code":"mg",` + sys + `}`),
		object(`{"value":5,"code":"x","code":"mg",` + sys + `}`),
		object(`{"value":5,"code":null,"code":"mg",` + sys + `}`),
		object(`{"value":5,"value":null,"code":"mg",` + sys + `}`),
		object(`{"value":[null],"value":5,"code":"mg",` + sys + `}`),
		object(`{"value":5,"code":[null],"code":"mg",` + sys + `}`),
		object(`{"value":5,"code":"mg","code":"x",` + sys + `}`),
		object(`{"value":5,"code":"mg",` + sys + `,"system":null}`),
		typed(`{"value":5,"code":"mg",`+sys+`}`, "Quantity"),
		typed(`{"value":5,"code":"mg",`+sys+`}`, "Identifier"),
		typed(`{"value":[5],"code":"mg",`+sys+`}`, "Quantity"),
		typed(`{"value":5,"code":null,"code":"mg",`+sys+`}`, "Quantity"),
		typed(`{"value":5,"unit":"mg"}`, "Age"),
	}, {
		// sin dimensión: el 5 escrito como número, como cantidad y como objeto
		NewInteger(5), mustDecimal("5.0"), mustQuantity("5 '1'"), mustQuantity("500 '%'"),
		object(`{"value":5}`), object(`{"value":[5]}`), object(`{"value":5,"unit":"1"}`), object(`{"value":[5],"unit":"1"}`),
		object(`{"value":5,"unit":null}`), object(`{"value":5,"unit":"1","unit":"mg"}`), object(`{"value":5,"unit":null,"unit":"1"}`),
		typed(`{"value":5}`, "Quantity"), typed(`{"value":5}`, "Identifier"), typed(`{"value":[5]}`, "Identifier"),
		object(`{"value":5,"currency":"USD"}`), object(`{"value":[5],"currency":"USD"}`), object(`{"value":5,"currency":"USD","currency":null}`),
		object(`{"value":5.0,"currency":"USD"}`), object(`{"value":5,"currency":["USD"]}`), object(`{"value":5,"currency":null,"currency":"USD"}`),
	}, {
		// más allá de la cota, y sin unidad
		object(`{"value":1e1000,"unit":"mg"}`), object(`{"value":[1e1000],"unit":"mg"}`), object(`{"value":1e1000,"unit":["mg"]}`),
		object(`{"value":1e1000,"unit":null,"unit":"mg"}`), typed(`{"value":1e1000,"unit":"mg"}`, "Identifier"),
		object(`{"value":1e1000}`), NewQuantityFromDecimal(mustReadDecimal("1e1000").Value(), "mg"),
		mustQuantity("1 'mg'"), mustQuantity("5 'mg'"),
	}}
}

// TestQuantityFamiliesMatchTheReferenceBelowTheThreshold: cada familia sola, con
// el umbral del índice bajado para que ella lo supere, en los dos órdenes de
// inserción.
func TestQuantityFamiliesMatchTheReference(t *testing.T) {
	families := append(append(quantityFamilies(6, 3), extraFamilies()...), jsonRewrites()...)
	withIndexFrom(t, 4, func() {
		for i, family := range families {
			reversed := make(Collection, len(family))
			for j, v := range family {
				reversed[len(family)-1-j] = v
			}
			checkSetOperations(t, fmt.Sprintf("family %d", i), family, reversed)
			checkSetOperations(t, fmt.Sprintf("family %d with itself", i), family, family[:len(family)/2])
		}
	})
}

// TestQuantityFamiliesAboveAndBelowTheDefaultThreshold: colecciones tomadas de
// todas las familias a la vez, de uno a cada lado del umbral por defecto.
func TestQuantityFamiliesAboveAndBelowTheDefaultThreshold(t *testing.T) {
	families := append(append(quantityFamilies(3, 3), extraFamilies()...), jsonRewrites()...)
	rng := rand.New(rand.NewSource(28))
	sizes := []int{indexFrom - 1, indexFrom + 1}
	for _, n := range sizes {
		for round := range 2 {
			c, other := drawSet(rng, families, n), drawSet(rng, families, n/2+1)
			checkSetOperations(t, fmt.Sprintf("n=%d round=%d", n, round), c, other)
		}
	}
	// una familia entera, con relleno que lleva la colección sobre el umbral, al
	// comienzo, en medio y al final del relleno
	for i, family := range jsonRewrites() {
		for _, size := range []int{indexFrom - 1, indexFrom + 1} {
			filler := fillerStrings("f", size)
			for _, at := range []int{0, len(filler) / 2, len(filler)} {
				c := append(append(append(Collection{}, filler[:at]...), family...), filler[at:]...)
				checkSetOperations(t, fmt.Sprintf("rewrite family %d size %d at %d", i, size, at), c, Collection(family))
			}
		}
	}
}

// TestQuantityPairsAreSymmetricAndOrderedLikeEquals (criterio 2): para cada
// par generado sobre unidades racionales, a = b es lo mismo que b = a, y donde
// Compare responde en los dos sentidos, (Compare == 0) es a = b y los dos
// sentidos son opuestos.
func TestQuantityPairsAreSymmetricAndOrderedLikeEquals(t *testing.T) {
	var quantities []Quantity
	for _, g := range unitGroups()[:8] {
		for _, u := range spread(g, 3) {
			for _, v := range generatedValues[1:6] {
				quantities = append(quantities, mustQuantity(v+" '"+u+"'"))
			}
		}
	}
	// las unidades de calendario, que convierten por su tabla, y las afines
	for _, u := range []string{"year", "month", "week", "day", "hour", "minute", "second", "millisecond"} {
		for _, v := range generatedValues {
			quantities = append(quantities, mustQuantity(v+" "+u))
		}
	}
	for _, u := range []string{"Cel", "K", "[degF]"} {
		for _, v := range []string{"37", "310.15", "98.6", "0", "-40", "0.0166666666666667"} {
			quantities = append(quantities, mustQuantity(v+" '"+u+"'"))
		}
	}
	// Sin cruzar todos con todos: cada cantidad contra las de su misma
	// dimensión y valor cercano ocurre dentro de la muestra, y el barrido toma
	// un paso fijo del resto
	var pairs, equal, ordered int
	for i, a := range quantities {
		for j := i; j < len(quantities); j += 1 + (j-i)%3 {
			b := quantities[j]
			pairs++
			ab, ba := a.Equal(b), b.Equal(a)
			if ab != ba {
				t.Errorf("%s = %s is %v, but the reverse is %v (plan 028 criterion 2)", a.String(), b.String(), ab, ba)
			}
			if ab {
				equal++
			}
			cmpAB, errAB := a.Compare(b)
			cmpBA, errBA := b.Compare(a)
			if errAB != nil || errBA != nil {
				continue
			}
			ordered++
			if cmpAB != -cmpBA {
				t.Errorf("Compare(%s, %s) = %d, but the reverse is %d", a.String(), b.String(), cmpAB, cmpBA)
			}
			if (cmpAB == 0) != ab {
				// Una unidad de año o de mes con una UCUM da = falso y Compare no definido;
				// donde Compare responde, concuerda con =
				t.Errorf("Compare(%s, %s) = %d, but = is %v", a.String(), b.String(), cmpAB, ab)
			}
		}
	}
	if equal < len(quantities)/2 || ordered < 1000 {
		t.Errorf("%d pairs, %d equal, %d ordered: the sweep tests too little", pairs, equal, ordered)
	}
}

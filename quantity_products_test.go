package fhirpath_test

import "testing"

// Plan 048 (FP-39): una cantidad por o entre otra, exacta. Los valores se
// escriben a mano: el factor de cada par es el de los prefijos de UCUM, y un
// cociente que no termina va a 16 lugares, como / de Decimal.
func TestQuantityProductsAreExact(t *testing.T) {
	patient := []byte(`{"resourceType":"Patient"}`)

	cases := []struct {
		expr string
		want string
	}{
		{"0.1 'mg' * 0.2 'h'", "0.02 'mg.h'"},
		{"(0.1 'mg' * 0.2 'h') = 0.02 'mg.h'", "true"},
		{"-0.1 'mg' * 0.2 'h'", "-0.02 'mg.h'"},
		{"0 'mg' * 3 'h'", "0 'mg.h'"},
		{"0.7 'g' / 0.1 'mg'", "7000 '1'"},
		{"9007199254740993 'mg' * 1 'h'", "9007199254740993 'mg.h'"},
		{"1 'm' / 3 'cm'", "33.3333333333333333 '1'"},
		{"-1 'm' / 3 'cm'", "-33.3333333333333333 '1'"},
		{"2 'm' / 3 's'", "0.6666666666666667 'm.s-1'"},
		{"1 'g' * 1 'mg'", "1000 'mg2'"},
		{"2 'cm' * 2 'm'", "400 'cm2'"},
		{"12 'cm2' / 3 'cm'", "4 'cm'"},
		{"2.50 'mg' * 2 'h'", "5 'mg.h'"},
		// La biblioteca no junta unidades distintas
		{"1 'h' * 1 '/d'", "1 'h.d-1'"},
		// m1001 is past the largest exponent, so the result stays in the
		// canonical unit: 1/3600 does not end, and a product goes to 34 places
		{"1 'm999/h' * 1 'm2'", "0.0002777777777777777777777777777778 'm1001.s-1'"},
		{"1 'm999/h' / 1 '/m2'", "0.0002777777777777778 'm1001.s-1'"},
		{"2 'mg' / 0 'h'", "EMPTY"},
		{"2 'mg' * 1 'year'", "EMPTY"},
		{"2 'Cel' * 1 'm'", "EMPTY"},
		{"2 '[pH]' / 1 'm'", "EMPTY"},
		{"2 'foo' * 1 'm'", "EMPTY"},
		{"2 'm)/(s' * 1 'm'", "EMPTY"},
		// UCUM §8: el cero no es una unidad (FP-51)
		{"2 'm' * 3 '0'", "EMPTY"},
		{"2 'm' / 3 '0'", "EMPTY"},
	}

	for _, tc := range cases {
		t.Run(tc.expr, func(t *testing.T) {
			if got := evaluateScalar(t, tc.expr, patient); got != tc.want {
				t.Errorf("%s = %s, want %s", tc.expr, got, tc.want)
			}
		})
	}
}

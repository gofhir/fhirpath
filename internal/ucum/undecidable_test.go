package ucum

import "testing"

// Plan 031 (FP-33): un par de unidades es indecidible cuando la biblioteca da
// NotRational para él; los valores esperados salen del plan §5 y §7, no de
// correr el código. Las anotaciones finales ({x}) no cambian de escala.
func TestUndecidable(t *testing.T) {
	tests := []struct {
		from, to string
		want     bool
	}{
		{"[pH]", "mol/L", true},
		{"mol/L", "[pH]", true},
		{"B", "dB", true},
		{"dB", "B", true},
		{"Np", "B", true},
		{"B[W]", "W", true},
		{"B[W]", "B[kW]", true},
		{"%[slope]", "deg", true},
		{"deg", "%[slope]", true},
		{"[m/s2/Hz^(1/2)]", "m2/s3", true},
		// la misma escala, con una anotación final
		{"[pH]", "[pH]{x}", false},
		{"[pH]{x}", "[pH]", false},
		{"[pH]{x}", "[pH]{y}", false},
		{"B", "B{y}", false},
		{"B[W]{y}", "B[W]", false},
		// lineal, con desplazamiento y de otra dimensión
		{"m", "cm", false},
		{"Cel", "[degF]", false},
		{"Cel", "K", false},
		{"cm", "s", false},
		{"[pH]", "cm", false},
		{"[pH]", "[pH]", false},
		{"", "[pH]", false},
		// una anotación sola, o dentro de otra, no se quita
		{"{tbl}", "{cells}", false},
		{"10*3{cells}", "10*3", false},
	}
	for _, tt := range tests {
		if got := Undecidable(tt.from, tt.to); got != tt.want {
			t.Errorf("Undecidable(%q, %q) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
		// el segundo cálculo sale de la caché y no cambia
		if got := Undecidable(tt.from, tt.to); got != tt.want {
			t.Errorf("Undecidable(%q, %q), cached = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestSameScale(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"[pH]", "[pH]", true},
		{"[pH]", "[pH]{x}", true},
		{"[pH]{x}", "[pH]{y}", true},
		{"B", "B{y}", true},
		{"[pH]{x}{y}", "[pH]{x}", false},
		{"[pH]", "B", false},
		{"{tbl}", "", false},
		{"{tbl}", "{cells}", false},
		{"[pH]{[x]}", "[pH]", false},
		{"([pH])", "[pH]", false},
		{"10*3{cells}", "10*3", true},
		{"10*3{cells}", "10*6", false},
		// Una llave abierta antes de la última: la anotación es {x{y}, que tiene
		// una llave dentro, y no se quita (code review 031, R2)
		{"B{x{y}", "B{x{z}", false},
		{"B{x{y}", "B{x", false},
		// Una anotación anterior cerrada no impide quitar la final
		{"m{a}.B{x}", "m{a}.B", true},
		// Una llave que cierra antes de abrir: las cuentas son iguales pero el
		// orden no, y la anotación final no se quita (code review 031, R4)
		{"B}{x{y}", "B}{x{z}", false},
	}
	for _, tt := range tests {
		if got := SameScale(tt.a, tt.b); got != tt.want {
			t.Errorf("SameScale(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

// La caché está acotada: unidades de la entrada no la hacen crecer sin fin, y
// una respuesta no se confunde con la de otro par.
func TestUndecidableCacheIsBounded(t *testing.T) {
	for i := 0; i < maxFactors+100; i++ {
		Undecidable("[pH]", "mol/L"+"{"+string(rune('a'+i%26))+string(rune('a'+(i/26)%26))+string(rune('a'+(i/676)%26))+"}")
	}
	if got := factorCount.Load(); got > maxFactors {
		t.Errorf("factorCount = %d after %d new pairs, want at most %d", got, maxFactors+100, maxFactors)
	}
	if !Undecidable("[pH]", "mol/L") || Undecidable("m", "cm") {
		t.Error("answers changed after the cache filled")
	}
}

// Las tres cachés comparten un mapa: la respuesta de una no puede leerse como
// la de otra, aunque las unidades, que vienen de la entrada, contengan el
// separador de una clave armada con texto (code review 031, R3). "d2" es una
// unidad válida (día al cuadrado); "m\x00cm" no lo es, y Factor debe decirlo.
func TestCachesDoNotCollide(t *testing.T) {
	forgetFactors(t)
	Undecidable("m", "cm")
	if factor, err := Factor("d2", "m\x00cm"); err == nil {
		t.Errorf("Factor(d2, m\\x00cm) after Undecidable(m, cm) = %v, nil; want the library's error", factor)
	}
	forgetFactors(t)
	if _, err := Step("[degF]", "K"); err != nil {
		t.Fatalf("Step([degF], K): %v", err)
	}
	if factor, err := Factor("step", "[degF]\x00K"); err == nil {
		t.Errorf("Factor(step, [degF]\\x00K) after Step([degF], K) = %v, nil; want the library's error", factor)
	}
	forgetFactors(t)
	Factor("d2\x00m", "cm")
	if Undecidable("m", "cm") {
		t.Errorf("Undecidable(m, cm) after Factor(d2\\x00m, cm) = true; want false, m and cm convert")
	}
}

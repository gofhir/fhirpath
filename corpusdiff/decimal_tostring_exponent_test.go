package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath"
)

// Plan 039 (T4): toString() de un decimal escrito con exponente, metamórfico
// sobre los decimales de los ejemplos oficiales de R4, R4B y R5. De cada número
// JSON de un decimal se hacen reescrituras que conservan su escala (coeficiente
// con e-<escala>, E mayúscula, e+0, mantisa corrida) y el texto esperado de
// toString() sale del número original y de sus dígitos, con una función de
// prueba que no usa ninguna librería decimal: la forma String de 2.0.0 y 3.0.0
// ("(\\+|-)?\d+(.\d+)?") no lleva exponente y conserva los lugares escritos.
//
// El portador del número es fijo (un RiskAssessment, que los tres paquetes
// definen con probability[x]): el número viene del ejemplo, no el recurso.
// R4/R4B y R5 comparten la regex de decimal de R4: la de R5 es informativa y
// está mal escrita (SPEC-5), así que no se usa.

// fhirDecimal es la regex de FHIR R4 y R4B para un decimal JSON.
var fhirDecimal = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?$`)

// digitsOf parte un número JSON sin exponente en signo, dígitos significativos
// y lugares después de la coma; ok es false si lleva exponente o no es de FHIR.
func digitsOf(token string) (negative bool, sig string, places int, ok bool) {
	if !fhirDecimal.MatchString(token) || strings.ContainsAny(token, "eE") {
		return false, "", 0, false
	}
	negative = strings.HasPrefix(token, "-")
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(token, "-"), ".")
	sig = strings.TrimLeft(whole+fraction, "0")
	if sig == "" {
		sig = "0"
	}
	return negative, sig, len(fraction), true
}

// expectedPlain es el texto de toString() del número escrito, de sus dígitos:
// el mismo número sin signo si es cero (FP-11 decide el cero negativo después
// y aquí un cero con exponente se escribe como lo escribe un Quantity).
func expectedPlain(token string) string {
	if strings.HasPrefix(token, "-") && strings.Trim(strings.NewReplacer("-", "", ".", "").Replace(token), "0") == "" {
		return strings.TrimPrefix(token, "-")
	}
	return token
}

// rewrites devuelve las formas con exponente del mismo número y escala.
func rewrites(token string) []string {
	negative, sig, places, ok := digitsOf(token)
	if !ok {
		return nil
	}
	sign := ""
	if negative {
		sign = "-"
	}
	exp := fmt.Sprintf("-%d", places)
	if places == 0 {
		exp = "0"
	}
	forms := []string{
		sign + sig + "e" + exp,
		sign + sig + "E" + exp,
		token + "e+0",
		token + "E-0",
	}
	if len(sig) > 1 {
		// mantisa de un dígito antes de la coma: el exponente compensa
		forms = append(forms, fmt.Sprintf("%s%s.%se%d", sign, sig[:1], sig[1:], len(sig)-1-places))
	}
	var out []string
	for _, form := range forms {
		if form != token && fhirDecimal.MatchString(form) {
			out = append(out, form)
		}
	}
	return out
}

// Los pisos, medidos en los paquetes fijados: decimales distintos sin exponente,
// con exponente y reescrituras evaluadas, por versión. La corrida entera lee
// todos los decimales distintos de los ejemplos; con -short se toma una muestra
// acotada de los que no llevan exponente (decimalShortSample), pero siempre
// todos los que ya lo llevan.
const decimalShortSample = 100

var decimalTokenFloors = map[string]int{"r4": 386, "r4b": 393, "r5": 408}

// decimalExponentCounts: los decimales que los ejemplos fijados ya escriben con
// exponente, medidos: un conteo exacto, no un piso
var decimalExponentCounts = map[string]int{"r4": 3, "r4b": 3, "r5": 3}
var decimalRewriteFloors = map[string]int{"r4": 1908, "r4b": 1943, "r5": 2014}

// decimalShortRewriteFloor: reescrituras evaluadas por versión con -short.
const decimalShortRewriteFloor = 400

// hasExponentNumber dice si los bytes de un archivo pueden tener un número JSON
// con exponente como valor (dígito, e o E, dígito o signo, tras ':', ',' o '['):
// sirve para no saltarse en modo corto un archivo que tiene uno. Un recorrido de
// bytes a mano: una expresión regular cuesta minutos bajo -race en los ejemplos.
func hasExponentNumber(data []byte) bool {
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' }
	for i := 1; i+1 < len(data); i++ {
		if (data[i] != 'e' && data[i] != 'E') || !isDigit(data[i-1]) || !isDigit(data[i+1]) && data[i+1] != '+' && data[i+1] != '-' {
			continue
		}
		j := i - 1
		for j >= 0 && (isDigit(data[j]) || data[j] == '.' || data[j] == '-') {
			j--
		}
		for j >= 0 && (data[j] == ' ' || data[j] == '\n' || data[j] == '\t' || data[j] == '\r') {
			j--
		}
		if j >= 0 && (data[j] == ':' || data[j] == ',' || data[j] == '[') {
			return true
		}
	}
	return false
}

// expectedPlainExp es el texto de toString() de un número JSON con exponente,
// de sus dígitos y su exponente (sin librería decimal): la coma se corre, los
// ceros de la mantisa se conservan, un cero con lugares los conserva y sin
// ellos es 0. Pasado el rango del motor, el texto.
func expectedPlainExp(token string) (string, bool) {
	m := fhirDecimal.FindStringSubmatch(token)
	if len(m) < 4 || m[3] == "" {
		return "", false
	}
	mantissa, exponentText, _ := strings.Cut(strings.ToLower(token), "e")
	negative := strings.HasPrefix(mantissa, "-")
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(mantissa, "-"), ".")
	exponent, err := strconv.Atoi(strings.TrimPrefix(exponentText, "+"))
	if err != nil {
		return "", false
	}
	scale := len(fraction) - exponent // lugares después de la coma
	digits := strings.TrimLeft(whole+fraction, "0")
	zero := digits == ""
	// ReadDecimal toma un cero escrito más allá de DecimalDigits al borde del
	// rango (normalizedZero: 1000 lugares, o 0 con un exponente positivo
	// mayor), y un valor cuyos lugares pasados el borde son todos ceros, a la
	// escala del borde (withinScale); lo demás fuera del rango es el texto
	if zero {
		scale = min(scale, 1000)
	} else if scale > 1000 {
		trailing := len(digits) - len(strings.TrimRight(digits, "0"))
		if excess := scale - 1000; trailing >= excess {
			digits, scale = digits[:len(digits)-excess], 1000
		}
	}
	if scale > 1000 || !zero && len(digits)-scale > 1000 {
		return token, true // fuera del rango: el texto
	}
	var out string
	switch {
	case zero && scale <= 0:
		return "0", true
	case zero:
		out = "0." + strings.Repeat("0", scale)
	case scale <= 0:
		out = digits + strings.Repeat("0", -scale)
	default:
		if len(digits) <= scale {
			digits = strings.Repeat("0", scale-len(digits)+1) + digits
		}
		out = digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	}
	if negative && !zero {
		out = "-" + out
	}
	return out, true
}

func TestToStringOfAnExponentRewriteOfTheCorpusDecimals(t *testing.T) {
	cache := filepath.Join("..", "build", "corpusdiff", "cache")
	names := make([]string, 0, len(versions))
	for name := range versions {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		version := versions[name]
		t.Run(name, func(t *testing.T) {
			required := os.Getenv("FHIRPATH_CORPUS_REQUIRED") != ""
			dir, err := fetch(cache, version.core)
			if err != nil && required && !errors.Is(err, errNotPinned) {
				t.Fatalf("FHIRPATH_CORPUS_REQUIRED is set and the package is unavailable: %v", err)
			}
			coreDir := fetchedOrSkip(t, dir, err)
			exDir, err := fetch(cache, version.examples)
			if err != nil && required && !errors.Is(err, errNotPinned) {
				t.Fatalf("FHIRPATH_CORPUS_REQUIRED is set and the package is unavailable: %v", err)
			}
			examplesDir := fetchedOrSkip(t, exDir, err)

			schema := loadQuantitySchema(t, coreDir)
			files, err := filepath.Glob(filepath.Join(examplesDir, "*.json"))
			if err != nil || len(files) == 0 {
				t.Fatalf("no examples in %s: %v", examplesDir, err)
			}
			sort.Strings(files)

			// los decimales distintos, en orden de documento: sin exponente (con
			// muestra en modo corto) y con exponente (todos)
			short := testing.Short()
			seen := map[string]bool{}
			var plain, withExponent []string
			for _, file := range files {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if short && len(plain) >= decimalShortSample && !hasExponentNumber(data) {
					continue
				}
				schema.walkResourceWith(data, &placeVisitor{token: func(declared, _ string, inMeta bool, raw []byte) {
					token := string(raw)
					if declared != "decimal" || inMeta || seen[token] {
						return
					}
					if strings.ContainsAny(token, "eE") {
						seen[token] = true
						withExponent = append(withExponent, token)
					} else if !short || len(plain) < decimalShortSample {
						seen[token] = true
						plain = append(plain, token)
					}
				}})
			}

			model := version.model()
			carrier := `{"resourceType":"RiskAssessment","status":"final","subject":{"reference":"Patient/p"},"prediction":[{"probabilityDecimal":%s}]}`
			toString := fhirpath.MustCompile("RiskAssessment.prediction.probability.toString()")
			converts := fhirpath.MustCompile("RiskAssessment.prediction.probability.toString().toDecimal() = RiskAssessment.prediction.probability")
			evaluated := map[string]bool{}
			check := func(token, from, want string, roundTrip bool) {
				doc := fmt.Sprintf(carrier, token)
				got, err := toString.EvaluateWithOptions([]byte(doc), fhirpath.WithModel(model))
				if err != nil || len(got) != 1 || got[0].Type() != "String" || got[0].String() != want {
					t.Errorf("%s: %s (from %s).toString() = %v (%v), want %s", name, token, from, got, err, want)
					return
				}
				if token == from {
					evaluated[token] = true // un token original, evaluado y correcto
				}
				if !roundTrip {
					return
				}
				// vuelve por toDecimal() al mismo valor
				back, err := converts.EvaluateWithOptions([]byte(doc), fhirpath.WithModel(model))
				if err != nil || back.String() != "[true]" {
					t.Errorf("%s: %s (from %s).toString().toDecimal() equals the value: %v (%v)", name, token, from, back, err)
				}
			}
			counted := 0
			for _, token := range plain {
				want := expectedPlain(token)
				for _, form := range rewrites(token) {
					check(form, token, want, true)
					counted++
				}
			}
			// los que el ejemplo ya escribe con exponente, directo
			for _, token := range withExponent {
				want, ok := expectedPlainExp(token)
				if !ok {
					t.Errorf("%s: %s is no decimal with an exponent", name, token)
					continue
				}
				check(token, token, want, strings.Trim(want, "0123456789.-") == "" && len(want) < 1000)
				counted++
			}
			// en todo modo: el conjunto de los tokens que el ejemplo ya escribe con exponente, evaluados (registrado dentro de
			// check, tras evaluar) es exactamente el hallado, y tiene el tamaño medido
			for _, token := range withExponent {
				if !evaluated[token] {
					t.Errorf("%s: the original exponent token %s was not evaluated", name, token)
				}
			}
			if len(evaluated) != len(withExponent) || len(withExponent) != decimalExponentCounts[name] {
				t.Errorf("%s: %d original exponent tokens evaluated of %d collected, want exactly %d", name, len(evaluated), len(withExponent), decimalExponentCounts[name])
			}
			t.Logf("%s: %d decimals without an exponent, %d with one, %d evaluated (short: %v)", name, len(plain), len(withExponent), counted, short)
			plainFloor, rewriteFloor := decimalTokenFloors[name], decimalRewriteFloors[name]
			if short {
				plainFloor, rewriteFloor = decimalShortSample, decimalShortRewriteFloor
			}
			if len(plain) < plainFloor {
				t.Errorf("%s: %d decimals without an exponent sampled, want at least %d", name, len(plain), plainFloor)
			}
			if counted < rewriteFloor {
				t.Errorf("%s: %d evaluations, want at least %d", name, counted, rewriteFloor)
			}
		})
	}
}

func TestTheExponentRewritesKeepTheNumber(t *testing.T) {
	// la función de prueba contra casos escritos a mano
	for token, want := range map[string][]string{
		"1.5":  {"15e-1", "15E-1", "1.5e+0", "1.5E-0", "1.5e0"},
		"75":   {"75e0", "75E0", "75e+0", "75E-0", "7.5e1"},
		"0.50": {"50e-2", "50E-2", "0.50e+0", "0.50E-0", "5.0e-1"},
		"-0.0": {"-0e-1", "-0E-1", "-0.0e+0", "-0.0E-0"},
		"100":  {"100e0", "100E0", "100e+0", "100E-0", "1.00e2"},
	} {
		got := rewrites(token)
		sort.Strings(got)
		sort.Strings(want)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("rewrites(%s) = %v, want %v", token, got, want)
		}
	}
	if got := expectedPlain("-0.0"); got != "0.0" {
		t.Errorf("expectedPlain(-0.0) = %s, want 0.0", got)
	}
	for token, want := range map[string]string{
		"1.5e2": "150", "1.50e1": "15.0", "1E-17": "0." + strings.Repeat("0", 16) + "1",
		"1.000000000000000000E-245": "0." + strings.Repeat("0", 244) + "1" + strings.Repeat("0", 18),
		"-0e-3":                     "0.000", "0.0e5": "0", "12.5e-3": "0.0125", "-1.5E+2": "-150", "1e1000": "1e1000",
		// el decodificador toma un cero pasado DecimalDigits al borde del rango
		// (ReadDecimal, normalizedZero) y quita los ceros pasados el borde
		"0e-1001": "0." + strings.Repeat("0", 1000), "10e-1001": "0." + strings.Repeat("0", 999) + "1",
		"1e-1001": "1e-1001", "0e2000": "0",
	} {
		if got, ok := expectedPlainExp(token); !ok || got != want {
			t.Errorf("expectedPlainExp(%s) = %q, want %q", token, got, want)
		}
	}
}

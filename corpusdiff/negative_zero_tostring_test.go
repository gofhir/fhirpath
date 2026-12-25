package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gofhir/fhirpath"
)

// Plan 040 (T3): toString() de un cero negativo, metamórfico sobre los decimales
// cero (sin exponente) de los ejemplos oficiales de R4, R4B y R5. De cada cero
// escrito x se hace la reescritura de signo -x: un cero escrito con signo y sin
// exponente conserva su texto en value.toString() (H2), y la negación -(value),
// del original y de la reescritura, es x sin signo y con los lugares escritos
// (H1). Los esperados salen del texto del token, a mano.
//
// Es barato en modo corto y en el completo: solo se leen y se caminan los
// archivos que traen un número cero (hasZeroNumber), y el conjunto evaluado,
// registrado dentro de la comprobación, es exactamente el hallado y tiene el
// tamaño medido por versión.

// negativeZeroCounts: los decimales cero sin exponente que los ejemplos fijados
// escriben, distintos, medidos: un conteo exacto, no un piso.
var negativeZeroCounts = map[string]int{"r4": 2, "r4b": 2, "r5": 3}

// hasZeroNumber dice si los bytes de un archivo pueden tener un número JSON cero
// sin exponente como valor (0, 0.0, -0.00…, tras ':', ',' o '['): sirve para no
// leer con el esquema un archivo que no tiene uno. Un recorrido de bytes a mano,
// como hasExponentNumber.
func hasZeroNumber(data []byte) bool {
	isNumber := func(c byte) bool {
		return c >= '0' && c <= '9' || c == '.' || c == '-' || c == 'e' || c == 'E' || c == '+'
	}
	for i := 0; i < len(data); i++ {
		if data[i] != '-' && (data[i] < '0' || data[i] > '9') {
			continue
		}
		j := i - 1
		for j >= 0 && (data[j] == ' ' || data[j] == '\n' || data[j] == '\t' || data[j] == '\r') {
			j--
		}
		if j < 0 || (data[j] != ':' && data[j] != ',' && data[j] != '[') {
			// no empieza un valor: se salta la corrida de número, no se vuelve a mirar
			for i+1 < len(data) && isNumber(data[i+1]) {
				i++
			}
			continue
		}
		end := i
		for end < len(data) && isNumber(data[end]) {
			end++
		}
		run := strings.TrimPrefix(string(data[i:end]), "-")
		if run != "" && strings.Trim(run, "0.") == "" && strings.Contains(run, "0") {
			return true
		}
		i = end - 1
	}
	return false
}

// zeroTokenBase da el texto de un cero decimal sin exponente sin su signo, y
// ok es false si el token no es un cero así.
func zeroTokenBase(token string) (string, bool) {
	if !fhirDecimal.MatchString(token) || strings.ContainsAny(token, "eE") {
		return "", false
	}
	base := strings.TrimPrefix(token, "-")
	if strings.Trim(base, "0.") != "" {
		return "", false
	}
	return base, true
}

func TestToStringOfASignRewriteOfTheCorpusZeroDecimals(t *testing.T) {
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

			// los decimales cero distintos, en orden de documento
			started := time.Now()
			seen := map[string]bool{}
			var zeros []string
			for _, file := range files {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if !hasZeroNumber(data) {
					continue
				}
				schema.walkResourceWith(data, &placeVisitor{token: func(declared, _ string, inMeta bool, raw []byte) {
					token := string(raw)
					if _, ok := zeroTokenBase(token); declared != "decimal" || inMeta || seen[token] || !ok {
						return
					}
					seen[token] = true
					zeros = append(zeros, token)
				}})
			}

			readTime := time.Since(started)
			model := version.model()
			carrier := `{"resourceType":"RiskAssessment","status":"final","subject":{"reference":"Patient/p"},"prediction":[{"probabilityDecimal":%s}]}`
			evaluate := func(expr, doc string) (string, error) {
				got, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(doc), fhirpath.WithModel(model))
				if err != nil || len(got) != 1 || got[0].Type() != "String" {
					return got.String(), err
				}
				return got[0].String(), nil
			}
			held := "RiskAssessment.prediction.probability"
			// las evaluaciones correctas, por ruta y por token: cada ruta es un
			// conjunto aparte, y cada uno debe ser exactamente el hallado
			routes := []string{"original read", "signed read", "original negation", "signed negation", "double negation"}
			evaluated := map[string]map[string]bool{}
			for _, route := range routes {
				evaluated[route] = map[string]bool{}
			}
			for _, token := range zeros {
				base, _ := zeroTokenBase(token)
				check := func(route, doc, expr, want string) {
					if got, err := evaluate(expr, doc); err != nil || got != want {
						t.Errorf("%s: %s [%s] over %s = %q (%v), want %q", name, expr, route, doc, got, err, want)
						return
					}
					evaluated[route][token] = true
				}
				// la reescritura de signo conserva su texto; la original, el suyo
				check("signed read", fmt.Sprintf(carrier, "-"+base), held+".toString()", "-"+base)
				check("original read", fmt.Sprintf(carrier, token), held+".toString()", token)
				// la negación, de la original y de la reescritura, es el cero sin signo
				check("original negation", fmt.Sprintf(carrier, token), "(-"+held+").toString()", base)
				check("signed negation", fmt.Sprintf(carrier, "-"+base), "(-"+held+").toString()", base)
				check("double negation", fmt.Sprintf(carrier, token), "(-(-"+held+")).toString()", base)
			}
			for _, route := range routes {
				for _, token := range zeros {
					if !evaluated[route][token] {
						t.Errorf("%s: the zero token %s was not evaluated by the %s route", name, token, route)
					}
				}
				if len(evaluated[route]) != len(zeros) || len(zeros) != negativeZeroCounts[name] {
					t.Errorf("%s: %d zero tokens evaluated by the %s route of %d collected (%v), want exactly %d", name, len(evaluated[route]), route, len(zeros), zeros, negativeZeroCounts[name])
				}
			}
			t.Logf("%s: %d zero decimals evaluated %v by each of %d routes, %d files read and walked in %v (short: %v)", name, len(zeros), zeros, len(routes), len(files), readTime, testing.Short())
		})
	}
}

func TestHasZeroNumberFindsAZeroValue(t *testing.T) {
	for doc, want := range map[string]bool{
		`{"a": 0}`: true, `{"a":0.0}`: true, `{"a":[1,-0.00]}`: true, `{"a":1.0}`: false, `{"a":"0"}`: false,
		`{"a":10}`: false, `{"a":0e2}`: false, `{"a":1,"b":
 0.000}`: true, `{"a":1.05}`: false, `{"a":100.0}`: false, `{}`: false,
	} {
		if got := hasZeroNumber([]byte(doc)); got != want {
			t.Errorf("hasZeroNumber(%s) = %v, want %v", doc, got, want)
		}
	}
}

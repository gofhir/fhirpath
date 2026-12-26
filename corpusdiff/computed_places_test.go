package main

import (
	"crypto/sha256"
	"encoding/hex"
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

// Plan 041 (T3): los lugares de un decimal calculado, metamórfico sobre los
// decimales sin exponente de los ejemplos oficiales de R4, R4B y R5. De cada
// decimal escrito a, las identidades de H1/H2 devuelven sus lugares: a * 1 y
// a + 0 y a - 0 (escala de a más 0), y a / 1 (la escala preferida scale(a) -
// scale(1) = scale(a), exacto), se escriben con el texto de a sin signo si es
// cero, que un valor no tiene (FP-11); y su precision() son los lugares
// escritos, contados del texto del token a mano.
//
// El conjunto evaluado es el mismo en todo modo (la lectura de los archivos no
// depende de -short) y tiene el tamaño medido por versión.

// computedPlacesCounts: los decimales distintos sin exponente que los ejemplos
// fijados escriben, medidos: un conteo exacto, no un piso.
var computedPlacesCounts = map[string]int{"r4": 386, "r4b": 393, "r5": 408}

// computedPlacesDigests: el SHA-256 de los decimales distintos, ordenados y
// separados por saltos de línea: el conjunto exacto, no solo su tamaño.
var computedPlacesDigests = map[string]string{
	"r4":  "bccedb805d6b0d7bacce2fc245d56666196c148faf9d3bcfc81f67a10dcdb403",
	"r4b": "f700b5bd464fd36e7a91cd00d870297b57ebb82bf7ab9b738a0203a95852287d",
	"r5":  "463d18ad29679fccb320accec08c1bd96a0bbcadfa45340fbf9e96cec96e45fc",
}

func TestTheIdentitiesOfAComputedDecimalKeepTheCorpusPlaces(t *testing.T) {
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

			started := time.Now()
			seen := map[string]bool{}
			var tokens []string
			for _, file := range files {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				schema.walkResourceWith(data, &placeVisitor{token: func(declared, _ string, inMeta bool, raw []byte) {
					token := string(raw)
					if _, _, _, ok := digitsOf(token); declared != "decimal" || inMeta || seen[token] || !ok {
						return
					}
					seen[token] = true
					tokens = append(tokens, token)
				}})
			}
			readTime := time.Since(started)
			sorted := append([]string(nil), tokens...)
			sort.Strings(sorted)
			sum := sha256.Sum256([]byte(strings.Join(sorted, "\n")))
			if digest := hex.EncodeToString(sum[:]); digest != computedPlacesDigests[name] {
				t.Errorf("%s: the decimals collected hash to %s, want %s", name, digest, computedPlacesDigests[name])
			}

			model := version.model()
			carrier := `{"resourceType":"RiskAssessment","status":"final","subject":{"reference":"Patient/p"},"prediction":[{"probabilityDecimal":%s}]}`
			held := "RiskAssessment.prediction.probability"
			evaluate := func(expr, doc string) (string, error) {
				got, err := fhirpath.MustCompile(expr).EvaluateWithOptions([]byte(doc), fhirpath.WithModel(model))
				if err != nil || len(got) != 1 {
					return got.String(), err
				}
				return got[0].String(), nil
			}
			routes := []string{"a * 1", "a + 0", "a - 0", "a / 1", "precision"}
			evaluated := map[string]map[string]bool{}
			for _, route := range routes {
				evaluated[route] = map[string]bool{}
			}
			for _, token := range tokens {
				doc := fmt.Sprintf(carrier, token)
				want := expectedPlain(token)
				_, _, places, _ := digitsOf(token)
				for _, route := range routes {
					expr, wantText := "("+held+" "+route[2:3]+" "+route[4:]+").toString()", want
					if route == "precision" {
						expr, wantText = held+".precision()", fmt.Sprint(places)
					}
					got, err := evaluate(expr, doc)
					if err != nil || got != wantText {
						t.Errorf("%s: %s [%s] over %s = %q (%v), want %q", name, expr, route, token, got, err, wantText)
						continue
					}
					evaluated[route][token] = true
				}
			}
			for _, route := range routes {
				if len(evaluated[route]) != len(tokens) || len(tokens) != computedPlacesCounts[name] {
					t.Errorf("%s: %d tokens evaluated by the %s route of %d collected, want exactly %d", name, len(evaluated[route]), route, len(tokens), computedPlacesCounts[name])
				}
			}
			t.Logf("%s: %d decimals evaluated by each of %d routes, %d files read and walked in %v (short: %v)", name, len(tokens), len(routes), len(files), readTime, testing.Short())
		})
	}
}

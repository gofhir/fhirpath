package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gofhir/fhirpath/types"
)

// abstractResourceDefinition es lo que el test lee de cada StructureDefinition.
type abstractResourceDefinition struct {
	URL          string           `json:"url"`
	Name         string           `json:"name"`
	Kind         string           `json:"kind"`
	Abstract     bool             `json:"abstract"`
	Derivation   string           `json:"derivation"`
	Snapshot     abstractElements `json:"snapshot"`
	Differential abstractElements `json:"differential"`
}

// abstractElements son los elementos de un snapshot o de un differential.
type abstractElements struct {
	Element []struct {
		Type []struct {
			Code string `json:"code"`
		} `json:"type"`
	} `json:"element"`
}

// abstractPackage es lo que sale de los paquetes de una versión.
type abstractPackage struct {
	oracle   map[string]bool // abstract, kind resource, no es un perfil
	names    []string        // todo nombre del paquete, los modelos lógicos incluidos
	declared map[string]bool // códigos de tipo que declara algún elemento (snapshot o differential) de una definición no lógica
	kinds    map[string]int
	// resourceElements cuenta los elementos de snapshots no lógicos que declaran Resource
	resourceElements int
	// logicalDeclared: nombres de la lista que declara algún elemento de un modelo lógico
	logicalDeclared map[string]bool
	// logicalNames: los modelos lógicos del paquete
	logicalNames map[string]bool
}

// TestAbstractResourceTypesAreTheSpecifications ata IsAbstractResourceType
// (types/object.go) a los paquetes core fijados (FP-18, plan 035): el oráculo
// son las StructureDefinition con abstract: true, kind resource y derivation distinta
// de constraint (Resource no la declara en R4 ni R4B). La función debe ser verdadera para cada una y falsa para
// todo otro nombre no lógico del paquete (recursos, tipos complejos abstractos
// incluidos, primitivos y perfiles). Los nombres que la función reporta y la
// versión no tiene (la lista es la unión de R4, R4B y R5) no deben ser
// declarados por ningún elemento (snapshot o differential) de esa versión. Descarga los
// paquetes como TestQuantityTypesAreTheSpecifications y se omite si falla.
func TestAbstractResourceTypesAreTheSpecifications(t *testing.T) {
	cache := filepath.Join("..", "build", "corpusdiff", "cache")
	names := make([]string, 0, len(versions))
	for name := range versions {
		names = append(names, name)
	}
	sort.Strings(names)
	// Guarda: quitar una versión de versions no debe dejar pasar el test
	if got := strings.Join(names, ","); got != "r4,r4b,r5" {
		t.Fatalf("versions checked = %s, want r4,r4b,r5", got)
	}

	// Un tipo desconocido que devuelve TypeOf es "": no debe reportarse
	if types.IsAbstractResourceType("") {
		t.Error(`IsAbstractResourceType("") = true, want false`)
	}
	// Los nombres de tipo FHIR distinguen mayúsculas: una versión que compare
	// sin distinguirlas reportaría "resource" o "RESOURCE"
	for _, n := range []string{"Resource", "DomainResource", "CanonicalResource", "MetadataResource"} {
		for _, w := range []string{strings.ToLower(n), strings.ToUpper(n)} {
			if types.IsAbstractResourceType(w) {
				t.Errorf("IsAbstractResourceType(%q) = true, want false: FHIR type names are case-sensitive", w)
			}
		}
	}
	// Guarda: el paquete de cada etiqueta es el fijado para ella (nombre y
	// versión de su package.json) y los tres son distintos, para que repetir
	// un paquete bajo otra etiqueta no pase
	wantPackage := map[string][2]string{"r4": {"hl7.fhir.r4.core", "4.0.1"}, "r4b": {"hl7.fhir.r4b.core", "4.3.0"}, "r5": {"hl7.fhir.r5.core", "5.0.0"}}
	packageSeen := map[string]string{}

	// Primero se leen los tres paquetes: el chequeo de la unión necesita los
	// nombres de todos
	packages := map[string]*abstractPackage{}
	seenAnywhere := map[string]bool{}
	oracleAnywhere := map[string]bool{}
	for _, name := range names {
		dir, err := fetch(cache, versions[name].core)
		coreDir := fetchedOrSkip(t, dir, err)
		manifest, err := os.ReadFile(filepath.Join(coreDir, "package.json"))
		if err != nil {
			t.Fatal(err)
		}
		var id struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if json.Unmarshal(manifest, &id) != nil {
			t.Fatalf("%s/package.json is not JSON", coreDir)
		}
		if got := [2]string{id.Name, id.Version}; got != wantPackage[name] {
			t.Fatalf("%s: the package is %v, want %v", name, got, wantPackage[name])
		}
		if other, dup := packageSeen[coreDir]; dup {
			t.Fatalf("%s and %s read the same package %s", other, name, coreDir)
		}
		packageSeen[coreDir] = name
		files, err := filepath.Glob(filepath.Join(coreDir, "StructureDefinition-*.json"))
		if err != nil {
			t.Fatal(err)
		}
		pkg := &abstractPackage{oracle: map[string]bool{}, declared: map[string]bool{}, kinds: map[string]int{}, logicalDeclared: map[string]bool{}, logicalNames: map[string]bool{}}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var sd abstractResourceDefinition
			if err := json.Unmarshal(data, &sd); err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			// Una definición sin url, name o kind no se salta: un archivo
			// vaciado o dañado haría pasar el test sin leer el tipo
			if sd.URL == "" || sd.Name == "" || sd.Kind == "" {
				t.Fatalf("%s: a StructureDefinition needs url, name and kind, got %q, %q, %q", file, sd.URL, sd.Name, sd.Kind)
			}
			// Los modelos lógicos (FiveWs...) no son tipos de instancia: sus
			// elementos no cuentan como elementos declarados, pero su nombre
			// entra al conjunto negativo, porque la lista no debe reportarlos
			logical := sd.Kind == "logical"
			pkg.names = append(pkg.names, sd.Name)
			seenAnywhere[sd.Name] = true
			pkg.kinds[sd.Kind]++
			if logical {
				pkg.logicalNames[sd.Name] = true
				for _, el := range append(sd.Snapshot.Element, sd.Differential.Element...) {
					for _, ty := range el.Type {
						pkg.logicalDeclared[ty.Code] = true
					}
				}
				continue
			}
			// Resource, la raíz, no declara derivation en R4 ni R4B: lo que
			// excluye a un perfil es derivation constraint
			if sd.Abstract && sd.Kind == "resource" && sd.Derivation != "constraint" {
				pkg.oracle[sd.Name] = true
				oracleAnywhere[sd.Name] = true
			}
			for _, el := range sd.Snapshot.Element {
				for _, ty := range el.Type {
					if ty.Code == "Resource" {
						pkg.resourceElements++
					}
				}
			}
			// Una definición sin snapshot declara sus elementos en el differential
			for _, el := range append(sd.Snapshot.Element, sd.Differential.Element...) {
				for _, ty := range el.Type {
					pkg.declared[ty.Code] = true
				}
			}
		}
		sort.Strings(pkg.names)
		packages[name] = pkg
	}

	for _, name := range names {
		pkg := packages[name]
		t.Run(name, func(t *testing.T) {
			// Guardas: un oráculo que no tenga los abstractos conocidos haría
			// pasar cualquier lista
			wantOracle := []string{"Resource", "DomainResource"}
			if name == "r5" {
				wantOracle = append(wantOracle, "CanonicalResource", "MetadataResource")
			}
			for _, n := range wantOracle {
				if !pkg.oracle[n] {
					t.Fatalf("oracle %v: it must hold %s", pkg.oracle, n)
				}
			}
			// Los complejos abstractos no son recursos: entran al conjunto
			// negativo, que debe contenerlos
			notResources := []string{"Element", "BackboneElement"}
			if name != "r4" {
				notResources = append(notResources, "DataType")
			}
			inPackage := map[string]bool{}
			for _, n := range pkg.names {
				inPackage[n] = true
			}
			// El registro de elementos declarados debe estar lleno y tener a
			// Resource: uno vacío haría pasar el chequeo de la unión
			if len(pkg.declared) == 0 || !pkg.declared["Resource"] || pkg.resourceElements == 0 {
				t.Fatalf("%s: the declared-type registry holds %d codes, Resource=%v, %d Resource elements", name, len(pkg.declared), pkg.declared["Resource"], pkg.resourceElements)
			}
			for _, n := range notResources {
				if !inPackage[n] || pkg.oracle[n] {
					t.Fatalf("%s must be a package type outside the oracle", n)
				}
			}

			for _, n := range pkg.names {
				// MetadataResource existe en R4 solo como modelo lógico, y la
				// lista lo reporta por R5: ese nombre lo cubre el chequeo de la
				// unión de abajo (ningún elemento de esta versión lo declara)
				if pkg.logicalNames[n] && oracleAnywhere[n] {
					continue
				}
				if got := types.IsAbstractResourceType(n); got != pkg.oracle[n] {
					t.Errorf("%s: IsAbstractResourceType = %v, the packages say an abstract resource is %v", n, got, pkg.oracle[n])
				}
			}

			// Unión: lo que la función reporta entre los nombres de cualquier
			// versión, menos el oráculo de esta, no debe declararlo un elemento
			var extra []string
			for n := range seenAnywhere {
				if types.IsAbstractResourceType(n) && !pkg.oracle[n] {
					extra = append(extra, n)
					if pkg.declared[n] {
						t.Errorf("%s: reported as an abstract resource, but a %s element declares it", n, name)
					}
				}
			}
			sort.Strings(extra)

			set := make([]string, 0, len(pkg.oracle))
			for n := range pkg.oracle {
				set = append(set, n)
			}
			sort.Strings(set)
			var logical []string
			for _, n := range []string{"Resource", "DomainResource", "CanonicalResource", "MetadataResource"} {
				if pkg.logicalDeclared[n] {
					logical = append(logical, n)
				}
			}
			t.Logf("%s: %d types checked (%v), oracle %v, reported but absent here %v; %d snapshot elements declare Resource; logical models declare %v", name, len(pkg.names), pkg.kinds, set, extra, pkg.resourceElements, logical)
		})
	}
}

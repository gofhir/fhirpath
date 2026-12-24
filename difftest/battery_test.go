package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A Java answer is compared as the line the engine writes, so an item that
// holds a comma does not split into two, and an empty line is an empty
// collection or a single empty string.
func TestSameThreeWayReadsAJavaLineAsWritten(t *testing.T) {
	java := func(line string) answer {
		return answer{Results: splitJavaLine(line), javaLine: line, isJava: true}
	}
	here := func(items ...string) answer { return answer{Results: items} }

	for _, tc := range []struct {
		name  string
		a, b  answer
		alike bool
	}{
		{"an item with a comma", here("a,b", "c"), java("a,b,c"), true},
		{"a value with spaces at its ends", here(" f "), java(" f "), true},
		{"spaces are content", here("f"), java(" f "), false},
		{"an empty line against none", here(), java(""), true},
		{"an empty line against an empty string", here(""), java(""), true},
		{"an empty line against a value", here("x"), java(""), false},
		{"objects alike", here(`{"family":"F"}`), java("name=HumanName[1 children]"), true},
		{"decimals alike", here("1.50"), java("1.5"), true},
		{"an error against an answer", answer{Error: "x"}, java("1"), false},
		{"in either order", java("a,b"), here("a", "b"), true},
	} {
		if got := sameThreeWay(tc.a, tc.b); got != tc.alike {
			t.Errorf("%s: sameThreeWay = %v, want %v", tc.name, got, tc.alike)
		}
	}
}

// A battery run with a jar that does not exist is refused, rather than every
// case read as an error of the Java engine.
func TestABatteryWithAMissingJarIsRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.json"), []byte(`{"resourceType":"Patient"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	battery := filepath.Join(dir, "b.tsv")
	if err := os.WriteFile(battery, []byte("p.json\tPatient.exists()\t4.0.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := lookJava
	lookJava = func() error { return nil }
	t.Cleanup(func() { lookJava = old })
	missing := filepath.Join(dir, "missing.jar")
	if err := runBattery(battery, missing, "", 1, false); err == nil || !strings.Contains(err.Error(), "jar") {
		t.Errorf("runBattery with a missing jar: %v, want the jar refused", err)
	}
}

// A spec-case file reads as a battery of its cases with each version's inputs,
// and a case with no input gives the Java engine a resource to start from.
func TestASpecCaseFileReadsAsABattery(t *testing.T) {
	dir := t.TempDir()
	area := filepath.Join(dir, "area.xml")
	if err := os.WriteFile(area, []byte(`<tests name="area">
  <group name="REQ-AREA-001">
    <test name="REQ-AREA-001-a"><expression>1.exists()</expression><output type="boolean">true</output></test>
  </group>
</tests>`), 0o600); err != nil {
		t.Fatal(err)
	}

	cases, err := loadBattery(area, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 {
		t.Fatalf("got %d cases, want the case once per version", len(cases))
	}
	versions := map[string]bool{}
	for _, c := range cases {
		versions[c.version] = true
		if string(c.Resource) != "{}" {
			t.Errorf("%s: this engine and fhirpath.js read %s, want {}", c.ID, c.Resource)
		}
		data, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), `"resourceType"`) {
			t.Errorf("%s: the Java engine reads %s, want a resource", c.ID, data)
		}
	}
	if !versions["4.0.1"] || !versions["5.0.0"] {
		t.Errorf("versions %v, want 4.0.1 and 5.0.0", versions)
	}
}

// An expression that starts with a minus reaches the validator as the
// expression, not as an option it does not know.
func TestAnExpressionStartingWithAMinusIsNoOption(t *testing.T) {
	args := javaArgs(batteryCase{testCase: testCase{Expression: "-5 = -5"}, file: "p.json", version: "4.0.1"}, "jar")
	for i, arg := range args {
		if arg == "-fhirpath" {
			if got := args[i+1]; strings.HasPrefix(got, "-") || strings.TrimSpace(got) != "-5 = -5" {
				t.Errorf("expression argument %q, want -5 = -5 that no option parser takes for a flag", got)
			}
			return
		}
	}
	t.Fatal("no -fhirpath argument")
}

// main corre como el binario de prueba cuando esta variable está puesta, para
// probar el manejo de las banderas como lo encuentra un usuario.
const asMainEnv = "DIFFTEST_RUN_AS_MAIN"

func TestMainForBatteryFlags(t *testing.T) {
	if os.Getenv(asMainEnv) == "" {
		t.Skip("run by TestABatteryRefusesModelFalse")
	}
	args := strings.Fields(os.Getenv(asMainEnv))
	os.Args = append([]string{"difftest"}, args...)
	main()
}

// Una batería no tiene modo sin modelo: cada fila se lee con el modelo de su
// versión. -model=false se rechaza con un error, en vez de ignorarse y
// informar la corrida como si se hubiera medido sin modelos (plan 037, E8).
func TestABatteryRefusesModelFalse(t *testing.T) {
	if err := checkBatteryFlags(false); err == nil || !strings.Contains(err.Error(), "-model=false") {
		t.Errorf("checkBatteryFlags(false): %v, want -model=false refused", err)
	}
	if err := checkBatteryFlags(true); err != nil {
		t.Errorf("checkBatteryFlags(true): %v, want none", err)
	}

	// como lo encuentra un usuario: la línea de comandos, que debe salir con
	// error antes de leer la batería
	cmd := exec.Command(os.Args[0], "-test.run=^TestMainForBatteryFlags$")
	cmd.Env = append(os.Environ(), asMainEnv+"=-battery /nonexistent.tsv -model=false")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("-battery -model=false exited zero: %s", out)
	}
	if !strings.Contains(string(out), "-model=false does not apply to -battery") {
		t.Errorf("-battery -model=false: output %q, want the refusal", out)
	}
	// la misma línea sin la bandera falla por otra razón (el archivo que falta),
	// lo que muestra que el rechazo es de la bandera y no de la ruta
	cmd = exec.Command(os.Args[0], "-test.run=^TestMainForBatteryFlags$")
	cmd.Env = append(os.Environ(), asMainEnv+"=-battery /nonexistent.tsv")
	out, err = cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("-battery of a missing file exited zero: %s", out)
	}
	if !strings.Contains(string(out), "/nonexistent.tsv") || strings.Contains(string(out), "-model=false") {
		t.Errorf("-battery without -model=false: output %q, want the missing battery's path and no mention of the flag", out)
	}
}

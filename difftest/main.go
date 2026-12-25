// Command difftest reports where this engine and fhirpath.js answer the
// official suite's expressions differently.
//
// The suite says what each expression should answer, and the conformance
// harness already measures that. This asks a different question: where two
// independent engines disagree, and where they agree with each other but not
// with the suite. The second kind is what settled three decisions recorded in
// CONFORMANCE.md, each of which was run through fhirpath.js by hand.
//
// Usage:
//
//	go run . [-corpus r4|r5|both|spec|all] [-model] [-v]
//	go run . -battery file.tsv|area.xml [-java validator_cli.jar] [-java-unpinned sha256:<hex>] [-jobs 4] [-v]
//	go run . -fetch-validator DIR
//
// both is the two official suites, spec is this project's own spec cases, and
// all is everything. -battery compares a list of expressions of one's own, or
// one area's spec cases, across this engine, fhirpath.js and, given the
// validator's jar (-java, or HL7_VALIDATOR_JAR), HL7's Java engine: see
// battery.go. The jar must be the pinned validator release (validator.go);
// -fetch-validator installs it, and -java-unpinned measures another on
// purpose, every answer of it marked.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/fhirpath/types"
	"github.com/gofhir/models/r4/v2"
	"github.com/gofhir/models/r5/v2"
)

// rawAnswers: -raw, la respuesta cruda de cada motor por caso.
var rawAnswers bool

func main() {
	corpusName := flag.String("corpus", "both", "which cases to run: r4, r5, both (the official suites), spec (this project's spec cases) or all")
	withModel := flag.Bool("model", true, "supply each engine its FHIR model")
	verbose := flag.Bool("v", false, "list every divergence rather than a summary")
	battery := flag.String("battery", "", "compare a battery, resource<TAB>expression<TAB>version a line, across the engines")
	jar := flag.String("java", os.Getenv("HL7_VALIDATOR_JAR"), "the HL7 validator's jar, to compare a battery against HL7's Java engine too")
	flag.BoolVar(&rawAnswers, "raw", false, "with -battery, also print each engine's raw answer to every case, unnormalised")
	jobs := flag.Int("jobs", 4, "how many Java runs at a time")
	unpinned := flag.String("java-unpinned", "", "measure a jar that is not the pinned validator, given its digest (sha256:<hex>); its answers are marked and not citable")
	fetch := flag.String("fetch-validator", "", "install the pinned HL7 validator in this directory and exit")
	flag.Parse()
	handleInterrupts()

	if *fetch != "" {
		path, err := fetchValidator(*fetch, pinnedValidator, 30*time.Minute)
		if err != nil {
			fmt.Fprintln(os.Stderr, "difftest:", err)
			os.Exit(1)
		}
		fmt.Println(path)
		return
	}

	if *battery != "" {
		if err := checkBatteryFlags(*withModel); err != nil {
			fmt.Fprintln(os.Stderr, "difftest:", err)
			os.Exit(1)
		}
		// Without -java or HL7_VALIDATOR_JAR, the pinned validator make
		// validator-jar installs is used when it is there.
		if *jar == "" {
			installed := filepath.Join("..", "build", "validator", "validator_cli-"+pinnedValidator.version+".jar")
			if _, err := os.Stat(installed); err == nil {
				*jar = installed
			}
		}
		if *unpinned != "" && *jar == "" {
			fmt.Fprintln(os.Stderr, "difftest: -java-unpinned names a jar's digest, and no jar was given (-java or HL7_VALIDATOR_JAR)")
			os.Exit(1)
		}
		if err := runBattery(*battery, *jar, *unpinned, *jobs, *verbose); err != nil {
			fmt.Fprintln(os.Stderr, "difftest:", err)
			os.Exit(1)
		}
		return
	}

	if err := run(*corpusName, *withModel, *verbose); err != nil {
		fmt.Fprintln(os.Stderr, "difftest:", err)
		os.Exit(1)
	}
}

// checkBatteryFlags rechaza las banderas que una corrida de batería no puede
// cumplir. Cada fila de una batería nombra la versión del modelo con que se lee,
// así que una corrida sin modelos no existe: ignorar -model=false informaría una
// medición con modelos como si fuera sin ellos (plan 037, E8).
func checkBatteryFlags(withModel bool) error {
	if !withModel {
		return errors.New("-model=false does not apply to -battery: every battery row is evaluated with its version's model")
	}
	return nil
}

func run(corpusName string, withModel, verbose bool) error {
	version, err := fhirpathJSVersion()
	if err != nil {
		return err
	}
	// The numbers below hold for one release of fhirpath.js and no other, so the
	// report says which one answered.
	fmt.Printf("against fhirpath.js %s\n", version)

	spec, err := specCorpora()
	if err != nil {
		return err
	}
	var selected []corpus
	switch corpusName {
	case "both":
		selected = corpora()
	case "spec":
		selected = spec
	case "all":
		selected = append(corpora(), spec...)
	default:
		for _, c := range corpora() {
			if c.name == corpusName {
				selected = append(selected, c)
			}
		}
	}
	if len(selected) == 0 {
		return fmt.Errorf("no cases to run for -corpus %s", corpusName)
	}

	for _, c := range selected {
		cases, err := c.load(withModel)
		if err != nil {
			return err
		}

		theirs, err := evaluateWithFHIRPathJS(cases)
		if err != nil {
			return err
		}

		report(c.name, cases, theirs, verbose)
	}
	return nil
}

// A testCase is one expression, the resource it runs against, and what the
// suite says it should answer.
type testCase struct {
	ID         string          `json:"id"`
	Expression string          `json:"expression"`
	Resource   json.RawMessage `json:"resource"`
	Model      string          `json:"model,omitempty"`

	// What the suite says the case should answer: an error, or these values —
	// of which none is a real answer, meaning empty.
	outputs     []string
	outputTypes []string
	expectErr   bool
	predicate   bool
	skip        string
}

// An answer is what one engine said: results, or the error it raised.
type answer struct {
	ID      string   `json:"id"`
	Results []string `json:"results"`
	Error   string   `json:"error"`

	// javaLine is the line HL7's Java engine wrote its result on, the items
	// joined by commas, which cannot be split back where an item holds one:
	// a Java answer is compared as that line. See sameThreeWay.
	javaLine string
	isJava   bool
}

func (a answer) failed() bool { return a.Error != "" }

func (a answer) text() string {
	if a.failed() {
		return "error: " + firstLine(a.Error)
	}
	return "[" + strings.Join(a.Results, ", ") + "]"
}

// evaluateWithFHIRPathJS hands the whole batch to node in one call. Starting a
// process per case would dominate the running time and say nothing extra.
func evaluateWithFHIRPathJS(cases []testCase) (map[string]answer, error) {
	batch, err := json.Marshal(cases)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command("node", "evaluate.js")
	cmd.Stdin = bytes.NewReader(batch)
	cmd.Stderr = os.Stderr
	// fhirpath.js renders the result of date arithmetic in the process's own
	// timezone, so `@1973-12-25T00:00:00.000+10:00 + 0.1 's'` answered -03:00 on
	// one machine and -00:00 on another. Fixing it here makes the report the same
	// wherever it runs; the offset fhirpath.js loses stays visible.
	cmd.Env = append(os.Environ(), "TZ=UTC")

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("running fhirpath.js: %w (has 'npm install' been run in difftest/?)", err)
	}

	var answers []answer
	if err := json.Unmarshal(out, &answers); err != nil {
		return nil, fmt.Errorf("reading what fhirpath.js answered: %w", err)
	}

	byID := make(map[string]answer, len(answers))
	for _, a := range answers {
		byID[a.ID] = a
	}
	return byID, nil
}

// fhirpathJSVersion reads the release npm installed, which package-lock.json
// pins.
func fhirpathJSVersion() (string, error) {
	data, err := os.ReadFile("node_modules/fhirpath/package.json")
	if err != nil {
		return "", fmt.Errorf("reading fhirpath.js's version: %w (has 'npm ci' been run in difftest/?)", err)
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return "", fmt.Errorf("reading fhirpath.js's version: %w", err)
	}
	return pkg.Version, nil
}

// evaluateHere answers a case with this engine.
func evaluateHere(c testCase) answer {
	var (
		result types.Collection
		err    error
	)

	expr, compileErr := fhirpath.Compile(c.Expression)
	if compileErr != nil {
		return answer{ID: c.ID, Error: compileErr.Error()}
	}

	switch c.Model {
	case "r4":
		result, err = expr.EvaluateWithOptions(c.Resource, fhirpath.WithModel(r4.FHIRPathModel()))
	case "r5":
		result, err = expr.EvaluateWithOptions(c.Resource, fhirpath.WithModel(r5.FHIRPathModel()))
	default:
		result, err = expr.Evaluate(c.Resource)
	}
	if err != nil {
		return answer{ID: c.ID, Error: err.Error()}
	}

	results := make([]string, 0, len(result))
	for _, value := range result {
		results = append(results, value.String())
	}
	return answer{ID: c.ID, Results: results}
}

// report prints how the two engines line up, and against what the suite says.
//
// A divergence is only actionable once you know which side the suite is on, so
// they are grouped by that: what this engine gets wrong is the first thing to
// read, and what fhirpath.js gets wrong is worth knowing before quoting it as
// evidence.
func report(corpus string, cases []testCase, theirs map[string]answer, verbose bool) {
	var (
		agree          int
		bothFail       int
		skipped        int
		unsupported    int
		oursWrong      []string
		theirsWrong    []string
		neitherRight   []string
		noVerdict      []string
		agreedButWrong []string
	)

	for _, c := range cases {
		if c.skip != "" {
			skipped++
			continue
		}

		ours := evaluateHere(c)
		their := theirs[c.ID]

		// fhirpath.js refusing because it has no such function says nothing
		// about the expression, and crediting that refusal as satisfying an
		// "invalid" case would credit it for the wrong reason.
		if notImplemented(their) {
			unsupported++
			continue
		}

		if sameAnswer(ours, their) {
			agree++
			if ours.failed() && their.failed() {
				bothFail++
			}
			// Both engines answering alike but unlike the suite is worth
			// reading on its own: two independent readings against one
			// expected value.
			if c.hasVerdict() && !matchesExpected(c, ours) {
				agreedButWrong = append(agreedButWrong, line(c, "both", ours.text(), "suite", c.verdict()))
			}
			continue
		}

		switch {
		case !c.hasVerdict():
			noVerdict = append(noVerdict, line(c, "here", ours.text(), "fhirpath.js", their.text()))
		case matchesExpected(c, ours):
			theirsWrong = append(theirsWrong, line(c, "here", ours.text(), "fhirpath.js", their.text()))
		case matchesExpected(c, their):
			oursWrong = append(oursWrong, line(c, "here", ours.text(), "fhirpath.js", their.text()))
		default:
			neitherRight = append(neitherRight, line(c, "here", ours.text(), "fhirpath.js", their.text()))
		}
	}

	total := len(cases) - skipped - unsupported
	if total <= 0 {
		fmt.Printf("\n%s: nothing to compare\n", corpus)
		return
	}
	divergent := len(oursWrong) + len(theirsWrong) + len(neitherRight) + len(noVerdict)

	fmt.Printf("\n%s: %d cases, %d agree (%.1f%%), %d diverge",
		corpus, total, agree, 100*float64(agree)/float64(total), divergent)
	if bothFail > 0 {
		fmt.Printf(" — of those agreeing, %d are both refusing", bothFail)
	}
	if skipped > 0 {
		fmt.Printf("; %d not comparable here", skipped)
	}
	if unsupported > 0 {
		fmt.Printf("; %d fhirpath.js does not implement", unsupported)
	}
	fmt.Println()

	section(corpus, "this engine differs and the suite is against it", oursWrong, verbose)
	section(corpus, "both engines agree, and neither matches the suite", agreedButWrong, verbose)
	section(corpus, "fhirpath.js differs and the suite is against it", theirsWrong, verbose)
	section(corpus, "the two differ and the suite backs neither", neitherRight, verbose)
	section(corpus, "the two differ, and the suite states no result to judge by", noVerdict, verbose)
}

func section(corpus, title string, lines []string, verbose bool) {
	if len(lines) == 0 {
		return
	}
	fmt.Printf("\n%s: %s (%d)\n", corpus, title, len(lines))
	print(lines, verbose)
}

// line renders one case for the report, cutting answers that would otherwise
// run to pages — a children() over a whole Patient among them.
func line(c testCase, leftLabel, left, rightLabel, right string) string {
	return fmt.Sprintf("  %-46s %s\n      %s: %-30s %s: %s",
		c.ID, cut(c.Expression, 90), leftLabel, cut(left, 60), rightLabel, cut(right, 60))
}

func cut(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func print(lines []string, verbose bool) {
	sort.Strings(lines)
	shown := lines
	if !verbose && len(lines) > 12 {
		shown = lines[:12]
	}
	for _, line := range shown {
		fmt.Println(line)
	}
	if len(shown) < len(lines) {
		fmt.Printf("  … %d more; pass -v for all\n", len(lines)-len(shown))
	}
}

// sameAnswer compares two engines' answers. A refusal matches a refusal
// whatever each said about it: the engines word their errors differently, and
// what is being compared is whether the expression has an answer.
func sameAnswer(ours, theirs answer) bool {
	if ours.failed() || theirs.failed() {
		return ours.failed() && theirs.failed()
	}
	if len(ours.Results) != len(theirs.Results) {
		return false
	}
	for i := range ours.Results {
		if !sameValue(ours.Results[i], theirs.Results[i]) {
			return false
		}
	}
	return true
}

// sameValue compares two rendered values, allowing for the ways two engines
// write the same thing: a temporal with or without its @, a decimal with or
// without trailing zeros.
func sameValue(ours, theirs string) bool {
	ours, theirs = normalize(ours), normalize(theirs)
	if ours == theirs {
		return true
	}
	return trimZeros(ours) == trimZeros(theirs)
}

// normalize strips the syntax a literal is written with but a value does not
// carry: the @ of a temporal, and the T of a time.
func normalize(s string) string {
	s = strings.TrimPrefix(s, "@")
	if len(s) > 1 && s[0] == 'T' && s[1] >= '0' && s[1] <= '9' {
		s = s[1:]
	}
	return s
}

func trimZeros(s string) string {
	if !strings.Contains(s, ".") || strings.ContainsAny(s, "TZ:") {
		return s
	}
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

// hasVerdict reports whether the suite states what the case should answer.
// Some cases only say the expression is invalid, and some state nothing.
func (c testCase) hasVerdict() bool {
	// Every case says something: an error, some values, or no values at all,
	// which is the suite's way of writing empty.
	return true
}

func (c testCase) verdict() string {
	switch {
	case c.expectErr:
		return "an error"
	case len(c.outputs) == 0:
		return "[]"
	}
	return "[" + strings.Join(c.outputs, ", ") + "]"
}

func matchesExpected(c testCase, a answer) bool {
	if c.expectErr {
		return a.failed()
	}
	if a.failed() {
		return false
	}

	if c.predicate && len(c.outputs) == 1 {
		found := len(a.Results) > 0
		return found == (c.outputs[0] == "true")
	}

	if len(a.Results) != len(c.outputs) {
		return false
	}
	for i := range a.Results {
		if !sameAs(a.Results[i], c.outputs[i], c.outputType(i)) {
			return false
		}
	}
	return true
}

func (c testCase) outputType(i int) string {
	if i < len(c.outputTypes) {
		return c.outputTypes[i]
	}
	return ""
}

// sameAs compares an answer against what the suite states, normalizing only
// where the type says it is safe to. A string result is compared as written:
// '2.10' and '2.1' are different strings, whatever they would be as numbers.
func sameAs(got, want, outputType string) bool {
	if outputType == "string" || outputType == "code" {
		return got == want
	}
	return sameValue(got, want)
}

// notImplemented reports whether fhirpath.js declined for want of the function
// rather than because of the expression.
func notImplemented(a answer) bool {
	return a.failed() && strings.Contains(a.Error, "Not implemented")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

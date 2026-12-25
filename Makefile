ANTLR_VERSION := 4.13.1
ANTLR_JAR     := build/antlr-$(ANTLR_VERSION)-complete.jar
ANTLR_URL     := https://www.antlr.org/download/antlr-$(ANTLR_VERSION)-complete.jar
GRAMMAR       := grammar/fhirpath.g4

.PHONY: help check extension-shortcut validator-jar generate generate-check test test-race bench bench-compare bench-corpus lint conformance spec-sources difftest three-engine corpusdiff corpus-growth clean

help:
	@echo "check           Gate a change: generated parser, lint, tests with the race detector"
	@echo "generate        Regenerate the parser from $(GRAMMAR)"
	@echo "generate-check  Verify the generated parser matches the grammar"
	@echo "test            Run the test suite"
	@echo "test-race       Run the test suite with the race detector"
	@echo "bench           Run the benchmarks"
	@echo "bench-compare   Compare the benchmarks against another revision"
	@echo "bench-corpus    Measure evaluation over a sample of the official R4 examples"
	@echo "lint            Run golangci-lint"
	@echo "conformance     Report conformance against the official FHIRPath suite and the spec cases"
	@echo "spec-sources    Fetch the pinned specification texts the spec cases quote"
	@echo "difftest        Compare this engine's answers against fhirpath.js"
	@echo "three-engine    Compare a BATTERY across this engine, fhirpath.js and HL7's Java engine (HL7_VALIDATOR_JAR)"
	@echo "extension-shortcut  Check extension(url) and getExtensionValue(url) over the official examples"
	@echo "validator-jar   Install the pinned HL7 validator jar three-engine runs (about 188 MB)"
	@echo "corpusdiff      Compare this tree's answers over the FHIR examples against BASE"
	@echo "corpus-growth   Compare this tree's answers over the official resources above 10,000 nodes against BASE (plan 030)"
	@echo "conformance-update  Re-baseline the conformance known-failures lists"
	@echo "clean           Remove build artifacts"

$(ANTLR_JAR):
	@mkdir -p build
	curl -sSL $(ANTLR_URL) -o $@

# Regenerates parser/grammar from the grammar. ANTLR mirrors the grammar's own
# directory under -o, so grammar/fhirpath.g4 lands in parser/grammar.
# Requires a Java runtime; the ANTLR jar is downloaded on first use.
generate: $(ANTLR_JAR)
	java -jar $(ANTLR_JAR) -Dlanguage=Go -package grammar -visitor -no-listener -o parser $(GRAMMAR)
	@rm -f parser/grammar/*.interp parser/grammar/*.tokens
	@gofmt -w parser/grammar
	@echo "Regenerated parser/grammar from $(GRAMMAR)"

# Fails when the committed parser does not match the grammar, so a grammar edit
# cannot be merged without its regenerated parser.
generate-check: $(ANTLR_JAR)
	@rm -rf build/generate-check
	@mkdir -p build/generate-check
	@java -jar $(ANTLR_JAR) -Dlanguage=Go -package grammar -visitor -no-listener \
		-o build/generate-check $(GRAMMAR)
	@rm -f build/generate-check/grammar/*.interp build/generate-check/grammar/*.tokens
	@gofmt -w build/generate-check/grammar
	@diff -q build/generate-check/grammar parser/grammar >/dev/null 2>&1 \
		|| { rm -rf build/generate-check; echo "parser/grammar is out of date with $(GRAMMAR); run 'make generate'"; exit 1; }
	@rm -rf build/generate-check
	@echo "Generated parser is up to date with $(GRAMMAR)"

# Everything a change must pass before it is done. The conformance module runs
# its tests directly: 'make conformance' pipes into grep, so its exit status is
# grep's and would hide a failure.
check: generate-check lint
	go test -race ./...
	cd conformance && go test -race ./...
	cd corpusdiff && FHIRPATH_CORPUS_REQUIRED=1 go test -race -short ./...
	cd difftest && go test -race ./...

# FHIR defines extension(url) as a shortcut for .extension.where(url = url);
# this checks the two agree, items and types, over every official example of
# R4, R4B and R5, and that getExtensionValue(url) answers the values the JSON
# holds. Takes several minutes.
extension-shortcut:
	cd corpusdiff && go test -count=1 -timeout 60m -run 'TestExtensionIsItsWhereOverTheExamples|TestGetExtensionValueAnswersAsTheJSONHoldsIt|TestTheModelAllowsTheExtensionValuesTheDefinitionDoes' -v .

test:
	go test ./...
	cd conformance && go test ./...

test-race:
	go test -race ./...

# Benchmarks are run here rather than in CI: a shared runner's timings vary by
# more than most changes worth making, so a number from one would be noise
# wearing a green check.
#
# BENCH selects benchmarks, COUNT samples each -- benchstat needs six for a
# confidence interval -- and BENCHTIME sets how long each sample runs.
BENCH     ?= .
COUNT     ?= 6
BENCHTIME ?= 0.5s

bench:
	go test -run '^$$' -bench '$(BENCH)' -benchmem -benchtime=$(BENCHTIME) -count=$(COUNT) .

# Measures this working tree against BASE, both now and on this machine, which
# is the only comparison that means anything. A benchmark present on one side
# only is reported without a comparison.
#
#   make bench-compare                      # against main
#   make bench-compare BASE=v1.7.0          # against a release
#   make bench-compare BENCH=ScaleDeepNav   # one benchmark
BASE ?= main

bench-compare:
	@COUNT=$(COUNT) BENCHTIME=$(BENCHTIME) scripts/bench-compare.sh $(BASE) '$(BENCH)' 

# What evaluation costs over real resources rather than one expression: a tenth
# of the official R4 examples with every element path and constraint, as a
# Document with the model, one-shot without it, and with a fresh context per
# evaluation as gofhir/validator does. Reports ns/eval. Fetches the packages on
# first use, as corpusdiff does.
bench-corpus:
	cd corpusdiff && go test -run '^$$' -bench BenchmarkCorpus -benchmem -count=$(COUNT) .

# Run through go run so that this matches CI exactly without anyone having to
# install a particular build. Keep in sync with GOLANGCI_VERSION in
# .github/workflows/ci.yml.
GOLANGCI_VERSION := v2.15.0
GOLANGCI := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)

lint:
	$(GOLANGCI) run ./...
	cd conformance && $(GOLANGCI) run ./...
	cd corpusdiff && $(GOLANGCI) run ./...

# The harness lives in its own module so that the engine's go.mod stays free of
# the FHIR model packages.
conformance:
	@cd conformance && go test -run 'TestOfficialSuite|TestSpecCases' -v . 2>&1 | grep -E "official suite|spec cases|skipped [0-9]"

# The texts the spec cases quote, pinned by hash in
# conformance/testdata/spec-cases/SPEC_SOURCES and fetched rather than vendored.
# Without them the conformance harness skips its quote check.
spec-sources:
	@python3 scripts/spec-sources.py

# Where two independent engines disagree is a different question from where one
# of them disagrees with the suite, and it is the question that settled several
# entries in CONFORMANCE.md — each run through fhirpath.js by hand at the time.
#
# Needs node. Not part of `test`: it depends on a JavaScript toolchain that has
# nothing to do with using this library.
#
# fhirpath.js is pinned by difftest/package-lock.json and installed with npm ci,
# again whenever the lock changes, so every run compares against the release the
# numbers in CONFORMANCE.md were measured with.
difftest/node_modules/.package-lock.json: difftest/package-lock.json
	@cd difftest && npm ci --silent

difftest: difftest/node_modules/.package-lock.json
	@cd difftest && go run . $(DIFFTEST_ARGS)

# Compares a battery of one's own, resource<TAB>expression<TAB>version a line,
# across this engine, fhirpath.js and HL7's Java FHIRPath engine. The Java
# engine runs through the pinned HL7 validator release (difftest/validator.go):
# the jar HL7_VALIDATOR_JAR names, else the one make validator-jar installs;
# a jar that is not the pinned one is refused. Without one the battery is
# compared against fhirpath.js only, and says so.
BATTERY ?= batteries/hl7-divergences/r4.tsv
three-engine: difftest/node_modules/.package-lock.json
	@cd difftest && go run . -battery $(BATTERY) $(DIFFTEST_ARGS)

# Installs the pinned HL7 validator release (about 188 MB) in build/validator,
# checked by its SHA-256; one already there is kept. Needs no Java.
validator-jar:
	@cd difftest && go run . -fetch-validator ../build/validator

# What two revisions answer for every element path and constraint over the
# official FHIR examples, with the version's model. The suite and difftest both
# passed a release that broke four choice elements across twenty R4 examples;
# this is what found it. Every difference it lists is worth reading.
#
# Fetches the packages from packages2.fhir.org on first use. Not part of `test`:
# it takes minutes and the network.
#
#   make corpusdiff                     # this tree against main, R4, R4B and R5
#   make corpusdiff BASE=v1.9.1 FHIR=r4
#   make corpusdiff VERBOSE=1           # every differing evaluation
FHIR ?= all

corpusdiff:
	@VERBOSE=$(VERBOSE) scripts/corpusdiff.sh $(BASE) $(FHIR)

# The official resources above 10,000 nodes, evaluated as go-validator does, at
# the default collection-size limit: this tree against BASE (plan 030). Takes
# several minutes.
corpus-growth:
	@scripts/corpus-growth.sh $(BASE)

conformance-update:
	@cd conformance && go test -run 'TestOfficialSuite|TestSpecCases' -update-known-failures .

clean:
	rm -rf build

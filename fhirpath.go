// Package fhirpath provides a FHIRPath engine for evaluating expressions on FHIR resources.
package fhirpath

import (
	"github.com/gofhir/fhirpath/types"
)

// Evaluate parses and evaluates a FHIRPath expression against a JSON resource.
// This is a convenience function that compiles and evaluates in one step.
func Evaluate(resource []byte, expr string) (types.Collection, error) {
	// Compiled once and reused: parsing costs several times what evaluating
	// does, and this is the call a caller reaches for first.
	compiled, err := DefaultCache.Get(expr)
	if err != nil {
		return nil, err
	}
	return compiled.Evaluate(resource)
}

// MustEvaluate is like Evaluate but panics on error.
func MustEvaluate(resource []byte, expr string) types.Collection {
	result, err := Evaluate(resource, expr)
	if err != nil {
		panic(err)
	}
	return result
}

// Compile parses a FHIRPath expression and returns a compiled Expression.
// The compiled expression can be evaluated multiple times against different resources.
//
// Nesting and depth are bounded. An expression may nest at most 256 levels,
// counted on its text: each open parenthesis, bracket or brace, and each sign
// that follows another sign. Its parse tree may be at most 10000 nodes deep,
// which a chain of operators, dots or indexers reaches at some 10000 links.
// Either is an ordinary error. The specification sets no such limit. Compile
// does not limit the length of the text: a caller that takes expressions from
// others bounds it. Of the parser's syntax errors only
// the first is reported; the lexer's, which come before, are reported together.
func Compile(expr string) (*Expression, error) {
	return compile(expr)
}

// MustCompile is like Compile but panics on error.
func MustCompile(expr string) *Expression {
	compiled, err := Compile(expr)
	if err != nil {
		panic(err)
	}
	return compiled
}

package funcs

import (
	"slices"
	"strings"

	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/types"
)

// FHIR's FHIRPath page defines these on top of the language. Each answers what
// its text settles without anything outside the engine, and asks the caller
// for the rest: a terminology service for subsumption, a checker for xhtml.
// What needs structure definitions, a slice or an element definition, ends
// the evaluation with an error rather than an answer the engine cannot know.
func init() {
	Register(FuncDef{Name: "subsumes", MinArgs: 1, MaxArgs: 1, Fn: fnSubsumes})
	Register(FuncDef{Name: "subsumedBy", MinArgs: 1, MaxArgs: 1, Fn: fnSubsumedBy})
	Register(FuncDef{Name: "htmlChecks", MinArgs: 0, MaxArgs: 0, Fn: fnHTMLChecks})
	Register(FuncDef{Name: "checkModifiers", MinArgs: 1, MaxArgs: 1, Fn: fnCheckModifiers})
	Register(FuncDef{Name: "elementDefinition", MinArgs: 0, MaxArgs: 0, Fn: fnElementDefinition})
	Register(FuncDef{Name: "slice", MinArgs: 2, MaxArgs: 2, Fn: fnSlice})
}

// fnSubsumes: "returns true if the source code is equivalent to the given
// code, or if the source code subsumes the given code".
func fnSubsumes(ctx *eval.Context, input types.Collection, args []interface{}) (types.Collection, error) {
	return subsumption(ctx, "subsumes", input, args, false)
}

// fnSubsumedBy: "returns true if the source code is equivalent to the given
// code, or if the source code is subsumed by the given code".
func fnSubsumedBy(ctx *eval.Context, input types.Collection, args []interface{}) (types.Collection, error) {
	return subsumption(ctx, "subsumedBy", input, args, true)
}

// subsumption answers subsumes() and subsumedBy(), the latter with the two
// sides swapped. Equivalence needs no terminology: "for Coding values,
// equivalence is defined based on the code and system elements only", and for
// a CodeableConcept "any Coding in the source or given elements" counts. A
// hierarchy does, which a TerminologyService that is also an eval.Subsumer
// supplies; without one the answer is unknown, empty.
func subsumption(ctx *eval.Context, name string, input types.Collection, args []interface{}, swapped bool) (types.Collection, error) {
	given, _ := args[0].(types.Collection)
	if input.Empty() || given.Empty() {
		return types.Collection{}, nil
	}
	// R5: "If either the input or the code parameter are not single value
	// collections, the return value is empty"; before R5, the singleton rule
	if len(input) > 1 || len(given) > 1 {
		if ctx.EnforcesR5Rules() {
			return types.Collection{}, nil
		}
		return nil, eval.NewEvalError(eval.ErrSingletonExpected,
			"%s() takes a single code on each side, got %d and %d", name, len(input), len(given))
	}

	model := ctx.GetModel()
	sourceCodings, givenCodings := codings(input[0], model), codings(given[0], model)
	if len(sourceCodings) == 0 || len(givenCodings) == 0 {
		return types.Collection{}, nil
	}
	if anyEquivalent(sourceCodings, givenCodings) {
		return types.Collection{types.NewBoolean(true)}, nil
	}

	subsumer, ok := ctx.GetTerminologyService().(eval.Subsumer)
	if !ok {
		return types.Collection{}, nil
	}
	source, target := extractCodeValue(input[0], model), extractCodeValue(given[0], model)
	// Sin modelo, un Coding sin ningún dato no da nada que preguntar
	if source == nil || target == nil {
		return types.Collection{}, nil
	}
	if swapped {
		source, target = target, source
	}
	subsumes, err := subsumer.Subsumes(ctx.Context(), source, target)
	if err != nil {
		return types.Collection{}, nil
	}
	return types.Collection{types.NewBoolean(subsumes)}, nil
}

// anyEquivalent dice si alguna pareja de las dos listas es equivalente.
func anyEquivalent(source, given []*types.ObjectValue) bool {
	return slices.ContainsFunc(source, func(s *types.ObjectValue) bool {
		return slices.ContainsFunc(given, func(g *types.ObjectValue) bool { return equivalentCodings(s, g) })
	})
}

// codings are the Codings a value stands for: itself, a Coding, or those of a
// CodeableConcept. Anything else, a Quantity with a system and a code among
// them, is no "Coding-valued element", and stands for none.
func codings(v types.Value, model eval.Model) []*types.ObjectValue {
	obj, ok := v.(*types.ObjectValue)
	if !ok {
		return nil
	}
	kind := obj.Type()
	if kind != "Coding" && kind != "CodeableConcept" && model != nil {
		// Con modelo, también los tipos que deriva de ellos
		for _, base := range []string{"Coding", "CodeableConcept"} {
			if model.IsSubtype(kind, base) {
				kind = base
				break
			}
		}
	}
	switch kind {
	case "Coding":
		return []*types.ObjectValue{obj}
	case "CodeableConcept":
		coding := obj.GetCollection("coding")
		result := make([]*types.ObjectValue, 0, len(coding))
		for _, c := range coding {
			if o, ok := c.(*types.ObjectValue); ok {
				result = append(result, o)
			}
		}
		return result
	}
	return nil
}

// equivalentCodings compares two Codings by system and code alone.
func equivalentCodings(a, b *types.ObjectValue) bool {
	code, ok := a.ReadString("code")
	if !ok {
		return false
	}
	other, ok := b.ReadString("code")
	if !ok || code != other {
		return false
	}
	system, _ := a.ReadString("system")
	otherSystem, _ := b.ReadString("system")
	return system == otherSystem
}

// fnHTMLChecks: R5 "When invoked on a single xhtml element returns true if the
// rules around HTML usage are met, and false if they are not. The return value
// is empty on any other kind of element, or a collection of xhtml elements";
// R4 makes it "undefined ( null )", the empty collection. A string is checked
// too, as fhirpath.js and the HL7 validator both check it, a FHIR string or a
// literal, against that sentence: HL7's rendering-xhtml extension constrains a
// string value with htmlChecks() (xhtml-ext-1, severity error), which could
// never hold if a string answered empty (#248). A code, which the two part on,
// is not checked, as the text says. What a value is comes from its type, so
// without a model a code read as a string is checked. The rules are FHIR's, so
// the caller's eval.HTMLChecker applies them; without one there is no answer,
// and the evaluation ends rather than pass a narrative it never read.
func fnHTMLChecks(ctx *eval.Context, input types.Collection, _ []interface{}) (types.Collection, error) {
	if len(input) != 1 {
		return types.Collection{}, nil
	}
	value, ok := input[0].(types.String)
	if !ok {
		return types.Collection{}, nil
	}
	switch value.Type() {
	case "xhtml", "string", types.TypeNameString:
	default:
		return types.Collection{}, nil
	}
	checker := ctx.GetHTMLChecker()
	if checker == nil {
		return nil, eval.NewEvalError(eval.ErrInvalidOperation,
			"htmlChecks() needs an HTML checker to apply FHIR's rules for HTML; none was given")
	}
	passes, err := checker.HTMLChecks(ctx.Context(), value.Value())
	if err != nil {
		return nil, eval.NewEvalError(eval.ErrInvalidOperation, "htmlChecks(): %v", err)
	}
	return types.Collection{types.NewBoolean(passes)}, nil
}

// fnCheckModifiers: "For each element in the input collection, verifies that
// there are no modifying extensions defined other than the ones given by the
// modifier argument. If the check passes, the input collection is returned.
// Otherwise, an error is thrown". R5 makes the argument a "comma-separated
// string" and adds "including if modifier is empty"; R4's is a collection of
// strings, each read the same way.
func fnCheckModifiers(ctx *eval.Context, input types.Collection, args []interface{}) (types.Collection, error) {
	allowed := map[string]bool{}
	if modifiers, ok := args[0].(types.Collection); ok {
		for _, m := range modifiers {
			s, ok := m.(types.String)
			if !ok {
				return nil, eval.TypeError("String", m.Type(), "checkModifiers")
			}
			for _, url := range strings.Split(s.Value(), ",") {
				if url = strings.TrimSpace(url); url != "" {
					allowed[url] = true
				}
			}
		}
	}
	if len(allowed) == 0 && ctx.EnforcesR5Rules() {
		return nil, eval.NewEvalError(eval.ErrInvalidArguments, "checkModifiers() needs a modifier")
	}

	for _, item := range input {
		obj, ok := item.(*types.ObjectValue)
		if !ok {
			continue
		}
		for _, ext := range obj.GetCollection("modifierExtension") {
			extension, ok := ext.(*types.ObjectValue)
			if !ok {
				continue
			}
			url, _ := extension.ReadString("url")
			if !allowed[url] {
				return nil, eval.NewEvalError(eval.ErrInvalidOperation,
					"checkModifiers(): modifier extension %q is not among those allowed", url)
			}
		}
	}
	return input, nil
}

// fnElementDefinition: "Returns the FHIR element definition information for
// each element in the input collection. If the input collection is empty, the
// return value will be empty" (R5). The definitions are not the engine's, so
// an element ends the evaluation.
func fnElementDefinition(_ *eval.Context, input types.Collection, _ []interface{}) (types.Collection, error) {
	if input.Empty() {
		return types.Collection{}, nil
	}
	return nil, eval.NewEvalError(eval.ErrInvalidOperation,
		"elementDefinition() needs element definitions, which this engine does not hold")
}

// fnSlice: "Returns the given slice as defined in the given structure
// definition". The text settles an empty input, "the result is an empty
// collection", and a structure that cannot be resolved: R4 "an error is
// thrown", R5 "and empty value is returned", as are empty parameters. A string
// that is no URI resolves to nothing. Resolving one that is needs
// structure definitions, which are not the engine's.
func fnSlice(ctx *eval.Context, input types.Collection, args []interface{}) (types.Collection, error) {
	if input.Empty() {
		return types.Collection{}, nil
	}
	structure, hasStructure := toStringArg(args[0])
	name, hasName := toStringArg(args[1])
	if !hasStructure || structure == "" || !hasName || name == "" {
		if ctx.EnforcesR5Rules() {
			return types.Collection{}, nil
		}
		return nil, eval.NewEvalError(eval.ErrInvalidArguments, "slice() needs a structure and a slice name")
	}
	if !isURI(structure) {
		if ctx.EnforcesR5Rules() {
			return types.Collection{}, nil
		}
		return nil, eval.NewEvalError(eval.ErrInvalidArguments,
			"slice(): %q cannot be resolved to a structure definition", structure)
	}
	return nil, eval.NewEvalError(eval.ErrInvalidOperation,
		"slice() needs structure definitions, which this engine does not hold")
}

package funcs

import (
	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/types"
)

func init() {
	// Register aggregate functions
	Register(FuncDef{
		Name:    "aggregate",
		MinArgs: 1,
		MaxArgs: 2,
		Fn:      fnAggregate,
	})

	// Register tree navigation functions
	Register(FuncDef{
		Name:    "children",
		MinArgs: 0,
		MaxArgs: 0,
		Fn:      fnChildren,
	})

	Register(FuncDef{
		Name:    "descendants",
		MinArgs: 0,
		MaxArgs: 0,
		Fn:      fnDescendants,
	})

	// Register additional boolean functions
	Register(FuncDef{
		Name:    "not",
		MinArgs: 0,
		MaxArgs: 0,
		Fn:      fnNot,
	})

	// Register type checking functions
	Register(FuncDef{
		Name:    "hasValue",
		MinArgs: 0,
		MaxArgs: 0,
		Fn:      fnHasValue,
	})

	Register(FuncDef{
		Name:    "getValue",
		MinArgs: 0,
		MaxArgs: 0,
		Fn:      fnGetValue,
	})

	// Register combine function
	Register(FuncDef{
		Name:    "combine",
		MinArgs: 1,
		MaxArgs: 2,
		Fn:      fnCombine,
	})

	// Register union function
	Register(FuncDef{
		Name:    "union",
		MinArgs: 1,
		MaxArgs: 1,
		Fn:      fnUnion,
	})

	// Register as function for type casting
	Register(FuncDef{
		Name:    "as",
		MinArgs: 1,
		MaxArgs: 1,
		Fn:      fnAs,
	})
}

// fnAggregate performs an aggregation over the collection.
// aggregate(aggregator : expression [, init : value]) : value
func fnAggregate(ctx *eval.Context, input types.Collection, args []interface{}) (types.Collection, error) {
	if len(args) == 0 {
		return nil, eval.InvalidArgumentsError("aggregate", 1, 0)
	}

	// For now, aggregate requires special handling in the evaluator
	// This is a placeholder that will be enhanced with proper lambda support
	// The evaluator should iterate over the collection, maintaining $total

	// If we have an initial value, use it
	if len(args) > 1 {
		if init, ok := args[1].(types.Collection); ok {
			return init, nil
		}
	}

	return types.Collection{}, nil
}

// defaultMaxDepth bounds descendants() when the context sets no limit.
// It matches the default documented for EvalOptions.MaxDepth.
const defaultMaxDepth = 100

// typeResolver returns the context's FHIR model as an element type resolver, or
// nil when no model was supplied. With a resolver, children carry the type the
// model assigns them instead of one inferred from the JSON shape.
func typeResolver(ctx *eval.Context) types.ElementTypeResolver {
	if ctx == nil {
		return nil
	}
	return ctx.GetModel()
}

// pathOf returns the path a model resolves obj's children beneath, which is
// where obj was reached — each item of the input its own, since one collection
// can hold items from different places.
func pathOf(ctx *eval.Context, obj *types.ObjectValue) string {
	if ctx == nil {
		return ""
	}
	return ctx.PathOf(obj)
}

// fnChildren returns all direct children of the input.
func fnChildren(ctx *eval.Context, input types.Collection, _ []interface{}) (types.Collection, error) {
	result := types.Collection{}
	res := typeResolver(ctx)

	for _, item := range input {
		// A primitive's children are those of its element: its id and
		// extensions. Its value is not one, as in the HL7 validator; see
		// CONFORMANCE.md.
		if obj, ok := types.ElementOf(item); ok {
			for _, child := range obj.TypedChildren(pathOf(ctx, obj), res) {
				result = append(result, child.Value)
			}
		}
		if err := ctx.CheckGrowth(len(result)); err != nil {
			return nil, err
		}
	}

	return result, nil
}

// fnDescendants returns all descendants of the input (recursive children).
// The walk carries each node's FHIR path so that the model keeps resolving types
// all the way down; without a model it falls back to structural inference.
func fnDescendants(ctx *eval.Context, input types.Collection, _ []interface{}) (types.Collection, error) {
	result := types.Collection{}
	res := typeResolver(ctx)

	maxDepth := defaultMaxDepth
	if ctx != nil {
		if limit := ctx.GetLimit("maxDepth"); limit > 0 {
			maxDepth = limit
		}
	}

	type node struct {
		value types.Value
		path  string
		depth int
	}

	queue := make([]node, 0, len(input))
	for _, item := range input {
		// A primitive is descended into through its element, from the
		// primitive's path.
		path := ""
		if obj, ok := types.ElementOf(item); ok {
			path = pathOf(ctx, obj)
		}
		queue = append(queue, node{value: item, path: path})
	}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		if current.depth >= maxDepth {
			continue
		}

		// A primitive is descended into through its element, as children()
		// does.
		if obj, ok := types.ElementOf(current.value); ok {
			for _, child := range obj.TypedChildren(current.path, res) {
				result = append(result, child.Value)
				queue = append(queue, node{value: child.Value, path: child.Path, depth: current.depth + 1})
				// Se revisa dentro del recorrido: lo que pasa del piso no se construye.
				if err := ctx.CheckGrowth(len(result)); err != nil {
					return nil, err
				}
			}
		}
	}

	return result, nil
}

// fnNot returns the boolean negation.
func fnNot(_ *eval.Context, input types.Collection, _ []interface{}) (types.Collection, error) {
	// The singleton rule ends in an error for more than one item: which of them
	// was meant to be negated is not something to guess at.
	if len(input) > 1 {
		return nil, eval.NewEvalError(eval.ErrSingletonExpected,
			"not() expects a single item, got %d", len(input))
	}

	// A single non-Boolean node counts as true, so "reference.startsWith('#').not()"
	// and "code.not()" both behave per spec.
	val, ok := input.SingletonBoolean()
	if !ok {
		return types.Collection{}, nil
	}
	return types.Collection{types.NewBoolean(!val)}, nil
}

// fnHasValue returns true if the input has a primitive value.
func fnHasValue(_ *eval.Context, input types.Collection, _ []interface{}) (types.Collection, error) {
	// "Returns true if the input collection contains a single value which is a
	// FHIR primitive, and it has a primitive value (e.g. as opposed to not
	// having a value and just having extensions)." A primitive with only
	// extensions is read as its element, an object, so it has none, and a
	// complex value is no primitive: false, as fhirpath.js answers. HL7's
	// Java engine answers true there; CONFORMANCE.md records why that is not
	// followed.
	//
	// A single System value of a primitive type, 'a' or @2020, has a value too,
	// as fhirpath.js and the Java engine both answer, though the text speaks of
	// FHIR primitives alone. A quantity is no primitive.
	_, has := primitiveValue(input)
	if !has && len(input) == 1 {
		has = isSystemPrimitive(input[0])
	}
	return types.Collection{types.NewBoolean(has)}, nil
}

// isSystemPrimitive reports whether v is a value of one of the System types a
// FHIR primitive maps to.
func isSystemPrimitive(v types.Value) bool {
	switch v.(type) {
	case types.String, types.Boolean, types.Integer, types.Decimal,
		types.Date, types.DateTime, types.Time:
		return true
	}
	return false
}

// fnGetValue returns "the underlying system value for the FHIR primitive if
// the input collection contains a single value which is a FHIR primitive, and
// it has a primitive value (see discussion for hasValue()). Otherwise the
// return value is empty."
func fnGetValue(_ *eval.Context, input types.Collection, _ []interface{}) (types.Collection, error) {
	if value, has := primitiveValue(input); has {
		return types.Collection{value}, nil
	}
	return types.Collection{}, nil
}

// primitiveValue is the System value of the input when it is a single FHIR
// primitive with a value, which is what hasValue() and getValue() ask about.
func primitiveValue(input types.Collection) (types.Value, bool) {
	if len(input) != 1 || !types.IsFHIRPrimitive(input[0]) {
		return nil, false
	}
	return types.SystemValue(input[0])
}

// fnCombine combines two collections. Its result keeps the input's order and
// then other's, which meets preserveOrder true (3.0.0) and false alike: "When
// preserveOrder is false, or not supplied, there is no expectation of order".
// A preserveOrder of more than one item, or other than a Boolean, ends the
// evaluation; a Boolean written with no value is one, as in allTrue().
func fnCombine(ctx *eval.Context, input types.Collection, args []interface{}) (types.Collection, error) {
	if len(args) == 0 {
		return nil, eval.InvalidArgumentsError("combine", 1, 0)
	}
	if len(args) > 1 {
		if order, ok := args[1].(types.Collection); ok {
			if len(order) > 1 {
				return nil, eval.NewEvalError(eval.ErrSingletonExpected,
					"combine() requires a single value for preserveOrder, got %d items", len(order))
			}
			if len(order) == 1 && !types.IsValueless(order[0]) {
				if _, ok := order[0].(types.Boolean); !ok {
					return nil, eval.TypeError("Boolean", order[0].Type(), "combine")
				}
			}
		}
	}

	other, _ := args[0].(types.Collection)
	// Antes de reservar: lo que pasa del piso no se construye.
	if err := ctx.CheckCombineGrowth(len(input), len(other)); err != nil {
		return nil, err
	}

	result := make(types.Collection, len(input), len(input)+len(other))
	copy(result, input)
	result = append(result, other...)

	return result, nil
}

// fnUnion returns the union of two collections (removes duplicates).
func fnUnion(_ *eval.Context, input types.Collection, args []interface{}) (types.Collection, error) {
	if len(args) == 0 {
		return nil, eval.InvalidArgumentsError("union", 1, 0)
	}

	// Get the other collection
	var other types.Collection
	if o, ok := args[0].(types.Collection); ok {
		other = o
	} else {
		return input, nil
	}

	// Use the Collection.Union method which handles duplicates
	return input.Union(other), nil
}

// fnAs casts the input to a specific type.
func fnAs(ctx *eval.Context, input types.Collection, args []interface{}) (types.Collection, error) {
	if len(args) == 0 {
		return nil, eval.InvalidArgumentsError("as", 1, 0)
	}

	// Get the type name
	typeName := ""
	switch v := args[0].(type) {
	case types.Collection:
		if len(v) > 0 {
			if s, ok := v[0].(types.String); ok {
				typeName = s.Value()
			}
		}
	case types.String:
		typeName = v.Value()
	case string:
		typeName = v
	}

	if typeName == "" || input.Empty() {
		return types.Collection{}, nil
	}

	// Filter elements by type
	// Como el evaluador: desde R5 as() pide un solo item, y se comprueba antes
	// de filtrar.
	if err := ctx.CheckAsSingleton(input); err != nil {
		return nil, err
	}
	// La comparación exacta por nombre no conocía los
	// espacios de nombres ni la jerarquía.
	result := types.Collection{}
	for _, item := range input {
		if ctx.CastMatches(item, typeName) {
			result = append(result, item)
		}
	}

	return result, nil
}

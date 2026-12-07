package fhirpath

import (
	"context"
	"time"

	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/types"
)

// EvalOptions configures expression evaluation.
type EvalOptions struct {
	// Context for cancellation and timeout
	Ctx context.Context

	// Timeout for evaluation (0 means no timeout)
	Timeout time.Duration

	// MaxDepth limits recursion depth for descendants() (0 means default of 100)
	MaxDepth int

	// MaxCollectionSize bounds how far a collection can grow beyond its input
	// (0 or less means no limit). where(), select(), repeat(), repeatAll() and
	// aggregate() hold their collections to it; navigation, children(),
	// descendants() and combine() error only above it and above the nodes of
	// the input (the bytes, for split() and toChars()), so a resource larger
	// than the limit can still be navigated. Evaluate sets no limit; the
	// default applies to the *WithOptions calls.
	MaxCollectionSize int

	// Variables are external variables accessible via %name
	Variables map[string]types.Collection

	// Resolver handles reference resolution for resolve() function
	Resolver ReferenceResolver

	// Model provides FHIR version-specific type metadata.
	// When nil, the engine uses built-in heuristics.
	Model Model

	// HTMLChecker checks HTML for htmlChecks(). When nil, htmlChecks() on an
	// xhtml element or a string ends the evaluation with an error.
	HTMLChecker HTMLChecker

	// Now is the instant now(), today() and timeOfDay() answer, in its own
	// location. When zero, each evaluation reads the time once, when one of
	// them first asks.
	Now time.Time
}

// DefaultOptions returns default evaluation options suitable for production.
func DefaultOptions() *EvalOptions {
	return &EvalOptions{
		Ctx:               context.Background(),
		Timeout:           5 * time.Second,
		MaxDepth:          100,
		MaxCollectionSize: 10000,
		Variables:         make(map[string]types.Collection),
	}
}

// defaultOptions are DefaultOptions as a value, which configureContext copies
// rather than allocating options for every evaluation. Its Variables is nil,
// unlike what DefaultOptions returns, so that a copy does not share one map;
// WithVariable makes one when it sets a variable.
var defaultOptions = func() EvalOptions {
	options := *DefaultOptions()
	options.Variables = nil
	return options
}()

// EvalOption is a functional option for configuring evaluation.
type EvalOption func(*EvalOptions)

// WithContext sets the context for cancellation.
func WithContext(ctx context.Context) EvalOption {
	return func(o *EvalOptions) {
		o.Ctx = ctx
	}
}

// WithNow fixes the instant now(), today() and timeOfDay() answer, in t's own
// location, rather than the time the evaluation reads when one of them first
// asks.
func WithNow(t time.Time) EvalOption {
	return func(o *EvalOptions) {
		o.Now = t
	}
}

// WithTimeout sets the evaluation timeout.
func WithTimeout(d time.Duration) EvalOption {
	return func(o *EvalOptions) {
		o.Timeout = d
	}
}

// WithMaxDepth sets the maximum recursion depth.
func WithMaxDepth(depth int) EvalOption {
	return func(o *EvalOptions) {
		o.MaxDepth = depth
	}
}

// WithMaxCollectionSize bounds how far a collection can grow beyond its input.
// See EvalOptions.MaxCollectionSize.
func WithMaxCollectionSize(size int) EvalOption {
	return func(o *EvalOptions) {
		o.MaxCollectionSize = size
	}
}

// WithVariable sets an external variable.
func WithVariable(name string, value types.Collection) EvalOption {
	return func(o *EvalOptions) {
		if o.Variables == nil {
			o.Variables = make(map[string]types.Collection)
		}
		o.Variables[name] = value
	}
}

// WithResolver sets the reference resolver.
func WithResolver(r ReferenceResolver) EvalOption {
	return func(o *EvalOptions) {
		o.Resolver = r
	}
}

// WithHTMLChecker sets the checker htmlChecks() asks.
func WithHTMLChecker(hc HTMLChecker) EvalOption {
	return func(o *EvalOptions) {
		o.HTMLChecker = hc
	}
}

// HTMLChecker checks HTML for htmlChecks(), which "returns true if the rules
// around HTML usage are met, and false if they are not": a narrative's xhtml,
// or a string, with no scripts, no external references, only the elements FHIR
// permits. The rules
// are FHIR's, so the caller, which validates the rest of the resource, brings
// them.
type HTMLChecker = eval.HTMLChecker

// ReferenceResolver resolves FHIR references for the resolve() function.
type ReferenceResolver interface {
	// Resolve takes a reference string (e.g., "Patient/123") and returns the resource.
	Resolve(ctx context.Context, reference string) ([]byte, error)
}

// EvaluateWithOptions evaluates an expression with custom options.
func (e *Expression) EvaluateWithOptions(resource []byte, opts ...EvalOption) (types.Collection, error) {
	evalCtx, done := configureContext(eval.NewContext(resource), opts...)
	defer done()

	return e.EvaluateWithContext(evalCtx)
}

// configureContext applies the options to an evaluation context, returning it
// with the call that releases what a timeout holds.
//
// The context is taken rather than made here, so that the same options can be
// applied to an evaluation over a resource read for the occasion and to one
// over a Document, which carries a reading of its own.
func configureContext(evalCtx *eval.Context, opts ...EvalOption) (configured *eval.Context, done func()) {
	options := defaultOptions
	// An option a caller writes may set a variable into the map directly, as
	// DefaultOptions always offered one, so there is one whenever an option is
	// given; an evaluation given none makes none.
	if len(opts) > 0 {
		options.Variables = make(map[string]types.Collection)
	}
	for _, opt := range opts {
		opt(&options)
	}

	// The timeout is a deadline the context checks, not a timer: see
	// eval.Context.SetDeadline.
	done = func() {}
	if options.Timeout > 0 {
		done = evalCtx.SetDeadline(time.Now().Add(options.Timeout))
	}

	// Set variables
	for name, value := range options.Variables {
		evalCtx.SetVariable(name, value)
	}

	if !options.Now.IsZero() {
		evalCtx.SetNow(options.Now)
	}

	// Set limits in context
	evalCtx.SetLimit("maxDepth", options.MaxDepth)
	evalCtx.SetLimit("maxCollectionSize", options.MaxCollectionSize)
	evalCtx.SetContext(options.Ctx)

	// Set resolver if provided
	if options.Resolver != nil {
		evalCtx.SetResolver(newResolverAdapter(options.Resolver))
	}

	if options.HTMLChecker != nil {
		evalCtx.SetHTMLChecker(options.HTMLChecker)
	}

	// Set model if provided
	if options.Model != nil {
		evalCtx.SetModel(newModelAdapter(options.Model))
	}

	return evalCtx, done
}

// resolverAdapter adapts ReferenceResolver to eval.Resolver
type resolverAdapter struct {
	resolver ReferenceResolver
}

func newResolverAdapter(r ReferenceResolver) *resolverAdapter {
	return &resolverAdapter{resolver: r}
}

func (a *resolverAdapter) Resolve(ctx context.Context, reference string) ([]byte, error) {
	return a.resolver.Resolve(ctx, reference)
}

// modelAdapter adapts fhirpath.Model to eval.Model
type modelAdapter struct {
	model     Model
	fhirTypes FHIRTypes
}

// newModelAdapter wraps a model for the evaluator. A model that orders
// children gets an adapter that does too; one that does not gets one without
// the method, since having it at all is what tells the evaluator to order.
func newModelAdapter(m Model) eval.Model {
	fhirTypes, _ := m.(FHIRTypes)
	if ordered, ok := m.(ElementOrder); ok {
		return &orderingModelAdapter{modelAdapter: modelAdapter{model: m, fhirTypes: fhirTypes}, order: ordered}
	}
	return &modelAdapter{model: m, fhirTypes: fhirTypes}
}

func (a *modelAdapter) ChoiceTypes(path string) []string      { return a.model.ChoiceTypes(path) }
func (a *modelAdapter) ReferenceTargets(path string) []string { return a.model.ReferenceTargets(path) }
func (a *modelAdapter) ParentType(typeName string) string     { return a.model.ParentType(typeName) }
func (a *modelAdapter) IsSubtype(child, parent string) bool   { return a.model.IsSubtype(child, parent) }
func (a *modelAdapter) ResolvePath(path string) string        { return a.model.ResolvePath(path) }
func (a *modelAdapter) IsResource(typeName string) bool       { return a.model.IsResource(typeName) }

// TypeOf gives an element whose type code is a System type the FHIR type the
// model names for it, where it names one: see FHIRTypes.
func (a *modelAdapter) TypeOf(path string) string {
	return declaredType(a.model, a.fhirTypes, path)
}

// FHIRVersion forwards the version when the wrapped model declares one, and
// returns "" otherwise, which the evaluator reads as pre-R5.
func (a *modelAdapter) FHIRVersion() string {
	if versioned, ok := a.model.(VersionedModel); ok {
		return versioned.FHIRVersion()
	}
	return ""
}

// orderingModelAdapter is the adapter for a model that implements
// ElementOrder, forwarding the order a definition lists its children in.
type orderingModelAdapter struct {
	modelAdapter
	order ElementOrder
}

func (a *orderingModelAdapter) ChildElements(path string) []string {
	return a.order.ChildElements(path)
}

// LookupType forwards a type-name lookup, reporting separately whether the
// wrapped model could answer at all.
//
// The two results have to stay apart: a model that cannot enumerate its types
// is not a model in which every type is missing, and collapsing the two would
// turn every type specifier into an error.
func (a *modelAdapter) LookupType(typeName string) (known, supported bool) {
	registry, ok := a.model.(TypeRegistry)
	if !ok {
		return false, false
	}
	return registry.HasType(typeName), true
}

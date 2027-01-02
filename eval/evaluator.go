package eval

import (
	"context"
	"errors"
	"maps"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/antlr4-go/antlr/v4"

	"github.com/gofhir/fhirpath/parser/grammar"
	"github.com/gofhir/fhirpath/types"
)

// FuncImpl is the signature for function implementations.
type FuncImpl func(ctx *Context, input types.Collection, args []interface{}) (types.Collection, error)

// FuncDef defines a FHIRPath function.
type FuncDef struct {
	Name     string
	MinArgs  int
	MaxArgs  int
	Fn       FuncImpl
	TypeArgs []int // Indices of arguments that are type specifiers (extracted as strings, not evaluated as expressions)
}

// FuncRegistry is an interface for function lookup.
type FuncRegistry interface {
	Get(name string) (FuncDef, bool)
}

// Resolver handles FHIR reference resolution.
type Resolver interface {
	Resolve(ctx context.Context, reference string) ([]byte, error)
}

// TerminologyService handles terminology operations like ValueSet membership.
//
// What MemberOf is given as code is a map[string]interface{} with those of
// these keys the input has:
//
//   - "type" (string): the type the engine reads the input as, the one is and
//     ofType() go by: "Coding", "CodeableConcept", a primitive's such as "code"
//     or "uri", "String" for a System String, or a type the model derives from
//     Coding or CodeableConcept. It is not a promise that a model declared it:
//     under a path the model does not know it is guessed from the fields. It is
//     missing when the evaluation has no model.
//   - "system", "code", "version", "display", "text" (string): the input's own
//     fields; a value held as a string is its "code".
//   - "coding" ([]map[string]interface{}): a CodeableConcept's codings, each
//     with those of "system", "code" and "version" it has, and no "type".
//
// For a concept of two codings:
//
//	map[string]interface{}{
//		"type":   "CodeableConcept",
//		"coding": []map[string]interface{}{{"system": "s", "code": "2020"}, {"code": "T10"}},
//		"text":   "2020",
//	}
//
// With a model, MemberOf is asked about a string of any FHIR type, a Coding or
// a CodeableConcept; a Coding or CodeableConcept with none of these fields is
// passed with its "type" alone. Without one it is asked about a string and any
// object that gives one of the keys: a field that should be a string and is
// not gives none. What it is not asked about, and a primitive
// with no value, memberOf() answers with empty.
type TerminologyService interface {
	// MemberOf checks if a code/Coding/CodeableConcept is in the specified ValueSet.
	// Returns true if the code is in the ValueSet, false otherwise.
	// Returns error if the ValueSet cannot be resolved or validation fails.
	MemberOf(ctx context.Context, code interface{}, valueSetURL string) (bool, error)
}

// Subsumer is what a TerminologyService implements when it can also tell
// subsumption, for subsumes() and subsumedBy(). source and given are given as
// MemberOf's code is (see TerminologyService): a Coding or CodeableConcept as a
// map, with its "type" when the evaluation has a model.
type Subsumer interface {
	// Subsumes reports whether source subsumes given.
	Subsumes(ctx context.Context, source, given interface{}) (bool, error)
}

// HTMLChecker checks HTML for htmlChecks(): a narrative's xhtml, or a string
// holding HTML, against FHIR's rules, no scripts, no external references, only
// the elements FHIR permits. It is the caller's, as the rules are FHIR's and
// not the language's.
type HTMLChecker interface {
	// HTMLChecks reports whether the HTML passes FHIR's checks.
	HTMLChecks(ctx context.Context, html string) (bool, error)
}

// ProfileValidator handles profile conformance validation.
type ProfileValidator interface {
	// ConformsTo checks if a resource conforms to the specified profile.
	// Returns true if the resource conforms, false otherwise.
	ConformsTo(ctx context.Context, resource []byte, profileURL string) (bool, error)
}

// Model provides FHIR version-specific type and path metadata.
// When set on a Context, the evaluator uses it for precise polymorphic
// field resolution, type hierarchy checking, and path-based type inference.
// When nil, the evaluator falls back to built-in heuristics.
type Model interface {
	ChoiceTypes(path string) []string
	TypeOf(path string) string
	ReferenceTargets(path string) []string
	ParentType(typeName string) string
	IsSubtype(child, parent string) bool
	ResolvePath(path string) string
	IsResource(typeName string) bool
}

// Evaluator evaluates FHIRPath expressions using the visitor pattern.
type Evaluator struct {
	grammar.BasefhirpathVisitor
	ctx   *Context
	funcs FuncRegistry
}

// Context holds the evaluation state. It serves one evaluation at a time: an
// evaluation writes to it, the instant now() answers among other things, so
// concurrent evaluations each need their own (Document.Context makes one per
// evaluation).
type Context struct {
	root               types.Collection
	this               types.Collection
	index              int
	total              types.Collection // $total inside aggregate(); nil outside it
	variables          map[string]types.Collection
	outer              types.Collection            // scope a function's arguments are evaluated in
	defined            map[string]types.Collection // variables introduced by defineVariable()
	limits             map[string]int
	maxDepth           int       // see SetLimit
	maxCollectionSize  int       // see SetLimit
	deadline           *deadline // see SetDeadline
	goCtx              context.Context
	resolver           Resolver
	terminologyService TerminologyService
	profileValidator   ProfileValidator
	htmlChecker        HTMLChecker
	model              Model              // FHIR version-specific model data (nil = use heuristics)
	equivalence        *types.Equivalence // how ~ types objects under model; see SetModel
	path               string             // the root's FHIR path, given with SetPath (e.g., "Patient.name")
	data               []byte             // the root as read by NewContext, to read again under a model's type
	validJSON          bool               // data was given as already checked. See NewContextForValidJSON.
	placed             bool               // whether the root is read under a model's type. See placeRoot.
	clock              *clock             // the instant now(), today() and timeOfDay() answer. See Now.
	floor              *floorCache        // the input's size the growth checks measure against. See startEvaluation.
	rootMemo           *RootSizes         // what a root evaluated many times measures. See UseRootSizes.
}

// nowSource is where an evaluation reads the current time from.
var nowSource = time.Now

// clock is the instant one evaluation answers the current time with, read
// the first time something asks for it, or fixed by SetNow. It is held by
// pointer: contexts are copied by value, and the copies an evaluation makes
// share it.
type clock struct {
	once  sync.Once
	at    time.Time
	fixed bool
}

func (c *clock) now() time.Time {
	if c.fixed {
		return c.at
	}
	c.once.Do(func() { c.at = nowSource() })
	return c.at
}

// Now is the instant this evaluation answers now(), today() and timeOfDay()
// with: "these operators should return the same value regardless of how many
// times they are evaluated within any given expression" (FHIRPath 2.0.0 and
// 3.0.0). It is read once per evaluation, the first time one of them asks,
// unless SetNow fixed it. Outside an evaluation it is the fixed instant, or
// else the current time. An expression a function evaluates on its own, as
// a custom function may, is another expression and reads its own instant.
func (c *Context) Now() time.Time {
	if c.clock == nil {
		return nowSource()
	}
	return c.clock.now()
}

// SetNow fixes the instant evaluations on this context answer the current
// time with, in t's own location, as a caller evaluating against a known
// time needs. It applies to this context and to copies made after it, and
// every evaluation on it then answers t. It is meant to be called before
// evaluating: called partway through an evaluation, the calls before it have
// answered the evaluation's own instant.
func (c *Context) SetNow(t time.Time) {
	c.clock = &clock{at: t, fixed: true}
}

// FHIR environment variables with a fixed value, defined by the FHIR
// specification rather than supplied by the caller. Invariants such as age-1,
// drt-1, cnt-3 and dis-1 compare against %ucum.
const (
	ucumSystem  = "http://unitsofmeasure.org"
	sctSystem   = "http://snomed.info/sct"
	loincSystem = "http://loinc.org"

	// Prefixes for the parameterized forms %"vs-[name]" and %"ext-[name]".
	valueSetPrefix          = "vs-"
	valueSetBaseURL         = "http://hl7.org/fhir/ValueSet/"
	structureDefPrefix      = "ext-"
	structureDefinitionBase = "http://hl7.org/fhir/StructureDefinition/"
)

// NewContext creates a new evaluation context.
// Automatically sets %resource, %rootResource, and %context to the root resource for FHIR constraint evaluation.
// Per FHIRPath spec:
//   - %resource: the root resource being evaluated
//   - %rootResource: the root resource in the evaluation context (differs from %resource for contained/Bundle resources)
//   - %context: the original node passed to the evaluation engine (same as %resource for top-level evaluation)
//
// The fixed FHIR constants %ucum, %sct and %loinc are also defined; callers can
// override any of them via SetVariable.
func NewContext(resource []byte) *Context {
	//nolint:errcheck // Empty collection is acceptable for invalid JSON in context creation
	root, _ := types.JSONToCollection(resource)
	return newContextFor(resource, root)
}

// NewContextForValidJSON is NewContext for a document already known to be
// well formed — one its caller has decoded or checked, as a validator does
// before evaluating anything on it. It reads the root without first scanning
// the whole document to check it, which NewContext does and which costs more
// than many evaluations: the document is read only as far as expressions ask.
//
// On a document that is not well formed it answers what it can read, not
// empty as NewContext does: one cut off after a nested object can read as
// though it were whole. Use NewContext for a document that has not been
// checked.
func NewContextForValidJSON(resource []byte) *Context {
	//nolint:errcheck // Empty collection is acceptable for invalid JSON in context creation
	root, _ := types.ReadRoot(resource)
	ctx := newContextFor(resource, root)
	ctx.validJSON = true
	return ctx
}

// newContextFor makes the context for a root read from resource.
func newContextFor(resource []byte, root types.Collection) *Context {
	markPrivate(root)

	ctx := NewContextForRoot(root)
	// Kept so that the root can be read again under the type a model gives
	// it, once a model and the root's path are both known. See placeRoot.
	ctx.data = resource
	return ctx
}

// NewContextForRoot creates an evaluation context for a resource that has
// already been read, so that several expressions can be evaluated over one
// reading of it.
//
// The variables the specification fixes are answered by builtinVariable rather
// than stored: %resource, %rootResource and %context are the root itself, and
// %ucum, %sct and %loinc are constants. An evaluation that never sets a
// variable of its own then allocates no map at all, which matters because a
// context is built per evaluation.
func NewContextForRoot(root types.Collection) *Context {
	return &Context{
		root:  root,
		this:  root,
		goCtx: context.Background(),
	}
}

// builtinVariable answers the environment variables the specification fixes.
// A variable the caller set through SetVariable is consulted first, so these
// remain overridable — %rootResource in particular, which nested evaluation of
// a contained resource redefines.
func (c *Context) builtinVariable(name string) (types.Collection, bool) {
	switch name {
	case "resource", "rootResource", "context":
		return c.root, true
	case "ucum":
		return types.Collection{types.NewString(ucumSystem)}, true
	case "sct":
		return types.Collection{types.NewString(sctSystem)}, true
	case "loinc":
		return types.Collection{types.NewString(loincSystem)}, true
	}
	return nil, false
}

// SetLimit sets a limit value (e.g., maxDepth, maxCollectionSize).
//
// The two limits every evaluation sets are kept in fields, so that setting
// them costs no map; any other name is kept in one.
func (c *Context) SetLimit(name string, value int) {
	switch name {
	case "maxDepth":
		c.maxDepth = value
	case "maxCollectionSize":
		c.maxCollectionSize = value
	default:
		if c.limits == nil {
			c.limits = make(map[string]int)
		}
		c.limits[name] = value
	}
}

// GetLimit gets a limit value.
func (c *Context) GetLimit(name string) int {
	switch name {
	case "maxDepth":
		return c.maxDepth
	case "maxCollectionSize":
		return c.maxCollectionSize
	}
	if c.limits == nil {
		return 0
	}
	return c.limits[name]
}

// SetContext sets the Go context for cancellation.
func (c *Context) SetContext(ctx context.Context) {
	c.goCtx = ctx
}

// Context returns the Go context, carrying the evaluation's deadline when one
// was set with SetDeadline.
func (c *Context) Context() context.Context {
	base := c.goCtx
	if base == nil {
		base = context.Background()
	}
	if c.deadline == nil {
		return base
	}
	return c.deadline.context(base)
}

// deadline is when an evaluation runs out of time, and the Go context carrying
// it once something asked for one. It is shared by the copies of a context an
// evaluation makes, so that one timer serves them all and releasing it stops
// it.
type deadline struct {
	at     time.Time
	ctx    context.Context
	cancel context.CancelFunc
}

func (d *deadline) context(base context.Context) context.Context {
	if d.ctx == nil {
		d.ctx, d.cancel = context.WithDeadline(base, d.at)
	}
	return d.ctx
}

// SetDeadline sets when the evaluation runs out of time, and returns the
// function that releases what keeping it costs, to be called once the
// evaluation is done, as a context.CancelFunc is.
//
// It answers what context.WithTimeout did without starting a timer for every
// evaluation: CheckCancellation compares the time with the deadline, and the
// Go context carrying it is made only when something calls out with one — a
// resolver, a terminology service, a regular expression — which most
// evaluations never do.
func (c *Context) SetDeadline(at time.Time) (release func()) {
	d := &deadline{at: at}
	c.deadline = d
	return func() {
		if d.cancel != nil {
			d.cancel()
		}
	}
}

// SetResolver sets the reference resolver.
func (c *Context) SetResolver(r Resolver) {
	c.resolver = r
}

// GetResolver returns the reference resolver.
func (c *Context) GetResolver() Resolver {
	return c.resolver
}

// SetTerminologyService sets the terminology service for memberOf validation.
func (c *Context) SetTerminologyService(ts TerminologyService) {
	c.terminologyService = ts
}

// GetTerminologyService returns the terminology service.
func (c *Context) GetTerminologyService() TerminologyService {
	return c.terminologyService
}

// SetProfileValidator sets the profile validator for conformsTo validation.
func (c *Context) SetProfileValidator(pv ProfileValidator) {
	c.profileValidator = pv
}

// GetProfileValidator returns the profile validator.
func (c *Context) GetProfileValidator() ProfileValidator {
	return c.profileValidator
}

// SetHTMLChecker sets the checker htmlChecks() asks.
func (c *Context) SetHTMLChecker(hc HTMLChecker) {
	c.htmlChecker = hc
}

// GetHTMLChecker returns the checker htmlChecks() asks.
func (c *Context) GetHTMLChecker() HTMLChecker {
	return c.htmlChecker
}

// SetModel sets the FHIR model for version-specific type resolution.
func (c *Context) SetModel(m Model) {
	c.model = m
	c.equivalence = nil // it types by the model
	c.placeRoot()
}

// GetModel returns the FHIR model, or nil if not set.
func (c *Context) GetModel() Model {
	return c.model
}

// SetPath sets the FHIR path of the root the expression is evaluated against —
// "Patient.name" for a HumanName taken out of a Patient — so that a model can
// resolve the root's fields. A resource needs none.
func (c *Context) SetPath(path string) {
	c.path = path
	c.placeRoot()
}

// placeRoot reads the root again as the type the model gives the path set with
// SetPath, once both are known, in whichever order they were given. A root that
// is an element — what a validator evaluates an element's invariants on — was
// otherwise typed from its shape: "2019-12-08" at Observation.effectiveDateTime
// was a Date, and $this is dateTime was false.
//
// A path the model does not know, no path, or no model reads the root as
// NewContext did: a context reused for another element follows the path it is
// given now, not one it was given before. A root not read from JSON by
// NewContext is left as it is.
func (c *Context) placeRoot() {
	if c.data == nil {
		return
	}

	fhirType := ""
	if c.model != nil && c.path != "" {
		fhirType = rootType(c.model, c.path)
	}
	if fhirType == "" && !c.placed {
		return
	}

	// A document its caller checked is read again without scanning it, as it
	// was read the first time.
	read := types.JSONToCollectionWithType
	if c.validJSON {
		read = types.ReadRootWithType
	}
	root, err := read(c.data, fhirType)
	if err != nil {
		return
	}
	markPrivate(root)
	c.root = root
	c.this = root
	c.placed = fhirType != ""
}

// markPrivate marks the objects of a root this context read itself private:
// no other goroutine holds them. See types.ObjectValue.MarkPrivate.
func markPrivate(root types.Collection) {
	for _, value := range root {
		if obj, ok := value.(*types.ObjectValue); ok {
			obj.MarkPrivate()
		}
	}
}

// rootType returns the type a model gives a path. A model may know a choice
// element only by its base name — Observation.effective, with dateTime among
// its choice types — so a variant's path that it does not know is tried as the
// base name and a choice type: Observation.effectiveDateTime as
// Observation.effective and dateTime.
func rootType(m Model, path string) string {
	path = m.ResolvePath(path)
	if t := m.TypeOf(path); t != "" {
		return t
	}

	dot := strings.LastIndex(path, ".")
	if dot < 0 {
		return ""
	}
	parent, name := path[:dot], path[dot+1:]
	for i := 1; i < len(name); i++ {
		if name[i] < 'A' || name[i] > 'Z' {
			continue
		}
		base, suffix := name[:i], name[i:]
		for _, choiceType := range m.ChoiceTypes(parent + "." + base) {
			if choiceType != "" && strings.ToUpper(choiceType[:1])+choiceType[1:] == suffix {
				return choiceType
			}
		}
	}
	return ""
}

// Path returns the path set with SetPath.
func (c *Context) Path() string {
	return c.path
}

// PathOf returns the path a model resolves obj's fields beneath: the element
// it was reached as, or for the root, the path given with SetPath.
func (c *Context) PathOf(obj *types.ObjectValue) string {
	if path := obj.ElementPath(); path != "" {
		return path
	}
	for _, value := range c.root {
		if value == types.Value(obj) {
			return c.path
		}
	}
	return ""
}

// Member navigates to the members called name of the items in input, as the
// expression input.name does: with a model, each member is read as the type
// the model gives it and placed at its element, beneath which the next step
// resolves; a primitive is navigated through the element FHIR writes beside
// it. A function whose result is defined as a navigation, such as FHIR's
// extension(url), reads through it so that it answers as that navigation.
//
// As navigation does, it records on each member object the element it was
// placed at, which persists on the objects a Document caches, and a name
// that starts with a capital letter selects the items of that type rather
// than a member.
//
// It does not check the size of what it builds, as the expression does; a
// caller that wants the check uses MemberChecked.
func (c *Context) Member(input types.Collection, name string) types.Collection {
	//nolint:errcheck // sin revisión, navigateMember no devuelve error
	result, _ := (&Evaluator{ctx: c}).navigateMember(input, name, false)
	return result
}

// MemberChecked is Member that also errors when the members it collects grow
// the collection beyond what the collection-size limit allows: more than the
// larger of the limit and the nodes of the input.
func (c *Context) MemberChecked(input types.Collection, name string) (types.Collection, error) {
	return (&Evaluator{ctx: c}).navigateMember(input, name, true)
}

// CheckCancellation checks if the context has been canceled.
func (c *Context) CheckCancellation() error {
	if c.deadline != nil && !time.Now().Before(c.deadline.at) {
		return context.DeadlineExceeded
	}
	if c.goCtx == nil {
		return nil
	}
	select {
	case <-c.goCtx.Done():
		return c.goCtx.Err()
	default:
		return nil
	}
}

// CheckCollectionSize validates that a collection doesn't exceed the maximum size.
// Returns an error if the collection is too large.
func (c *Context) CheckCollectionSize(col types.Collection) error {
	maxSize := c.GetLimit("maxCollectionSize")
	if maxSize > 0 && len(col) > maxSize {
		return NewEvalError(ErrInvalidExpression,
			"collection size %d exceeds maximum allowed %d", len(col), maxSize)
	}
	return nil
}

// EnforceCollectionLimit truncates a collection if it exceeds the maximum size.
// Returns the (possibly truncated) collection and whether truncation occurred.
func (c *Context) EnforceCollectionLimit(col types.Collection) (types.Collection, bool) {
	maxSize := c.GetLimit("maxCollectionSize")
	if maxSize > 0 && len(col) > maxSize {
		return col[:maxSize], true
	}
	return col, false
}

// Root returns the root collection.
//
// A root NewContext read is the context's own: it is private, so it keeps
// what it works out about itself, and must not be read from other goroutines
// while this context evaluates. To share a resource across goroutines, read it
// with types.JSONToCollection, which gives a root that is only ever read, or
// call MarkShared on the objects of this one once the context is done with it.
// A root given to NewContextForRoot is returned as it was given.
func (c *Context) Root() types.Collection {
	return c.root
}

// This returns the current $this value. Before evaluation it is the root, with
// the same ownership as Root describes.
func (c *Context) This() types.Collection {
	return c.this
}

// WithThis returns a new context with the given $this value.
func (c *Context) WithThis(this types.Collection) *Context {
	newCtx := *c
	newCtx.this = this
	return &newCtx
}

// WithIndex returns a new context with the given $index value.
func (c *Context) WithIndex(index int) *Context {
	newCtx := *c
	newCtx.index = index
	return &newCtx
}

// SetVariable sets an external variable.
func (c *Context) SetVariable(name string, value types.Collection) {
	if c.variables == nil {
		c.variables = make(map[string]types.Collection, 4)
	}
	c.variables[name] = value
}

// GetVariable gets an external variable.
func (c *Context) GetVariable(name string) (types.Collection, bool) {
	// A variable introduced by defineVariable() takes precedence: it belongs to
	// the expression currently being evaluated, which is narrower than the
	// environment the caller set up.
	if v, ok := c.defined[name]; ok {
		return v, true
	}

	if v, ok := c.variables[name]; ok {
		return v, true
	}

	return c.builtinVariable(name)
}

// DefineVariable introduces a variable for the remainder of the current
// expression scope, as defineVariable() does.
//
// Redefining a name already in scope is an error the specification calls for
// explicitly: "If the name already exists in the current expression scope, the
// evaluation will end and signal an error to the calling environment." That
// covers the environment's own variables, so an expression cannot shadow
// %resource or %context either.
func (c *Context) DefineVariable(name string, value types.Collection) error {
	if _, exists := c.defined[name]; exists {
		return NewEvalError(ErrInvalidOperation, "variable %%%s is already defined in this scope", name)
	}
	if _, exists := c.variables[name]; exists {
		return NewEvalError(ErrInvalidOperation, "variable %%%s is already defined by the evaluation environment", name)
	}
	if _, exists := c.builtinVariable(name); exists {
		return NewEvalError(ErrInvalidOperation, "variable %%%s is already defined by the evaluation environment", name)
	}

	if c.defined == nil {
		c.defined = make(map[string]types.Collection, 1)
	}
	c.defined[name] = value
	return nil
}

// enterIterationScope opens the scope one element of an iteration is evaluated
// in, returning the call that closes it.
//
// Two things belong to that scope. Variables defined inside it are discarded at
// the end, so the second element of select(defineVariable('x')...) does not find
// x already defined — the specification describes exactly this: "the temporary
// variable would be popped off the stack". And the scope a function's arguments
// are navigated from becomes the element itself, so that in
// where(substring($this.length()-3) = 'ter') the argument reads the item under
// test rather than whatever preceded the iteration.
//
// Variables are copied only when there are any, so an expression that never
// calls defineVariable() pays a length check per element.
func (c *Context) enterIterationScope() func() {
	outer := c.outer
	c.outer = nil

	if len(c.defined) == 0 {
		// Nothing defined yet, so ending the scope means discarding whatever the
		// iteration introduces
		return func() {
			c.defined = nil
			c.outer = outer
		}
	}

	saved := make(map[string]types.Collection, len(c.defined))
	for name, value := range c.defined {
		saved[name] = value
	}
	return func() {
		c.defined = saved
		c.outer = outer
	}
}

// NewEvaluator creates a new evaluator with the given context and function registry.
func NewEvaluator(ctx *Context, funcs FuncRegistry) *Evaluator {
	return &Evaluator{ctx: ctx, funcs: funcs}
}

// Evaluate evaluates a parse tree and returns the result.
func (e *Evaluator) Evaluate(tree antlr.ParseTree) (types.Collection, error) {
	defer startEvaluation(e.ctx).end()
	result := e.Visit(tree)
	if err, ok := result.(error); ok {
		return nil, err
	}
	if col, ok := result.(types.Collection); ok {
		return handOver(col), nil
	}
	return types.Collection{}, nil
}

// Visit dispatches to the appropriate visitor method.
func (e *Evaluator) Visit(tree antlr.ParseTree) interface{} {
	if tree == nil {
		return types.Collection{}
	}
	return tree.Accept(e)
}

// VisitEntireExpression visits the root expression.
func (e *Evaluator) VisitEntireExpression(ctx *grammar.EntireExpressionContext) interface{} {
	return e.Visit(ctx.Expression())
}

// VisitTermExpression visits a term expression.
func (e *Evaluator) VisitTermExpression(ctx *grammar.TermExpressionContext) interface{} {
	return e.Visit(ctx.Term())
}

// VisitInvocationTerm visits an invocation term.
func (e *Evaluator) VisitInvocationTerm(ctx *grammar.InvocationTermContext) interface{} {
	return e.Visit(ctx.Invocation())
}

// VisitLiteralTerm visits a literal term.
func (e *Evaluator) VisitLiteralTerm(ctx *grammar.LiteralTermContext) interface{} {
	return e.Visit(ctx.Literal())
}

// VisitParenthesizedTerm visits a parenthesized expression.
func (e *Evaluator) VisitParenthesizedTerm(ctx *grammar.ParenthesizedTermContext) interface{} {
	return e.Visit(ctx.Expression())
}

// VisitExternalConstantTerm visits an external constant.
func (e *Evaluator) VisitExternalConstantTerm(ctx *grammar.ExternalConstantTermContext) interface{} {
	return e.Visit(ctx.ExternalConstant())
}

// VisitExternalConstant visits an external constant (%name).
func (e *Evaluator) VisitExternalConstant(ctx *grammar.ExternalConstantContext) interface{} {
	var name string
	if ctx.Identifier() != nil {
		name = UnquoteName(ctx.Identifier().GetText())
	} else if ctx.STRING() != nil {
		name = UnquoteName(ctx.STRING().GetText())
	}

	if value, ok := e.ctx.GetVariable(name); ok {
		return value
	}
	if url, ok := fhirConstantURL(name); ok {
		return types.Collection{types.NewString(url)}
	}
	return NewEvalError(ErrInvalidPath, "undefined variable: %%%s", name)
}

// fhirConstantURL resolves the parameterized FHIR environment variables
// %"vs-[name]" and %"ext-[name]" to their canonical URLs.
// Note that the FHIR specification writes them with double quotes, which the
// FHIRPath grammar does not accept; use %'vs-name' or %`vs-name` instead.
func fhirConstantURL(name string) (string, bool) {
	switch {
	case strings.HasPrefix(name, valueSetPrefix):
		return valueSetBaseURL + strings.TrimPrefix(name, valueSetPrefix), true
	case strings.HasPrefix(name, structureDefPrefix):
		return structureDefinitionBase + strings.TrimPrefix(name, structureDefPrefix), true
	}
	return "", false
}

// Literal visitors

// VisitNullLiteral visits a null literal {}.
func (e *Evaluator) VisitNullLiteral(ctx *grammar.NullLiteralContext) interface{} {
	return types.Collection{}
}

// VisitBooleanLiteral visits a boolean literal.
func (e *Evaluator) VisitBooleanLiteral(ctx *grammar.BooleanLiteralContext) interface{} {
	text := ctx.GetText()
	return types.Collection{types.NewBoolean(text == "true")}
}

// VisitStringLiteral visits a string literal.
func (e *Evaluator) VisitStringLiteral(ctx *grammar.StringLiteralContext) interface{} {
	text := unquoteString(ctx.STRING().GetText())
	return types.Collection{types.NewString(text)}
}

// VisitNumberLiteral visits a number literal.
func (e *Evaluator) VisitNumberLiteral(ctx *grammar.NumberLiteralContext) interface{} {
	text := ctx.NUMBER().GetText()

	// Check if it's an integer
	if !strings.Contains(text, ".") {
		if i, err := strconv.ParseInt(text, 10, 64); err == nil {
			return types.Collection{types.NewInteger(i)}
		}
	}

	// Parse as decimal
	d, err := types.NewDecimal(text)
	if errors.Is(err, types.ErrDecimalRange) {
		// A literal beyond the decimals this engine holds overflows, as the
		// same text does through toDecimal()
		return types.Collection{}
	}
	if err != nil {
		return ParseError("invalid number: " + text)
	}
	return types.Collection{d}
}

// VisitDateLiteral visits a date literal.
func (e *Evaluator) VisitDateLiteral(ctx *grammar.DateLiteralContext) interface{} {
	text := ctx.DATE().GetText()
	// Remove the @ prefix
	if text != "" && text[0] == '@' {
		text = text[1:]
	}
	d, err := types.NewDate(text)
	if err != nil {
		return ParseError("invalid date: " + text)
	}
	return types.Collection{d}
}

// VisitDateTimeLiteral visits a datetime literal.
func (e *Evaluator) VisitDateTimeLiteral(ctx *grammar.DateTimeLiteralContext) interface{} {
	text := ctx.DATETIME().GetText()
	// Remove the @ prefix
	if text != "" && text[0] == '@' {
		text = text[1:]
	}
	dt, err := types.NewDateTime(text)
	if err != nil {
		return ParseError("invalid datetime: " + text)
	}
	return types.Collection{dt}
}

// VisitTimeLiteral visits a time literal.
func (e *Evaluator) VisitTimeLiteral(ctx *grammar.TimeLiteralContext) interface{} {
	text := ctx.TIME().GetText()
	// Remove the @ prefix
	if text != "" && text[0] == '@' {
		text = text[1:]
	}
	t, err := types.NewTime(text)
	if err != nil {
		return ParseError("invalid time: " + text)
	}
	return types.Collection{t}
}

// VisitQuantityLiteral visits a quantity literal.
func (e *Evaluator) VisitQuantityLiteral(ctx *grammar.QuantityLiteralContext) interface{} {
	text := ctx.GetText()
	q, err := types.NewQuantity(text)
	if errors.Is(err, types.ErrDecimalRange) {
		// A value beyond the decimals this engine holds overflows, as a
		// number literal does
		return types.Collection{}
	}
	if err != nil {
		return ParseError("invalid quantity: " + text)
	}
	return types.Collection{q}
}

// Invocation visitors

// VisitMemberInvocation visits a member access.
func (e *Evaluator) VisitMemberInvocation(ctx *grammar.MemberInvocationContext) interface{} {
	name := UnquoteName(ctx.Identifier().GetText())
	result, err := e.navigateMember(e.ctx.This(), name, true)
	if err != nil {
		return err
	}
	return result
}

// VisitFunctionInvocation visits a function call.
//
// The compiled form is what evaluates a call, so the visitor builds it and
// runs it. Reaching a call through the visitor at all means an enclosing
// construct is not compiled yet, which is rare and getting rarer; keeping one
// implementation matters more than what that path costs.
func (e *Evaluator) VisitFunctionInvocation(ctx *grammar.FunctionInvocationContext) interface{} {
	return compileFunction(ctx)(e)
}

// evaluateWhere evaluates the where() function with per-element criteria.
func (e *Evaluator) evaluateWhere(input types.Collection, criteria Node) interface{} {
	result := types.Collection{}

	// Check collection size limit
	if err := e.ctx.CheckCollectionSize(input); err != nil {
		return err
	}

	for i, item := range input {
		// Check for cancellation periodically (every 100 iterations)
		if i%100 == 0 {
			if err := e.ctx.CheckCancellation(); err != nil {
				return err
			}
		}

		// Set $this to current item and $index
		oldThis := e.ctx.this
		oldIndex := e.ctx.index
		endScope := e.ctx.enterIterationScope()
		e.ctx.this = types.Collection{item}
		e.ctx.index = i

		// Evaluate the criteria
		criteriaResult := criteria(e)

		// Restore context
		e.ctx.this = oldThis
		e.ctx.index = oldIndex
		endScope()

		if err, ok := criteriaResult.(error); ok {
			return err
		}

		// Check if criteria is true
		if col, ok := criteriaResult.(types.Collection); ok {
			if err := criteriaSingleton("where", col); err != nil {
				return err
			}
			if val, isBool := col.SingletonBoolean(); isBool && val {
				result = append(result, item)
			}
		}
	}

	return result
}

// criteriaSingleton refuses criteria that evaluate to more than one item.
// where() says: "If the result of evaluating the condition is other than a
// single boolean value, the evaluation will end and signal an error to the
// calling environment, consistent with singleton evaluation of collections
// behavior", and exists(criteria) is its shorthand. Singleton evaluation
// errs on more than one item; empty is not true, and a single item that is no
// Boolean is true, so (1 | 2).where('a') keeps both, as fhirpath.js and the
// HL7 validator answer. The validator raises the error in where(), exists()
// and all() alike, so Patient.name.exists(given) is an error on a name with
// two given names. fhirpath.js reads only the first item instead.
func criteriaSingleton(fn string, criteria types.Collection) error {
	if len(criteria) > 1 {
		return NewEvalError(ErrSingletonExpected,
			"%s expects its criteria to evaluate to a single item, got %d", fn, len(criteria))
	}
	return nil
}

// evaluateExists evaluates exists() with optional criteria.
func (e *Evaluator) evaluateExists(input types.Collection, criteria Node) interface{} {
	for i, item := range input {
		// Check for cancellation periodically
		if i%100 == 0 {
			if err := e.ctx.CheckCancellation(); err != nil {
				return err
			}
		}

		// Set $this to current item
		oldThis := e.ctx.this
		oldIndex := e.ctx.index
		endScope := e.ctx.enterIterationScope()
		e.ctx.this = types.Collection{item}
		e.ctx.index = i

		// Evaluate the criteria
		criteriaResult := criteria(e)

		// Restore context
		e.ctx.this = oldThis
		e.ctx.index = oldIndex
		endScope()

		if err, ok := criteriaResult.(error); ok {
			return err
		}

		// Check if criteria is true
		if col, ok := criteriaResult.(types.Collection); ok {
			if err := criteriaSingleton("exists", col); err != nil {
				return err
			}
			if val, isBool := col.SingletonBoolean(); isBool && val {
				return types.Collection{types.NewBoolean(true)}
			}
		}
	}

	return types.Collection{types.NewBoolean(false)}
}

// evaluateAll evaluates all() - returns true if all elements match criteria.
func (e *Evaluator) evaluateAll(input types.Collection, criteria Node) interface{} {
	if input.Empty() {
		return types.Collection{types.NewBoolean(true)}
	}

	for i, item := range input {
		// Check for cancellation periodically
		if i%100 == 0 {
			if err := e.ctx.CheckCancellation(); err != nil {
				return err
			}
		}

		// Set $this to current item
		oldThis := e.ctx.this
		oldIndex := e.ctx.index
		endScope := e.ctx.enterIterationScope()
		e.ctx.this = types.Collection{item}
		e.ctx.index = i

		// Evaluate the criteria
		criteriaResult := criteria(e)

		// Restore context
		e.ctx.this = oldThis
		e.ctx.index = oldIndex
		endScope()

		if err, ok := criteriaResult.(error); ok {
			return err
		}

		// Check if criteria is true
		if col, ok := criteriaResult.(types.Collection); ok {
			if err := criteriaSingleton("all", col); err != nil {
				return err
			}
			if val, isBool := col.SingletonBoolean(); !isBool || !val {
				return types.Collection{types.NewBoolean(false)}
			}
		}
	}

	return types.Collection{types.NewBoolean(true)}
}

// sortCriterion is one ordering key of sort(): the expression to evaluate for
// each element, and the direction it imposes.
type sortCriterion struct {
	expr       Node
	descending bool
}

// evaluateSort evaluates sort() — orders the input collection.
//
// Without arguments the elements are ordered by their own value. Each argument
// is an ordering key evaluated with $this bound to the element, and a leading
// minus reverses that key: sort(-family, given) orders by family descending,
// then by given ascending. Note the minus is a direction marker, not arithmetic
// negation, which is why it also applies to strings and dates.
//
// Ordering is stable, so elements that compare equal keep their input order.
//
// As FHIRPath 3.0.0 defines it, a key is evaluated with singleton semantics,
// so a key of several items ends the evaluation with an error; an empty key is
// lower than any value, first ascending and last descending; and keys compare
// as < compares them. A pair that does not compare ends the evaluation too:
// one < refuses, such as 1 and 'a', and one whose order is unknown, such as
// quantities whose units do not convert or temporals that cannot be placed,
// for which < answers empty. "Values that would result in comparison errors
// must be filtered" before sorting. A later key is compared only between items
// the earlier keys tie, as "subsequent selectors are only evaluated for items
// where the previous keySelector comparison resulted in equality."
func (e *Evaluator) evaluateSort(input types.Collection, criteria []sortCriterion) interface{} {
	if len(input) < 2 {
		return input
	}

	// Evaluate every key once per element rather than on each comparison
	keys := make([][]types.Collection, len(input))
	for i, item := range input {
		if len(criteria) == 0 {
			// The element itself is the key
			keys[i] = []types.Collection{{item}}
			continue
		}

		itemKeys := make([]types.Collection, len(criteria))
		for j, criterion := range criteria {
			result := e.evaluateWithThis(item, i, criterion.expr)
			if err, ok := result.(error); ok {
				return err
			}
			col, _ := result.(types.Collection)
			itemKeys[j] = col
		}
		keys[i] = itemKeys
	}

	// A key of several items, which has no place in an order, fails the sort
	// whatever pairs the ordering compares. A single item is not ordered at
	// all, above.
	if err := checkSortKeys(keys); err != nil {
		return err
	}
	quantityKeys(keys)

	order := make([]int, len(input))
	for i := range order {
		order[i] = i
	}

	// The ordering compares some pairs only, and a pair that does not compare
	// fails it. Where the keys of each criterion compare transitively — strings
	// and numbers, or temporals of one precision and one kind of offset, or
	// quantities of one unit — two that do not compare cannot be ordered
	// through others, and the ordering meets such a pair whatever order the
	// input came in. Mixed temporals and quantities do not always — an offset
	// against none, a calendar duration against days — so there every pair is
	// compared after, and the sort fails or not whatever order the input came
	// in.
	var refused error
	sort.SliceStable(order, func(a, b int) bool {
		cmp, err := compareSortKeys(keys[order[a]], keys[order[b]], criteria)
		if err != nil && refused == nil {
			refused = err
		}
		return cmp < 0
	})
	if refused != nil {
		return refused
	}
	if !orderedTransitively(keys) {
		for i := range keys {
			for j := i + 1; j < len(keys); j++ {
				if _, err := compareSortKeys(keys[i], keys[j], criteria); err != nil {
					return err
				}
			}
		}
	}

	result := make(types.Collection, len(input))
	for i, idx := range order {
		result[i] = input[idx]
	}
	return result
}

// unwrapSortDirection strips a leading minus from an ordering key, reporting
// that the key sorts descending.
func unwrapSortDirection(expr grammar.IExpressionContext) (grammar.IExpressionContext, bool) {
	polarity, ok := expr.(*grammar.PolarityExpressionContext)
	if !ok {
		return expr, false
	}
	if node, ok := polarity.GetChild(0).(antlr.TerminalNode); ok && node.GetText() == "-" {
		return polarity.Expression(), true
	}
	return expr, false
}

// evaluateWithThis evaluates an expression with $this bound to a single element.
func (e *Evaluator) evaluateWithThis(item types.Value, index int, expr Node) interface{} {
	oldThis, oldIndex := e.ctx.this, e.ctx.index
	e.ctx.this = types.Collection{item}
	e.ctx.index = index

	result := expr(e)

	e.ctx.this, e.ctx.index = oldThis, oldIndex
	return result
}

// checkSortKeys refuses keys no order can hold, whichever pairs are compared:
// a key of several items.
func checkSortKeys(keys [][]types.Collection) error {
	for _, itemKeys := range keys {
		for _, key := range itemKeys {
			if len(key) > 1 {
				return NewEvalError(ErrSingletonExpected,
					"sort() key evaluated to %d items, expected a single value", len(key))
			}
		}
	}
	return nil
}

// quantityKeys reads each key that is a FHIR Quantity as the System.Quantity it
// compares as, once, rather than on every comparison it meets. A key that is
// no quantity stays as it is.
func quantityKeys(keys [][]types.Collection) {
	for _, itemKeys := range keys {
		for i, key := range itemKeys {
			if len(key) != 1 {
				continue
			}
			if _, isObject := key[0].(*types.ObjectValue); !isObject {
				continue
			}
			q, ok, err := AsQuantity(key[0])
			switch {
			case err == nil && ok:
				itemKeys[i] = types.Collection{q}
			case errors.Is(err, types.ErrDecimalRange):
				// A quantity whose value overflows is empty, as an overflow is
				itemKeys[i] = types.Collection{}
			}
		}
	}
}

// orderedTransitively reports keys whose comparisons are transitive within
// each criterion: strings and numbers, which compare by class, or values of one
// order — temporals of one type, precision and kind of offset, or quantities
// of one unit. Empty keys compare with nothing.
func orderedTransitively(keys [][]types.Collection) bool {
	for criterion := range keys[0] {
		var first *sortOrder
		for _, itemKeys := range keys {
			key := itemKeys[criterion]
			if key.Empty() {
				continue
			}
			order, ok := sortOrderOf(key[0])
			if !ok {
				return false
			}
			if first == nil {
				first = &order
			} else if order != *first {
				return false
			}
		}
	}
	return true
}

// sortOrder names the order a key value is compared in: values that share one
// compare transitively where they compare at all. Seconds and milliseconds are
// one precision, as comparisons treat them.
type sortOrder struct {
	kind      string
	precision int
	offset    bool
	unit      string
}

// sortOrderOf returns the order a key value is compared in, and false for a
// value of no such order.
func sortOrderOf(v types.Value) (sortOrder, bool) {
	switch value := v.(type) {
	case types.String, types.Integer, types.Decimal:
		return sortOrder{kind: "string or number"}, true
	case types.Date:
		return sortOrder{kind: "Date", precision: int(value.Precision())}, true
	case types.Time:
		precision := value.Precision()
		if precision == types.MillisPrecision {
			precision = types.SecondPrecision
		}
		return sortOrder{kind: "Time", precision: int(precision)}, true
	case types.DateTime:
		precision := value.Precision()
		if precision == types.DTMillisPrecision {
			precision = types.DTSecondPrecision
		}
		_, offset := value.EffectiveOffset()
		return sortOrder{kind: "DateTime", precision: int(precision), offset: offset}, true
	case types.Quantity:
		return sortOrder{kind: "Quantity", unit: value.Unit()}, true
	}
	return sortOrder{}, false
}

// compareSortKeys orders two elements by their keys, applying each criterion in
// turn until one of them decides. A pair that does not compare fails.
func compareSortKeys(left, right []types.Collection, criteria []sortCriterion) (int, error) {
	for i := range left {
		cmp, err := compareKeyValues(left[i], right[i])
		if err != nil {
			return 0, err
		}
		if cmp == 0 {
			continue
		}
		if i < len(criteria) && criteria[i].descending {
			return -cmp, nil
		}
		return cmp, nil
	}
	return 0, nil
}

// compareKeyValues compares two ordering keys of at most one item. An empty
// key is lower than any value: "An empty value is considered lower than all
// other values, meaning they will appear before others when sorted ascending."
// A pair that does not compare, whether < refuses it or answers empty, is an
// error.
func compareKeyValues(left, right types.Collection) (int, error) {
	switch {
	case left.Empty() && right.Empty():
		return 0, nil
	case left.Empty():
		return -1, nil
	case right.Empty():
		return 1, nil
	}

	return Compare(left[0], right[0])
}

// evaluateSelect evaluates select() - projects each element.
func (e *Evaluator) evaluateSelect(input types.Collection, projection Node) interface{} {
	result := types.Collection{}

	// Check collection size limit
	if err := e.ctx.CheckCollectionSize(input); err != nil {
		return err
	}

	for i, item := range input {
		// Check for cancellation periodically
		if i%100 == 0 {
			if err := e.ctx.CheckCancellation(); err != nil {
				return err
			}
		}

		// Set $this to current item
		oldThis := e.ctx.this
		oldIndex := e.ctx.index
		endScope := e.ctx.enterIterationScope()
		e.ctx.this = types.Collection{item}
		e.ctx.index = i

		// Evaluate the projection
		projResult := projection(e)

		// Restore context
		e.ctx.this = oldThis
		e.ctx.index = oldIndex
		endScope()

		if err, ok := projResult.(error); ok {
			return err
		}

		// Add projection result to output
		if col, ok := projResult.(types.Collection); ok {
			result = append(result, col...)

			// Check if result is getting too large
			if err := e.ctx.CheckCollectionSize(result); err != nil {
				return err
			}
		}
	}

	return result
}

// evaluateAggregate evaluates aggregate(aggregator [, init]).
// Iterates over the collection, maintaining $total across iterations.
// Per FHIRPath spec §5.4.1: $this is the current element, $index is the 0-based index,
// and $total accumulates the result starting from init (or empty if not provided).
func (e *Evaluator) evaluateAggregate(input types.Collection, aggregator, init Node) interface{} {
	// The init value is evaluated as any argument is, "on the outer context"
	// (3.0.0), not on the items aggregated: in a select(), its $this is the
	// item select() is at
	var total types.Collection
	if init != nil {
		restore := e.ctx.this
		if e.ctx.outer != nil {
			e.ctx.this = e.ctx.outer
		}
		initResult := e.inScope(init)
		e.ctx.this = restore
		if err, ok := initResult.(error); ok {
			return err
		}
		if col, ok := initResult.(types.Collection); ok {
			total = col
		}
	}
	if total == nil {
		total = types.Collection{}
	}

	// Save and restore context
	oldThis := e.ctx.this
	oldIndex := e.ctx.index
	oldTotal := e.ctx.total
	defer func() {
		e.ctx.this = oldThis
		e.ctx.index = oldIndex
		e.ctx.total = oldTotal
	}()

	for i, item := range input {
		// $total can grow with every item, $total.combine($total) doubling it,
		// so the time and the size it reaches are checked each time
		if err := e.ctx.CheckCancellation(); err != nil {
			return err
		}
		if err := e.ctx.CheckCollectionSize(total); err != nil {
			return err
		}

		// Set $this, $index, and $total for each iteration
		endScope := e.ctx.enterIterationScope()
		e.ctx.this = types.Collection{item}
		e.ctx.index = i
		// $total is "the result of the aggregator expression", every item of
		// it, not its first
		e.ctx.total = total

		// Evaluate the aggregator expression
		result := aggregator(e)
		endScope()
		if err, ok := result.(error); ok {
			return err
		}

		// Update $total with the result
		if col, ok := result.(types.Collection); ok {
			total = col
		}
	}

	if err := e.ctx.CheckCollectionSize(total); err != nil {
		return err
	}
	return total
}

// evaluateIsFunction evaluates is() function - checks if input is of specified type.
// This handles is(Type) where Type is an identifier like Composition, Patient, etc.
func (e *Evaluator) evaluateIsFunction(input types.Collection, typeName string) interface{} {
	// Empty input returns empty
	if input.Empty() {
		return types.Collection{}
	}

	// is() requires singleton input
	if len(input) != 1 {
		return SingletonError(len(input))
	}

	if typeName == "" {
		return InvalidArgumentsError("is", 1, 0)
	}
	if err := e.checkTypeSpecifier("is", typeName); err != nil {
		return err
	}

	// Get actual type - Type() already returns resourceType for ObjectValue
	matches := ValueTypeMatches(input[0], typeName, e.ctx.model)
	return types.Collection{types.NewBoolean(matches)}
}

// evaluateAsFunction evaluates as() function - casts input to specified type.
// Returns elements that match the type, empty otherwise.
// Per FHIRPath spec and HL7 validator behavior, as() works on collections
// by filtering/projecting elements that match the target type.
func (e *Evaluator) evaluateAsFunction(input types.Collection, typeName string) interface{} {
	// Empty input returns empty
	if input.Empty() {
		return types.Collection{}
	}

	if typeName == "" {
		return InvalidArgumentsError("as", 1, 0)
	}
	if err := e.checkTypeSpecifier("as", typeName); err != nil {
		return err
	}

	if err := e.checkAsSingleton(input); err != nil {
		return err
	}
	return e.castCollection(input, typeName)
}

// checkAsSingleton enforces the rule that as() takes a single item, which
// applies from R5 on.
//
// Before R5 it filters instead, and that is not a lenient reading: FHIR's own
// dom-3 invariant is written as %resource.descendants().as(canonical), which
// raises an error under the rule. The reference validator resolves it the same
// way, disabling the rule below R5.
func (e *Evaluator) checkAsSingleton(input types.Collection) error {
	return e.ctx.CheckAsSingleton(input)
}

// CheckAsSingleton applies the R5 rule that as() takes a single item, before
// the input is filtered. Exported so that the function registry answers as the
// evaluator does; safe on a nil context, where no rule applies.
func (c *Context) CheckAsSingleton(input types.Collection) error {
	if len(input) > 1 && c.enforcesR5Rules() {
		return SingletonError(len(input))
	}
	return nil
}

// castCollection keeps the items of a collection that are of the given type.
//
// A FHIR primitive asked for as a System type is that type exactly when is()
// says so: with a model Patient.name.given.is(System.string) is false, so
// given.as(System.String) is empty, as fhirpath.js and the HL7 validator both
// answer. ofType() "does not have such restrictions", and keeps it.
func (e *Evaluator) castCollection(input types.Collection, typeName string) types.Collection {
	result := types.Collection{}
	for _, item := range input {
		if castItemMatches(item, typeName, e.ctx.model) {
			result = append(result, item)
		}
	}
	return result
}

// castItemMatches decide un ítem para as(), en sus dos formas. Es la única regla
// que comparten el evaluador y el registro de funciones.
func castItemMatches(item types.Value, typeName string, model Model) bool {
	actualType := item.Type()
	if obj, ok := item.(*types.ObjectValue); ok {
		actualType = obj.Type()
	}
	if fhirPrimitiveAsSystemType(item, typeName) {
		return ValueTypeMatches(item, typeName, model)
	}
	// D1 (plan 036): sin pasar por castMatches, que ofType() también usa, para
	// que la respuesta de ofType() a un nombre System no cambie.
	if fhirItemAsSystemType(item, typeName) {
		return false
	}
	return castMatches(item, actualType, typeName, model)
}

// CastMatches informa si as(typeName) conserva el ítem. Se exporta para que el
// registro de funciones responda como el evaluador.
func (c *Context) CastMatches(item types.Value, typeName string) bool {
	var model Model
	if c != nil {
		model = c.model
	}
	return castItemMatches(item, typeName, model)
}

// fhirItemAsSystemType informa un ítem complejo leído del recurso — un Quantity
// FHIR, un Age, un Duration — pedido con un nombre escrito en el namespace
// System. La página de FHIR mapea FHIR.Quantity a System.Quantity, pero las dos
// referencias responden false con el operador, y fhirpath.js en todas las
// formas: un ítem del namespace FHIR no es de ningún tipo System (plan 036, D1).
// System.Any es todo ítem y queda fuera.
func fhirItemAsSystemType(item types.Value, typeName string) bool {
	if _, object := item.(*types.ObjectValue); !object || isAnyType(typeName) {
		return false
	}
	return strings.HasPrefix(typeName, "System.")
}

// systemQuantityAsFHIRType informa una cantidad System — un literal, un valor
// calculado, toQuantity() — pedida con un nombre escrito en el namespace FHIR.
// Como 'abc', que no es un FHIR.string, no es un FHIR.Quantity (plan 036, D2).
func systemQuantityAsFHIRType(item types.Value, typeName string) bool {
	if _, quantity := item.(types.Quantity); !quantity {
		return false
	}
	return unqualifyFHIR(typeName) != typeName
}

// fhirPrimitiveAsSystemType reports a FHIR primitive asked for as a System
// type, System.String or String, which as() answers as is() does.
func fhirPrimitiveAsSystemType(item types.Value, typeName string) bool {
	if !types.IsFHIRPrimitive(item) {
		return false
	}
	if _, primitive := types.SystemValue(item); !primitive {
		return false
	}
	// Anything written in the System namespace is asked as is() asks it, even
	// a name that is no System type (System.code): is() says false, so as()
	// says empty rather than matching the FHIR type by its bare name.
	if strings.HasPrefix(typeName, "System.") {
		return true
	}
	_, system := systemTypeSpecifier(typeName)
	return system
}

// isTypeArg checks if the given argument index is marked as a type specifier argument.
func isTypeArg(typeArgs []int, index int) bool {
	for _, ta := range typeArgs {
		if ta == index {
			return true
		}
	}
	return false
}

// evaluateOfType evaluates ofType() function - filters collection by type.
// Unlike is()/as() which require singleton, ofType() works on collections.
func (e *Evaluator) evaluateOfType(input types.Collection, typeName string) interface{} {
	// Empty input returns empty
	if input.Empty() {
		return types.Collection{}
	}

	if typeName == "" {
		return InvalidArgumentsError("ofType", 1, 0)
	}
	if err := e.checkTypeSpecifier("ofType", typeName); err != nil {
		return err
	}

	result := types.Collection{}
	for _, item := range input {
		if e.ctx.OfTypeMatches(item, typeName) {
			result = append(result, item)
		}
	}

	return result
}

// OfTypeMatches reports whether ofType(typeName) keeps the item. Exported so
// that the function registry answers as the evaluator does.
func (c *Context) OfTypeMatches(item types.Value, typeName string) bool {
	var model Model
	if c != nil {
		model = c.model
	}
	return ofTypeMatches(item, typeName, model)
}

// ofTypeMatches decide un ítem para ofType().
//
// Pedido un tipo System que no sea Any, un primitivo FHIR se conserva solo si
// el tipo que el motor le da es ese tipo System: el que lee is(), con el nombre
// System canonizado antes (017 D4d). No se aplica conversión: un filtro de tipo
// no exige un tipo System, así que los primitivos FHIR siguen siendo valores
// FHIR, como dice el build R6 de la página de FHIR (FHIR-53948, commit f9c7a1c:
// ofType(System.String) over given names is {}, "as these are not
// System.String values"). Plan 038, que revierte la tabla del plan 017. Un
// primitivo que el modelo tipa como System (Element.id, el Resource.id de R4) o
// que ningún modelo tipó se responde por ese tipo, igual que is(). Un ítem FHIR
// complejo pedido con un nombre System no se conserva (plan 037). Toda otra
// pregunta, y todo otro ítem, se responde como castMatches.
func ofTypeMatches(item types.Value, typeName string, model Model) bool {
	// Un primitivo FHIR nunca es un System.<nombre que no es tipo System>: el
	// espacio FHIR es FHIR, así que System.code no nombra nada que pueda ser.
	if _, system := systemTypeSpecifier(typeName); !system &&
		strings.HasPrefix(typeName, "System.") && types.IsFHIRPrimitive(item) {
		return false
	}
	if system, ok := systemTypeSpecifier(typeName); ok && system != types.TypeNameAny {
		// Un primitivo escrito solo con su elemento no tiene valor que
		// comparar, aunque un objeto tipado a mano lleve un nombre System como
		// tipo (NewObjectValueWithType(..., "String")): no coincide.
		if types.IsValueless(item) {
			return false
		}
		if types.IsFHIRPrimitive(item) {
			return item.Type() == system
		}
	}
	// Plan 037 (FP-35): un ítem complejo leído del recurso — un Quantity FHIR, un
	// Age — no es un valor de ningún tipo System. ofType() no pide un tipo System,
	// así que no hay conversión que aplicar: ofType(System.Quantity) lo suelta,
	// como lo lee el build R6 de la página de FHIR. System.Any queda fuera.
	if fhirItemAsSystemType(item, typeName) {
		return false
	}
	actualType := item.Type()
	if obj, ok := item.(*types.ObjectValue); ok {
		actualType = obj.Type()
	}
	return castMatches(item, actualType, typeName, model)
}

// systemTypeSpellings are the System types a type specifier can name, as
// FHIRPath spells them.
var systemTypeSpellings = []string{
	types.TypeNameBoolean, types.TypeNameString, types.TypeNameInteger, types.TypeNameLong,
	types.TypeNameDecimal, types.TypeNameDate, types.TypeNameDateTime, types.TypeNameTime,
	types.TypeNameQuantity, types.TypeNameAny,
}

// systemTypeSpecifier resolves a type specifier to the System type it names:
// System.X, whose namespace is spelled exactly and whose name ignores case —
// FHIR's own example writes System.string — or an unqualified name as FHIRPath
// capitalizes its types. system.String and SYSTEM.String name no System type.
// Unqualified Long and Any are not resolved here: Long names no type of a
// model, and Any is answered by isAnyType.
func systemTypeSpecifier(typeName string) (string, bool) {
	name, qualified := strings.CutPrefix(typeName, "System.")
	if !qualified {
		return typeName, types.IsSystemTypeName(typeName)
	}
	for _, system := range systemTypeSpellings {
		if strings.EqualFold(system, name) {
			return system, true
		}
	}
	return "", false
}

// The tables the FHIR FHIRPath page gives for the conversion of a FHIR
// primitive to a System type, "according to the following mapping" (R4 and R4B
// 2.9.1.2, R5 2.1.9.1.2), keyed by FHIR type. canonical, url and xhtml are in
// neither. The Quantity row, a complex type, is not a primitive's.
// TestConversionTable holds both to the pinned texts. Desde el plan 038 ningún
// operador de tipo las lee: son la correspondencia de la especificación para
// los releases fijados (R4, R4B, R5), no una regla de ofType().
var (
	r4Conversion = map[string]string{
		"boolean": types.TypeNameBoolean,
		"string":  types.TypeNameString, "uri": types.TypeNameString, "code": types.TypeNameString,
		"oid": types.TypeNameString, "id": types.TypeNameString, "uuid": types.TypeNameString,
		"sid": types.TypeNameString, "markdown": types.TypeNameString, "base64Binary": types.TypeNameString,
		"integer": types.TypeNameInteger, "unsignedInt": types.TypeNameInteger, "positiveInt": types.TypeNameInteger,
		"decimal": types.TypeNameDecimal,
		"date":    types.TypeNameDateTime, "dateTime": types.TypeNameDateTime, "instant": types.TypeNameDateTime,
		"time": types.TypeNameTime,
	}
	// R5 drops sid and maps integer64 to System.Long.
	r5Conversion = map[string]string{
		"boolean": types.TypeNameBoolean,
		"string":  types.TypeNameString, "uri": types.TypeNameString, "code": types.TypeNameString,
		"oid": types.TypeNameString, "id": types.TypeNameString, "uuid": types.TypeNameString,
		"markdown": types.TypeNameString, "base64Binary": types.TypeNameString,
		"integer": types.TypeNameInteger, "unsignedInt": types.TypeNameInteger, "positiveInt": types.TypeNameInteger,
		"integer64": types.TypeNameLong,
		"decimal":   types.TypeNameDecimal,
		"date":      types.TypeNameDateTime, "dateTime": types.TypeNameDateTime, "instant": types.TypeNameDateTime,
		"time": types.TypeNameTime,
	}
)

// primitiveConversion is the table of a version: R5's from R5 on, R4's, which
// R4B shares, before.
func primitiveConversion(r5 bool) map[string]string {
	if r5 {
		return r5Conversion
	}
	return r4Conversion
}

// PrimitiveConversion returns a copy of the table that maps a FHIR primitive
// type to the System type it converts to, without the namespace: "string" to
// "String", "date" to "DateTime". r5 true selects the R5 table (R5 and later),
// false the R4 one, which R4B shares. It exists for the conformance test that
// holds each table to the pinned texts of the specification, and is not meant
// for callers evaluating expressions. No type operator (is, as, ofType) reads
// it since plan 038; it is the mapping of the pinned releases, kept as data.
func PrimitiveConversion(r5 bool) map[string]string {
	return maps.Clone(primitiveConversion(r5))
}

// evaluateRepeat applies a projection transitively: the projection runs over the
// input, its results are collected, and the projection then runs over those
// results, until a round produces nothing to carry forward.
//
// dedupe distinguishes the two functions the specification defines over this
// machinery. repeat() adds an item only when the output does not already hold an
// equal one — "as long as the projection yields new items (as determined by the
// equals (=) operator)" — which is also what terminates it on cyclic data.
// repeatAll() keeps duplicates, so only the absence of new results stops it;
// the configured collection limit bounds the damage when the data cycles.
func (e *Evaluator) evaluateRepeat(input types.Collection, projection Node, dedupe bool) interface{} {
	result := types.Collection{}
	// El índice guarda lo que el resultado, para saber sin recorrerlo si un
	// candidato ya está. repeatAll() no pregunta, y no lo construye.
	var seen *types.EqualityIndex
	if dedupe {
		seen = types.NewEqualityIndex(types.UnknownQueries)
	}
	current := input

	for round := 0; len(current) > 0; round++ {
		if err := e.ctx.CheckCancellation(); err != nil {
			return err
		}

		next := types.Collection{}
		for i, item := range current {
			oldThis := e.ctx.this
			oldIndex := e.ctx.index
			endScope := e.ctx.enterIterationScope()
			e.ctx.this = types.Collection{item}
			// $index is undefined while a function iterates over its own output,
			// so it keeps the position within the current round
			e.ctx.index = i

			projected := projection(e)

			e.ctx.this = oldThis
			e.ctx.index = oldIndex
			endScope()

			if err, ok := projected.(error); ok {
				return err
			}

			produced, ok := projected.(types.Collection)
			if !ok {
				continue
			}

			for _, candidate := range produced {
				if dedupe && !seen.AddIfAbsent(candidate) {
					continue
				}
				result = append(result, candidate)
				next = append(next, candidate)
			}
		}

		if err := e.ctx.CheckCollectionSize(result); err != nil {
			return err
		}

		current = next
	}

	return result
}

// evaluateDefineVariable binds a name for the remainder of the expression and
// passes its input through unchanged.
//
// Signature: defineVariable(name [, projection]). The value is the projection
// when given, otherwise the input collection itself. Either way the output is
// the input, so the function is transparent to the chain it sits in — it is the
// one function that exists for its effect on the context rather than its result.
func (e *Evaluator) evaluateDefineVariable(input types.Collection, args []Node) interface{} {
	// Each argument gets its own scope, as it would through the ordinary call
	// path: the name and the value may each define variables of their own, and
	// two of them may use the same name without colliding.
	nameResult := e.inScope(args[0])
	if err, ok := nameResult.(error); ok {
		return err
	}

	nameCol, ok := nameResult.(types.Collection)
	if !ok || len(nameCol) != 1 {
		return NewEvalError(ErrInvalidArguments, "defineVariable() requires a single string name")
	}
	name, ok := nameCol[0].(types.String)
	if !ok {
		return NewEvalError(ErrInvalidArguments, "defineVariable() requires a string name, got %s", nameCol[0].Type())
	}

	value := input
	if len(args) > 1 {
		projection := e.inScope(args[1])
		if err, ok := projection.(error); ok {
			return err
		}
		if col, ok := projection.(types.Collection); ok {
			value = col
		} else {
			value = types.Collection{}
		}
	}

	if err := e.ctx.DefineVariable(name.Value(), value); err != nil {
		return err
	}

	return input
}

// evaluateCoalesce returns the first argument that evaluates to a non-empty
// collection, leaving the remaining arguments unevaluated.
//
// FHIRPath 3.0.0 requires this short-circuit explicitly: "arguments after the
// first non-empty argument are not evaluated", on the same grounds as iif.
func (e *Evaluator) evaluateCoalesce(args []Node) interface{} {
	for _, arg := range args {
		result := e.inScope(arg)
		if err, ok := result.(error); ok {
			return err
		}
		if coll, ok := result.(types.Collection); ok && !coll.Empty() {
			return coll
		}
	}

	return types.Collection{}
}

// evaluateIif evaluates the iif() function with lazy evaluation.
// Only the matching branch is evaluated, preventing errors from the other branch.
// Signature: iif(criterion, true-result [, otherwise-result])
func (e *Evaluator) evaluateIif(input types.Collection, args []Node) interface{} {
	if len(args) < 2 {
		return InvalidArgumentsError("iif", 2, len(args))
	}

	// "Unlike most other functions it can be called with no context ... or with
	// a single item context. If the input collection contains multiple items,
	// the evaluation of the expression will end and signal an error."
	if len(input) > 1 {
		return NewEvalError(ErrSingletonExpected,
			"iif() takes a single item as its context, got %d", len(input))
	}

	// Evaluate the criterion (first argument)
	criterionResult := e.inScope(args[0])
	if err, ok := criterionResult.(error); ok {
		return err
	}

	criterion := false
	if coll, ok := criterionResult.(types.Collection); ok {
		var err error
		if criterion, err = CriterionBoolean("iif()", coll); err != nil {
			return err
		}
	}

	// Lazily evaluate only the matching branch
	if criterion {
		// Evaluate and return true-result (second argument)
		result := e.inScope(args[1])
		if err, ok := result.(error); ok {
			return err
		}
		if coll, ok := result.(types.Collection); ok {
			return coll
		}
		return types.Collection{}
	}

	// Evaluate and return otherwise-result (third argument) if provided
	if len(args) > 2 {
		result := e.inScope(args[2])
		if err, ok := result.(error); ok {
			return err
		}
		if coll, ok := result.(types.Collection); ok {
			return coll
		}
	}

	return types.Collection{}
}

// VisitThisInvocation visits $this.
func (e *Evaluator) VisitThisInvocation(ctx *grammar.ThisInvocationContext) interface{} {
	return e.ctx.This()
}

// VisitIndexInvocation visits $index.
func (e *Evaluator) VisitIndexInvocation(ctx *grammar.IndexInvocationContext) interface{} {
	return types.Collection{types.NewInteger(int64(e.ctx.index))}
}

// VisitTotalInvocation visits $total.
func (e *Evaluator) VisitTotalInvocation(ctx *grammar.TotalInvocationContext) interface{} {
	if e.ctx.total != nil {
		return e.ctx.total
	}
	return types.Collection{}
}

// Expression visitors

// VisitInvocationExpression visits expr.invocation.
func (e *Evaluator) VisitInvocationExpression(ctx *grammar.InvocationExpressionContext) interface{} {
	// Evaluate the base expression
	base := e.Visit(ctx.Expression())
	if err, ok := base.(error); ok {
		return err
	}
	baseCol := base.(types.Collection)

	// Save current this and path, set new this
	oldThis := e.ctx.this
	oldOuter := e.ctx.outer

	// A function's input is what precedes the dot, but its arguments are not
	// navigated from there: in name.given.combine(name.family), family belongs
	// to name, not to given. The specification's own conformance suite fixes
	// this — it gives combine(name.family) and combine($this.name.family) the
	// same expected result — so the scope in force before the dot is kept for
	// the arguments to be evaluated in.
	e.ctx.outer = oldThis
	e.ctx.this = baseCol
	defer func() {
		e.ctx.this = oldThis
		e.ctx.outer = oldOuter
	}()

	// Evaluate the invocation
	return e.Visit(ctx.Invocation())
}

// VisitIndexerExpression visits expr[index].
func (e *Evaluator) VisitIndexerExpression(ctx *grammar.IndexerExpressionContext) interface{} {
	base := e.Visit(ctx.Expression(0))
	if err, ok := base.(error); ok {
		return err
	}
	baseCol := base.(types.Collection)

	index := e.Visit(ctx.Expression(1))
	if err, ok := index.(error); ok {
		return err
	}
	indexCol := index.(types.Collection)

	return applyIndex(baseCol, indexCol)
}

// applyIndex applies expr[index].
func applyIndex(baseCol, indexCol types.Collection) interface{} {
	if indexCol.Empty() {
		return types.Collection{}
	}

	// Get index as integer
	idx, ok := indexCol[0].(types.Integer)
	if !ok {
		return TypeError("Integer", indexCol[0].Type(), "indexer")
	}

	i := int(idx.Value())
	if i < 0 || i >= len(baseCol) {
		return types.Collection{}
	}

	return types.Collection{baseCol[i]}
}

// VisitPolarityExpression visits +expr or -expr.
func (e *Evaluator) VisitPolarityExpression(ctx *grammar.PolarityExpressionContext) interface{} {
	result := e.Visit(ctx.Expression())
	if err, ok := result.(error); ok {
		return err
	}
	col := result.(types.Collection)

	return applyPolarity(col, ctx.GetChild(0).(antlr.TerminalNode).GetText() == "-")
}

// applyPolarity applies a leading + or -.
func applyPolarity(col types.Collection, negate bool) interface{} {
	if noAmount(col) {
		return types.Collection{}
	}
	if len(col) != 1 {
		return SingletonError(len(col))
	}

	if negate {
		negated, err := Negate(col[0])
		if isOverflow(err) {
			// "Operations that cause arithmetic overflow or underflow will
			// result in empty": -(-9223372036854775807 - 1)
			return types.Collection{}
		}
		if err != nil {
			return err
		}
		return types.Collection{negated}
	}

	// A leading + takes what - takes, a number or a quantity, and leaves it
	// as it is: +'a' is an error, as -'a' is
	if _, err := Negate(col[0]); err != nil && !isOverflow(err) {
		return NewEvalError(ErrType, "cannot apply unary + to %s", col[0].Type())
	}
	return col
}

// VisitMultiplicativeExpression visits expr * expr, expr / expr, etc.
func (e *Evaluator) VisitMultiplicativeExpression(ctx *grammar.MultiplicativeExpressionContext) interface{} {
	left := e.Visit(ctx.Expression(0))
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)

	right := e.Visit(ctx.Expression(1))
	if err, ok := right.(error); ok {
		return err
	}
	rightCol := right.(types.Collection)

	return applyMultiplicative(leftCol, rightCol, ctx.GetChild(1).(antlr.TerminalNode).GetText())
}

// applyMultiplicative applies *, /, div and mod.
func applyMultiplicative(leftCol, rightCol types.Collection, op string) interface{} {
	// Empty propagation, a primitive with no value being empty
	if noAmount(leftCol) || noAmount(rightCol) {
		return types.Collection{}
	}

	// Singleton check
	if len(leftCol) != 1 || len(rightCol) != 1 {
		return OperandSingletonError(op, len(leftCol), len(rightCol))
	}

	var result types.Value
	var err error

	switch op {
	case "*":
		result, err = Multiply(leftCol[0], rightCol[0])
	case "/":
		result, err = Divide(leftCol[0], rightCol[0])
	case "div":
		result, err = IntegerDivide(leftCol[0], rightCol[0])
	case "mod":
		result, err = Modulo(leftCol[0], rightCol[0])
	}

	if err != nil {
		// A zero divisor is not an error: "12 / 0 // empty ({ })", and the same
		// for div and mod. Quantities whose units do not combine under * and /,
		// a calendar duration or a special unit among them, are empty too, as
		// under + and -
		if errors.Is(err, ErrDivideByZero) || errors.Is(err, types.ErrIncompatibleUnits) || isOverflow(err) {
			return types.Collection{}
		}
		return err
	}
	return arithmeticResult(result)
}

// arithmeticResult wraps the result of an arithmetic operator, empty where it
// overflows the decimals this engine holds: "Operations that cause arithmetic
// overflow or underflow will result in empty".
func arithmeticResult(result types.Value) types.Collection {
	result, ok := types.WithinRange(result)
	if !ok {
		return types.Collection{}
	}
	return types.Collection{result}
}

// VisitAdditiveExpression visits expr + expr, expr - expr, expr & expr.
func (e *Evaluator) VisitAdditiveExpression(ctx *grammar.AdditiveExpressionContext) interface{} {
	left := e.Visit(ctx.Expression(0))
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)

	right := e.Visit(ctx.Expression(1))
	if err, ok := right.(error); ok {
		return err
	}
	rightCol := right.(types.Collection)

	return applyAdditive(leftCol, rightCol, ctx.GetChild(1).(antlr.TerminalNode).GetText())
}

// applyAdditive applies +, - and &.
func applyAdditive(leftCol, rightCol types.Collection, op string) interface{} {
	// String concatenation with & handles empty as empty string
	if op == "&" {
		result, err := Concatenate(leftCol, rightCol)
		if err != nil {
			return err
		}
		return result
	}

	// Empty propagation for + and -, a primitive with no value being empty
	if noAmount(leftCol) || noAmount(rightCol) {
		return types.Collection{}
	}

	// Singleton check
	if len(leftCol) != 1 || len(rightCol) != 1 {
		return OperandSingletonError(op, len(leftCol), len(rightCol))
	}

	var result types.Value
	var err error

	switch op {
	case "+":
		result, err = Add(leftCol[0], rightCol[0])
	case "-":
		result, err = Subtract(leftCol[0], rightCol[0])
	}

	if err != nil {
		// Quantities with incommensurable units evaluate to empty, per spec
		if errors.Is(err, types.ErrIncompatibleUnits) || isOverflow(err) {
			return types.Collection{}
		}
		return err
	}
	return arithmeticResult(result)
}

// VisitUnionExpression visits expr | expr.
func (e *Evaluator) VisitUnionExpression(ctx *grammar.UnionExpressionContext) interface{} {
	// Each branch is its own scope. A variable defined in one is not in scope in
	// the other, and defining the same name in both is not a redefinition — the
	// two never coexist. Without this,
	//
	//	defineVariable('n1', name.first()).select(%n1.given) |
	//	defineVariable('n1', name.skip(1).first()).select(%n1.given)
	//
	// fails on the second branch as though n1 were already taken, and
	//
	//	defineVariable('n1', 'v1').active | defineVariable('n2', 'v2').select(%n1)
	//
	// reads n1 from a branch it does not belong to instead of failing.
	left := e.visitInScope(ctx.Expression(0))
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)

	right := e.visitInScope(ctx.Expression(1))
	if err, ok := right.(error); ok {
		return err
	}
	rightCol := right.(types.Collection)

	return Union(leftCol, rightCol)
}

// visitInScope evaluates an expression with its own variable scope, so that a
// name it defines does not outlive it or reach a sibling.
func (e *Evaluator) visitInScope(expr grammar.IExpressionContext) interface{} {
	endScope := e.ctx.enterIterationScope()
	defer endScope()
	return e.Visit(expr)
}

// VisitInequalityExpression visits comparison expressions.
func (e *Evaluator) VisitInequalityExpression(ctx *grammar.InequalityExpressionContext) interface{} {
	left := e.Visit(ctx.Expression(0))
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)

	right := e.Visit(ctx.Expression(1))
	if err, ok := right.(error); ok {
		return err
	}
	rightCol := right.(types.Collection)

	return applyInequality(leftCol, rightCol, ctx.GetChild(1).(antlr.TerminalNode).GetText())
}

// applyInequality applies <, <=, > and >=.
func applyInequality(leftCol, rightCol types.Collection, op string) interface{} {
	// Empty propagation, a primitive with no value being empty
	if noAmount(leftCol) || noAmount(rightCol) {
		return types.Collection{}
	}

	// Singleton check
	if len(leftCol) != 1 || len(rightCol) != 1 {
		return OperandSingletonError(op, len(leftCol), len(rightCol))
	}

	var result types.Collection
	var err error

	switch op {
	case "<":
		result, err = LessThan(leftCol[0], rightCol[0])
	case "<=":
		result, err = LessOrEqual(leftCol[0], rightCol[0])
	case ">":
		result, err = GreaterThan(leftCol[0], rightCol[0])
	case ">=":
		result, err = GreaterOrEqual(leftCol[0], rightCol[0])
	default:
		return types.Collection{}
	}

	if err != nil {
		return err
	}
	return result
}

// VisitEqualityExpression visits equality expressions.
func (e *Evaluator) VisitEqualityExpression(ctx *grammar.EqualityExpressionContext) interface{} {
	left := e.Visit(ctx.Expression(0))
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)

	right := e.Visit(ctx.Expression(1))
	if err, ok := right.(error); ok {
		return err
	}
	rightCol := right.(types.Collection)

	return applyEquality(e.ctx, leftCol, rightCol, ctx.GetChild(1).(antlr.TerminalNode).GetText())
}

// applyEquality applies =, !=, ~ and !~. The context is what ~ types objects
// by: see equivalentIn.
func applyEquality(c *Context, leftCol, rightCol types.Collection, op string) interface{} {
	var (
		result types.Collection
		err    error
	)
	switch op {
	case "=", "!=":
		result, err = equal(leftCol, rightCol)
	case "~", "!~":
		result = equivalentIn(c, leftCol, rightCol)
	default:
		return types.Collection{}
	}
	if err != nil {
		return err
	}
	if op == "!=" || op == "!~" {
		return negated(result)
	}
	return result
}

// VisitMembershipExpression visits 'in' and 'contains' expressions.
func (e *Evaluator) VisitMembershipExpression(ctx *grammar.MembershipExpressionContext) interface{} {
	left := e.Visit(ctx.Expression(0))
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)

	right := e.Visit(ctx.Expression(1))
	if err, ok := right.(error); ok {
		return err
	}
	rightCol := right.(types.Collection)

	return applyMembership(leftCol, rightCol, ctx.GetChild(1).(antlr.TerminalNode).GetText())
}

// applyMembership applies 'in' and 'contains'.
func applyMembership(leftCol, rightCol types.Collection, op string) interface{} {
	var (
		result types.Collection
		err    error
	)
	switch op {
	case "in":
		result, err = In(leftCol, rightCol)
	case "contains":
		result, err = Contains(leftCol, rightCol)
	default:
		return types.Collection{}
	}

	if err != nil {
		return err
	}
	return result
}

// VisitAndExpression visits expr and expr.
func (e *Evaluator) VisitAndExpression(ctx *grammar.AndExpressionContext) interface{} {
	left := e.Visit(ctx.Expression(0))
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)
	if result, decided := decidedByLeft(leftCol, "and"); decided {
		return result
	}

	right := e.Visit(ctx.Expression(1))
	if err, ok := right.(error); ok {
		return err
	}
	rightCol := right.(types.Collection)

	return applyAnd(leftCol, rightCol, "and")
}

// decidedByLeft returns the result of and, or or implies when its left operand
// alone decides it, so that the right one is not evaluated: true or X is true,
// false and X is false, and false implies X is true, whatever X is or raises.
//
// The specification allows it — implementations "may use short-circuit
// evaluation to reduce computation" (6.5) — and the HL7 validator does it
// (FHIRPathEngine.preOperate). FHIR's published invariants are written for it:
// tim-9 in R4 evaluates when in (...) on every timing with no offset, and
// eld-11 in R5 type.code.contains(':') on every element without a binding,
// each of which raises an error on some instances where the left operand has
// already decided. fhirpath.js evaluates both; that divergence is taken on
// purpose and recorded in CONFORMANCE.md.
//
// As in the HL7 validator, only a single Boolean decides a result. An empty left
// operand leaves the right one to three-valued logic, which needs it for
// {} or true, and so does one that is not a Boolean; xor needs both.
//
// A left operand of more than one item decides for every operator, xor
// included, as an error: the singleton rule refuses it whatever the right one
// holds, so evaluating the right one could only replace that error with one of
// its own, or spend time first. The HL7 validator does this for implies only,
// and reports the right operand's error first for and and or; CONFORMANCE.md
// records the difference.
func decidedByLeft(left types.Collection, op string) (interface{}, bool) {
	if len(left) > 1 {
		return LeftOperandSingletonError(op, len(left)), true
	}
	if len(left) != 1 {
		return nil, false
	}
	b, ok := left[0].(types.Boolean)
	if !ok {
		return nil, false
	}

	switch {
	case op == "or" && b.Bool():
		return types.Collection{types.NewBoolean(true)}, true
	case op == "and" && !b.Bool():
		return types.Collection{types.NewBoolean(false)}, true
	case op == "implies" && !b.Bool():
		return types.Collection{types.NewBoolean(true)}, true
	}
	return nil, false
}

// applyAnd applies 'and'.
func applyAnd(leftCol, rightCol types.Collection, op string) interface{} {
	if err := booleanOperandsSingleton(leftCol, rightCol, op); err != nil {
		return err
	}
	return And(leftCol, rightCol)
}

// booleanOperandsSingleton refuses a right operand of and, or, xor or implies
// that has more than one item. Three-valued logic answers an empty one, but the
// singleton rule leaves nothing to answer for several: "the evaluation will end
// and signal an error to the calling environment". The HL7 validator does the
// same (FHIRPathEngine.asBool). The left operand is not checked here:
// decidedByLeft has already refused one of several items.
func booleanOperandsSingleton(leftCol, rightCol types.Collection, op string) error {
	if len(rightCol) > 1 {
		return OperandSingletonError(op, len(leftCol), len(rightCol))
	}
	return nil
}

// VisitOrExpression visits expr or expr, expr xor expr.
func (e *Evaluator) VisitOrExpression(ctx *grammar.OrExpressionContext) interface{} {
	left := e.Visit(ctx.Expression(0))
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)

	op := ctx.GetChild(1).(antlr.TerminalNode).GetText()
	if result, decided := decidedByLeft(leftCol, op); decided {
		return result
	}

	right := e.Visit(ctx.Expression(1))
	if err, ok := right.(error); ok {
		return err
	}
	rightCol := right.(types.Collection)

	return applyOr(leftCol, rightCol, op)
}

// applyOr applies 'or' and 'xor'.
func applyOr(leftCol, rightCol types.Collection, op string) interface{} {
	if err := booleanOperandsSingleton(leftCol, rightCol, op); err != nil {
		return err
	}
	switch op {
	case "or":
		return Or(leftCol, rightCol)
	case "xor":
		return Xor(leftCol, rightCol)
	}

	return types.Collection{}
}

// VisitImpliesExpression visits expr implies expr.
func (e *Evaluator) VisitImpliesExpression(ctx *grammar.ImpliesExpressionContext) interface{} {
	left := e.Visit(ctx.Expression(0))
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)
	if result, decided := decidedByLeft(leftCol, "implies"); decided {
		return result
	}

	right := e.Visit(ctx.Expression(1))
	if err, ok := right.(error); ok {
		return err
	}
	rightCol := right.(types.Collection)

	return applyImplies(leftCol, rightCol, "implies")
}

// applyImplies applies 'implies'.
func applyImplies(leftCol, rightCol types.Collection, op string) interface{} {
	if err := booleanOperandsSingleton(leftCol, rightCol, op); err != nil {
		return err
	}
	return Implies(leftCol, rightCol)
}

// VisitTypeExpression visits 'is' and 'as' expressions.
func (e *Evaluator) VisitTypeExpression(ctx *grammar.TypeExpressionContext) interface{} {
	left := e.Visit(ctx.Expression())
	if err, ok := left.(error); ok {
		return err
	}
	leftCol := left.(types.Collection)

	return e.applyTypeOperator(leftCol,
		ctx.GetChild(1).(antlr.TerminalNode).GetText(), QualifiedName(ctx.TypeSpecifier()))
}

// applyTypeOperator applies the 'is' and 'as' operators.
func (e *Evaluator) applyTypeOperator(leftCol types.Collection, op, typeName string) interface{} {
	if leftCol.Empty() {
		return types.Collection{}
	}

	// The operators take a type specifier as is() and as() do, the same name
	// resolving to a type, checked in the same order
	switch op {
	case "is":
		// is requires singleton input — returns a boolean
		if len(leftCol) != 1 {
			return SingletonError(len(leftCol))
		}
		if err := e.checkTypeSpecifier(op, typeName); err != nil {
			return err
		}
		return types.Collection{types.NewBoolean(ValueTypeMatches(leftCol[0], typeName, e.ctx.model))}
	case "as":
		if err := e.checkTypeSpecifier(op, typeName); err != nil {
			return err
		}
		if err := e.checkAsSingleton(leftCol); err != nil {
			return err
		}
		return e.castCollection(leftCol, typeName)
	}

	return types.Collection{}
}

// The FHIR types this package tests against by name, rather than through the
// model. Resource and DomainResource sit at the root of the resource hierarchy,
// and the other three are the resources that skip DomainResource.
const (
	typeResource       = "Resource"
	typeDomainResource = "DomainResource"
	typeBundle         = "Bundle"
	typeBinary         = "Binary"
	typeParameters     = "Parameters"
)

// nonDomainResources contains FHIR resources that inherit directly from Resource,
// not from DomainResource. All other resources inherit from DomainResource.
var nonDomainResources = map[string]bool{
	typeBundle:     true,
	typeBinary:     true,
	typeParameters: true,
}

// fhirPathSpecMap contains FHIRPath spec-stable primitive type mappings.
// These are defined by the FHIRPath specification and are stable across FHIR versions.
// Keys are lowercase FHIR type names, values are PascalCase FHIRPath type names.
var fhirPathSpecMap = map[string]string{
	"boolean":      types.TypeNameBoolean,
	"string":       types.TypeNameString,
	"integer":      types.TypeNameInteger,
	"decimal":      types.TypeNameDecimal,
	"date":         types.TypeNameDate,
	"datetime":     types.TypeNameDateTime,
	"time":         types.TypeNameTime,
	"instant":      types.TypeNameDateTime,
	"uri":          types.TypeNameString,
	"url":          types.TypeNameString,
	"canonical":    types.TypeNameString,
	"base64binary": types.TypeNameString,
	"code":         types.TypeNameString,
	"id":           types.TypeNameString,
	"markdown":     types.TypeNameString,
	"oid":          types.TypeNameString,
	"uuid":         types.TypeNameString,
	"positiveint":  types.TypeNameInteger,
	"unsignedint":  types.TypeNameInteger,
	"integer64":    types.TypeNameInteger,
	"quantity":     types.TypeNameQuantity,
	"money":        types.TypeNameQuantity,
}

// fhirVersionSpecificMap contains FHIR version-specific profiled type mappings.
// These types are profiled Quantity subtypes that may vary across FHIR versions.
// When a Model is available, these mappings are skipped in favor of model.IsSubtype().
var fhirVersionSpecificMap = map[string]string{
	"simplequantity": types.TypeNameQuantity,
	"age":            types.TypeNameQuantity,
	"count":          types.TypeNameQuantity,
	"distance":       types.TypeNameQuantity,
	"duration":       types.TypeNameQuantity,
}

// IsDomainResource returns true if the given resource type inherits from DomainResource.
// Bundle, Binary, and Parameters inherit directly from Resource, not DomainResource.
func IsDomainResource(resourceType string) bool {
	return !nonDomainResources[resourceType]
}

// IsSubtypeOf checks if actualType is a subtype of (or equal to) baseType.
// This handles the FHIR type hierarchy:
//
//	Resource
//	  └── DomainResource
//	        ├── Patient
//	        ├── Observation
//	        └── ... (most resources)
//	  └── Bundle, Binary, Parameters (directly inherit from Resource)
func IsSubtypeOf(actualType, baseType string) bool {
	// Direct match
	if actualType == baseType {
		return true
	}

	// Case-insensitive direct match
	if strings.EqualFold(actualType, baseType) {
		return true
	}

	// Check Resource base type - all resources inherit from Resource
	if baseType == typeResource || strings.EqualFold(baseType, "resource") {
		// Any non-empty type that looks like a resource type matches Resource
		// Resource types are PascalCase and don't include primitives
		return isPossibleResourceType(actualType)
	}

	// Check DomainResource base type
	if baseType == typeDomainResource || strings.EqualFold(baseType, "domainresource") {
		// Most resources inherit from DomainResource, except Bundle, Binary, Parameters
		return isPossibleResourceType(actualType) && IsDomainResource(actualType)
	}

	return false
}

// isPossibleResourceType checks if the type looks like a FHIR resource type.
// Resource types are PascalCase and are not primitive types.
func isPossibleResourceType(typeName string) bool {
	if typeName == "" {
		return false
	}

	// A System type is never a resource
	if types.IsSystemTypeName(typeName) || typeName == "Object" {
		return false
	}

	// Resource types start with uppercase
	return typeName[0] >= 'A' && typeName[0] <= 'Z'
}

// isResourceType returns true if typeName is a known FHIR resource type.
// Uses model.IsResource() when available, otherwise falls back to the
// isPossibleResourceType heuristic.
func isResourceType(typeName string, model Model) bool {
	if model != nil {
		return model.IsResource(typeName)
	}
	return isPossibleResourceType(typeName)
}

// IsSubtypeOfWithModel checks subtype relationship using the model if available,
// falling back to the built-in heuristic when model is nil.
// When a model is present, it is authoritative — the heuristic fallback is skipped.
func IsSubtypeOfWithModel(actualType, baseType string, model Model) bool {
	if actualType == baseType || strings.EqualFold(actualType, baseType) {
		return true
	}
	if model != nil {
		return model.IsSubtype(actualType, baseType)
	}
	return IsSubtypeOf(actualType, baseType)
}

// checkTypeSpecifier reports an error when the name does not resolve to a type.
//
// "A type specifier is an identifier that must resolve to the name of a type in
// a model." A name that resolves to nothing is not a filter that matches
// nothing: Patient.gender.as(string1) is an error, because string1 names no
// type, while Patient.gender.as(uri) is empty because gender is a code.
//
// Only the model can tell the two apart, and only if it can enumerate its types
// — an optional interface, since the Model contract cannot answer this. Without
// it the specifier is taken at face value, which is what every caller had
// before.
func (e *Evaluator) checkTypeSpecifier(function, typeName string) error {
	registry, ok := e.ctx.model.(typeRegistry)
	if !ok {
		return nil
	}

	// The specifier may name its model: FHIR.Patient, System.String
	name := typeName
	if dot := strings.LastIndex(name, "."); dot >= 0 {
		namespace := name[:dot]
		name = name[dot+1:]

		// A System type is the language's own, not the model's
		if namespace == "System" {
			return nil
		}

		// The namespace is spelled exactly: system.String names no System type,
		// and the model is asked for String as for any other name.
		if strings.EqualFold(namespace, "System") {
			return e.lookupTypeSpecifier(registry, function, typeName, name)
		}
	}
	if types.IsSystemTypeName(name) || isAnyType(typeName) {
		return nil
	}
	return e.lookupTypeSpecifier(registry, function, typeName, name)
}

// lookupTypeSpecifier asks the model whether a name is one of its types.
func (e *Evaluator) lookupTypeSpecifier(registry typeRegistry, function, typeName, name string) error {
	known, supported := registry.LookupType(name)
	if supported && !known {
		return NewEvalError(ErrType, "%s: %q does not resolve to a type in the model", function, typeName)
	}
	return nil
}

// castMatches reports whether a value is of the requested type for the purpose
// of as() and ofType(), which is stricter than is().
//
// FHIR states that "all primitives are considered to be independent types (so
// markdown is not a subclass of string)", so casting a primitive requires the
// type it was declared with: Patient.gender is a code, and gender.as(string)
// yields empty even though is(string) is true — is() walks the type hierarchy
// the StructureDefinitions describe, while a cast does not.
//
// Structured values keep hierarchy matching, so ofType(Quantity) still selects
// an Age, and ofType(HumanName) a name.
func castMatches(item types.Value, actualType, typeName string, model Model) bool {
	if isAnyType(typeName) {
		return true
	}
	// D2 (plan 036); ofType() llega aquí, así que también lo alcanza.
	if systemQuantityAsFHIRType(item, typeName) {
		return false
	}
	if isSystemPrimitive(item) {
		return systemTypeMatches(actualType, typeName)
	}
	if _, isObject := item.(*types.ObjectValue); isObject {
		return TypeMatchesWithModel(actualType, typeName, model)
	}

	// Only a value that kept the type FHIR declared for it can be cast exactly.
	// One reported as a system type — a String that no model narrowed to code or
	// uri — carries no such claim, so it keeps the permissive match.
	if types.IsSystemTypeName(actualType) {
		return TypeMatchesWithModel(actualType, typeName, model)
	}
	return primitiveTypeMatches(actualType, typeName)
}

// ValueTypeMatches reports whether a value is of the named type, as is()
// asks. A System value — a literal, a function's result, a FHIR primitive's
// value — is only ever a System type: 'abc' is a System.String and not a
// FHIR.string, with a model or without one. A value read from the resource is
// matched by its type name as TypeMatchesWithModel matches it.
func ValueTypeMatches(item types.Value, typeName string, model Model) bool {
	if isAnyType(typeName) {
		return true
	}
	if fhirItemAsSystemType(item, typeName) || systemQuantityAsFHIRType(item, typeName) {
		return false
	}
	if isSystemPrimitive(item) {
		return systemTypeMatches(item.Type(), typeName)
	}
	return TypeMatchesWithModel(item.Type(), typeName, model)
}

// isAnyType reports System.Any, which every value is: both versions call it
// "an ultimate root type" of the System types, and type() names it the base
// of System.String. So ofType(System.Any) keeps every item. Unqualified, Any
// names no FHIR type, so it is the System one, as String is.
func isAnyType(typeName string) bool {
	if name, ok := strings.CutPrefix(typeName, "System."); ok {
		return strings.EqualFold(name, "Any")
	}
	return typeName == "Any"
}

// isSystemPrimitive reports whether a value is a primitive that was not read
// from the resource, and so a System value. See types.IsFHIRPrimitive.
func isSystemPrimitive(item types.Value) bool {
	_, primitive := types.SystemValue(item)
	return primitive && !types.IsFHIRPrimitive(item)
}

// systemTypeMatches reports whether a System value's type is the named one. It
// is named in the System namespace, in any case — System.string is how FHIR's
// own example writes it — or unqualified as FHIRPath capitalizes its types;
// an unqualified lower camel case name is a FHIR primitive, which a System
// value is not.
func systemTypeMatches(actualType, typeName string) bool {
	if name, ok := strings.CutPrefix(typeName, "System."); ok {
		return strings.EqualFold(actualType, name)
	}
	if strings.Contains(typeName, ".") || isFHIRPrimitiveName(typeName) {
		return false
	}
	return actualType == typeName
}

// primitiveTypeMatches compares a primitive's declared type against a requested
// one, ignoring case and any model namespace, and without consulting the
// hierarchy.
func primitiveTypeMatches(actualType, typeName string) bool {
	requested := typeName
	if index := strings.LastIndex(requested, "."); index >= 0 {
		// Strip a FHIR. or System. qualifier: the type still has to match
		requested = requested[index+1:]
	}
	return strings.EqualFold(actualType, requested)
}

// isFHIRPrimitiveName reports whether a type name is a FHIR primitive, which the
// specification writes in lower camel case — boolean, dateTime, code — as
// against the capitalized names of complex types and of the FHIRPath system
// types.
func isFHIRPrimitiveName(typeName string) bool {
	if typeName == "" {
		return false
	}
	first := typeName[0]
	return first >= 'a' && first <= 'z'
}

// matchesSystemType reports whether a value is the named System type.
//
// Only the types FHIRPath declares itself live in that namespace, so
// System.Patient names nothing; and a value carrying a FHIR type is not its
// system counterpart, so a FHIR.boolean is not a System.Boolean.
func matchesSystemType(actualType, systemType string) bool {
	if !types.IsSystemTypeName(systemType) || isFHIRPrimitiveName(actualType) {
		return false
	}
	return strings.EqualFold(actualType, systemType)
}

// TypeMatchesWithModel checks type matching using the model if available,
// falling back to the built-in TypeMatches when model is nil.
// When a model is present, it is authoritative for type hierarchy: a FHIR type
// matches what it derives from and the System types its own name spells, and
// no FHIR type stands for the System type its value converts to, or the
// reverse.
func TypeMatchesWithModel(actualType, typeName string, model Model) bool {
	if actualType == typeName {
		return true
	}

	// A FHIR primitive is not the system type of the same shape: Patient.active
	// is a FHIR.boolean, so is(Boolean) is false while is(boolean) is true. The
	// names differ only in case, so this is settled before any case-insensitive
	// comparison.
	//
	// It applies to primitives alone, which FHIR names in lower camel case. A
	// complex type such as Quantity is spelled the same in both namespaces, and
	// an Age is still a Quantity.
	if types.IsSystemTypeName(typeName) && isFHIRPrimitiveName(actualType) {
		return false
	}

	actualLower := strings.ToLower(actualType)
	typeNameLower := strings.ToLower(typeName)

	if actualLower == typeNameLower {
		return true
	}

	if model != nil {
		// Model is authoritative for type hierarchy, and it is asked with the
		// bare name: a namespace qualifies a type, it does not name a different
		// one. Without this, is(FHIR.uri) on a uuid answers false while is(uri)
		// answers true — and the specification's own examples write the
		// namespace, as in Patient.name.given.is(FHIR.string).
		bare := unqualifyFHIR(typeName)
		if model.IsSubtype(actualType, bare) {
			return true
		}
		// A name the caller qualified as FHIR is answered from FHIR alone. What
		// must not answer it is the mapping below, which says which System type a
		// primitive converts to rather than what it derives from: the two
		// namespaces spell several of those alike, so is(FHIR.string) would
		// otherwise be satisfied by uuid converting to System.String.
		if bare != typeName {
			return false
		}
		// The model's hierarchy answers for FHIR types, and a FHIR type is
		// none of the System types its value converts to: uri is no string,
		// though both convert to System.String. Nor is a System value any of
		// the FHIR types that convert to it: Resource.id, which R4 types
		// System.String, is not an id there, as the HL7 validator and
		// fhirpath.js both answer. What is left is the System namespace.
		if strings.HasPrefix(typeName, "System.") {
			return matchesSystemType(actualType, typeName[len("System."):])
		}
		return false
	}

	// No model: full heuristic (backward compatible)
	return TypeMatches(actualType, typeName)
}

// typeMatchesSpecMaps checks if actualType matches typeName using the provided
// FHIR-to-FHIRPath type mapping and namespace handling (System.*, FHIR.*).
func typeMatchesSpecMaps(actualType, typeName, actualLower, typeNameLower string, specMap map[string]string) bool {
	// A FHIR primitive converts implicitly to its system counterpart, so a
	// FHIR.code is a System.String.
	if fhirPathType, ok := specMap[actualLower]; ok {
		if fhirPathType == typeName || strings.EqualFold(fhirPathType, typeName) {
			return true
		}
	}

	// Several FHIR primitives share one system type, so a System.String might be
	// a code, a uri or an id. Answering yes is the useful guess while the engine
	// does not carry the declared type on every primitive value — it does so
	// only for the string-like ones. Until it does, ValueSet.version reports
	// is(code) as true, which the official suite marks as wrong.
	if fhirPathType, ok := specMap[typeNameLower]; ok {
		if actualType == fhirPathType {
			return true
		}
	}

	// System type namespace handling (System.Boolean, System.String, etc.)
	if strings.HasPrefix(typeName, "System.") {
		return matchesSystemType(actualType, typeName[7:])
	}

	return false
}

// unqualifyFHIR strips the FHIR namespace from a type specifier.
//
// FHIR.uri and uri name the same type; the namespace says which of the two
// namespaces the name is read in, and only System carries names that mean
// something different. So the qualifier comes off before a type hierarchy is
// consulted, and System is deliberately left alone: FHIR.boolean and
// System.Boolean are different types, which is the distinction the caller above
// settles before reaching here.
func unqualifyFHIR(typeName string) string {
	const prefix = "FHIR."
	if len(typeName) > len(prefix) && strings.EqualFold(typeName[:len(prefix)], prefix) {
		return typeName[len(prefix):]
	}
	return typeName
}

// TypeMatches checks if actualType matches the requested typeName.
// Handles case-insensitive comparison and FHIR type aliases.
// This function is exported for use by the is() function implementation.
func TypeMatches(actualType, typeName string) bool {
	// Direct match
	if actualType == typeName {
		return true
	}

	// Normalize to lowercase for comparison
	actualLower := strings.ToLower(actualType)
	typeNameLower := strings.ToLower(typeName)

	// Case-insensitive match
	if actualLower == typeNameLower {
		return true
	}

	// A name the caller qualified as FHIR is answered from FHIR alone: identity,
	// settled above once the qualifier is off, and FHIR derivation. The
	// FHIR-to-System mapping is deliberately not consulted — it says which
	// System type a primitive converts to rather than what it derives from, and
	// the two namespaces spell several of those alike, so is(FHIR.string) would
	// otherwise be satisfied by uuid converting to System.String.
	if bare := unqualifyFHIR(typeName); bare != typeName {
		bareLower := strings.ToLower(bare)
		return actualLower == bareLower ||
			IsSubtypeOf(actualType, bare) ||
			typeMatchesSpecMaps(actualType, bare, actualLower, bareLower, fhirVersionSpecificMap)
	}

	// Check FHIR base type inheritance (Resource, DomainResource)
	if IsSubtypeOf(actualType, typeName) {
		return true
	}

	// Check spec-stable FHIR-to-FHIRPath type mappings + namespace handling
	if typeMatchesSpecMaps(actualType, typeName, actualLower, typeNameLower, fhirPathSpecMap) {
		return true
	}

	// Check FHIR version-specific type mappings (profiled Quantity subtypes)
	if typeMatchesSpecMaps(actualType, typeName, actualLower, typeNameLower, fhirVersionSpecificMap) {
		return true
	}

	return false
}

// Helper functions

// polymorphicTypeSuffixes contains all FHIR type suffixes for polymorphic elements (value[x] pattern).
// These are used to resolve element names like "value" to "valueQuantity", "valueString", etc.
var polymorphicTypeSuffixes = []string{
	// Primitive types
	"Boolean", "Integer", "Integer64", "Decimal", "String", "Code", "Id", "Uri", "Url", "Canonical",
	"Base64Binary", "Instant", "Date", "DateTime", "Time", "Oid", "Uuid", "Markdown", "PositiveInt", "UnsignedInt",
	// Complex types
	types.TypeNameQuantity, "CodeableConcept", "Coding", "Range", "Period", "Ratio", "RatioRange",
	"Identifier", "Reference", "Attachment", "HumanName", "Address", "ContactPoint",
	"Timing", "Signature", "Annotation", "SampledData", "Age", "Distance", "Duration",
	"Count", "Money", "MoneyQuantity", "SimpleQuantity",
	// Special types
	"Meta", "Dosage", "ContactDetail", "Contributor", "DataRequirement", "Expression",
	"ParameterDefinition", "RelatedArtifact", "TriggerDefinition", "UsageContext",
}

// buildElementPath constructs a FHIR element path from the object type and field name.
// For example, buildElementPath("Observation", "value") returns "Observation.value".
// If the model provides a contentReference redirect (e.g., "Questionnaire.item.item"
// → "Questionnaire.item"), the resolved path is returned instead.
func (e *Evaluator) buildElementPath(objType, name string) string {
	if objType == "" {
		return ""
	}
	path := objType + "." + name
	if m := e.ctx.model; m != nil {
		path = m.ResolvePath(path)
	}
	return path
}

// resolveElement determines the FHIR element path for a named member of obj and
// the type the model assigns it. It tries both ways a model indexes elements: a
// complex type or resource indexes its own ("Observation.subject",
// "Quantity.value"), while a backbone element only exists beneath the path it was
// reached by ("Observation.component.valueQuantity") — hence the current
// navigation path as the second candidate.
//
// fhirType is "" when there is no model or it knows neither form, in which case
// the caller falls back to untyped field access.
func (e *Evaluator) resolveElement(obj *types.ObjectValue, name string) (elementPath, fhirType string) {
	objType := obj.Type()
	m := e.ctx.model
	if m == nil {
		return e.buildElementPath(objType, name), ""
	}

	// A backbone element is defined where it was reached, and BackboneElement
	// says only what every one has: R5 makes BackboneElement.id an id, and
	// Patient.contact.id a string. So its path is asked first.
	backbone := objType == "BackboneElement"
	if backbone {
		if nested := e.nestedElementPath(obj, name); nested != "" {
			if t := m.TypeOf(nested); t != "" {
				return nested, t
			}
			// A choice has no type of its own, only its choices, which are
			// asked of the path it is defined at.
			if len(m.ChoiceTypes(nested)) > 0 {
				return nested, ""
			}
		}
	}

	elementPath = e.buildElementPath(objType, name)
	if elementPath != "" {
		if t := m.TypeOf(elementPath); t != "" {
			return elementPath, t
		}
	}

	// Fall back to the path the object was reached as, which is the only form
	// that resolves elements of anonymous backbone types.
	if !backbone {
		if nested := e.nestedElementPath(obj, name); nested != "" {
			if t := m.TypeOf(nested); t != "" {
				return nested, t
			}
		}
	}

	// Every element's extension and modifierExtension are Extensions, which
	// a model that does not list a primitive type's elements cannot say.
	if name == "extension" || name == "modifierExtension" {
		return elementPath, "Extension"
	}

	return elementPath, ""
}

// nestedElementPath is the path of a named member beneath the path obj was
// reached as, or "" where that is only its type.
func (e *Evaluator) nestedElementPath(obj *types.ObjectValue, name string) string {
	if base := e.ctx.PathOf(obj); base != "" && base != obj.Type() {
		return e.buildElementPath(base, name)
	}
	return ""
}

// navigateMember navigates to a member of objects in the collection.
// Supports FHIR polymorphic elements (value[x] pattern) by automatically
// resolving element names like "value" to their typed variants.
//
// With checked, it errors as soon as the members it has collected pass what
// the collection-size limit allows, before it reads the next item, so that a
// step over repeated items does not build what it cannot return.
func (e *Evaluator) navigateMember(input types.Collection, name string, checked bool) (types.Collection, error) {
	result := types.Collection{}

	for _, item := range input {
		if checked {
			if err := e.ctx.CheckGrowth(len(result)); err != nil {
				return nil, err
			}
		}
		// A FHIR primitive has a value property, "the implicit value property
		// that is actually of type System.String" for a string: its value as a
		// System value, without the id and extensions of the element. A
		// System value has no properties at all.
		if name == "value" {
			if value, primitive := types.SystemValue(item); primitive {
				if types.IsFHIRPrimitive(item) {
					result = append(result, value)
				}
				continue
			}
		}

		// A primitive's other fields — its id and extensions — are those of
		// the element FHIR writes beside it, so a primitive is navigated
		// through that element.
		obj, ok := types.ElementOf(item)
		if !ok {
			continue
		}

		// Check if name matches resourceType (for FHIR resources).
		// Skip subtype check for lowercase names (field names like "name", "status")
		// since FHIR type names always start with uppercase.
		if name != "" && name[0] >= 'A' && name[0] <= 'Z' && IsSubtypeOfWithModel(obj.Type(), name, e.ctx.model) {
			result = append(result, obj)
			continue
		}

		// Build FHIR element path for model lookups
		elementPath, fhirType := e.resolveElement(obj, name)

		// Try direct field access first, using type-aware conversion when model is
		// available. A value that reads as nothing under its type reads as nothing
		// without it too, so a typed read that finds nothing is not read again.
		// A choice is written only with its type suffix, valueString for
		// value[x], so where the model says the name is one, a field written
		// bare is no element and only the suffixed fields are read.
		var children types.Collection
		switch {
		case fhirType != "":
			children = obj.GetCollectionWithType(name, fhirType)
		case e.ctx.model != nil && len(e.ctx.model.ChoiceTypes(elementPath)) > 0:
		default:
			children = obj.GetCollection(name)
		}
		if len(children) > 0 {
			// A resource held by an element resolves its fields beneath its
			// own type, so it is not placed at the element.
			if fhirType != "" && !types.IsAbstractResourceType(fhirType) {
				placeAt(children, elementPath)
			}
			result = append(result, children...)
			continue
		}

		// If direct access failed, try polymorphic element resolution
		// This handles FHIR's value[x] pattern where "value" can resolve to
		// "valueQuantity", "valueString", "valueCodeableConcept", etc.
		polymorphicChildren := e.resolvePolymorphicField(obj, name, elementPath)
		if m := e.ctx.model; m != nil && len(polymorphicChildren) > 0 && len(m.ChoiceTypes(elementPath)) > 0 {
			placeAt(polymorphicChildren, elementPath)
		}
		result = append(result, polymorphicChildren...)
	}

	if checked {
		if err := e.ctx.CheckGrowth(len(result)); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// placeAt records on each object in children the element the model placed it
// at, which the next step resolves its fields beneath. Only a path the model
// knows is recorded: one it does not resolves nothing further down.
//
// A primitive's element, _birthDate, is placed at the primitive's path: it has
// no type of its own, and its children are read beneath the type that path
// declares, date.
func placeAt(children types.Collection, elementPath string) {
	for _, child := range children {
		if obj, ok := types.ElementOf(child); ok {
			obj.SetElementPath(elementPath)
		}
	}
}

// resolvePolymorphicField attempts to resolve a polymorphic FHIR element.
// For example, accessing "value" will search for "valueQuantity", "valueString", etc.
// When a Model is available and elementPath is non-empty, uses precise choice type
// suffixes from the model. Otherwise falls back to the brute-force suffix list.
func (e *Evaluator) resolvePolymorphicField(obj *types.ObjectValue, name, elementPath string) types.Collection {
	result := types.Collection{}

	// When a model is available, use precise choice type suffixes
	if m := e.ctx.model; m != nil && elementPath != "" {
		if choiceTypes := m.ChoiceTypes(elementPath); len(choiceTypes) > 0 {
			return obj.GetChoiceCollectionWithType(name, choiceTypes)
		}

		// The model knows the element and gives it no choice types, so it is not
		// a choice, and a field spelled like a variant of it is not one either.
		if m.TypeOf(elementPath) != "" {
			return result
		}
	}

	// Fallback: try each possible type suffix from the hardcoded list. Without a
	// model these are guesses at the field name, so they guide parsing but do
	// not become the value's declared type.
	return obj.GetChoiceCollection(name, polymorphicTypeSuffixes)
}

// unquoteString removes the surrounding quotes of a string literal and resolves
// its escape sequences, as defined by the FHIRPath specification's String
// section:
//
//	\'  \"  \`  \r  \n  \t  \f  \\  \uXXXX
//
// A backslash that begins anything else is dropped and the character kept
// verbatim, which the specification states explicitly: '\p' is 'p', '\3' is '3',
// and an incomplete '\u005' is 'u005'.
//
// The sequences are resolved in a single pass. Successive replacements would be
// wrong: rewriting \\ before \n turns the literal '\\n' — a backslash followed
// by the letter n — into a line feed.
func unquoteString(s string) string {
	if len(s) < 2 {
		return s
	}
	// Remove surrounding quotes
	s = s[1 : len(s)-1]

	if !strings.Contains(s, `\`) {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))

	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		if runes[i] != '\\' {
			b.WriteRune(runes[i])
			continue
		}
		if i+1 >= len(runes) {
			// A trailing backslash is dropped: '\' is the empty string
			break
		}

		i++
		switch runes[i] {
		case '\'', '"', '`', '\\':
			b.WriteRune(runes[i])
		case 'r':
			b.WriteRune('\r')
		case 'n':
			b.WriteRune('\n')
		case 't':
			b.WriteRune('\t')
		case 'f':
			b.WriteRune('\f')
		case 'u':
			if i+4 < len(runes) {
				// Four hex digits, so the escape denotes a 16-bit code unit;
				// parsing it at that width is what makes the rune conversion
				// exact rather than merely likely
				if code, err := strconv.ParseUint(string(runes[i+1:i+5]), 16, 16); err == nil {
					// A surrogate pair written as two escapes is one
					// character: '\uD83D\uDD25' is '🔥', as 3.0.0's
					// examples have it
					if code >= 0xD800 && code <= 0xDBFF {
						if low, ok := lowSurrogateAt(runes, i+5); ok {
							b.WriteRune(utf16.DecodeRune(rune(code), low))
							i += 10
							continue
						}
					}
					b.WriteRune(rune(code))
					i += 4
					continue
				}
			}
			// Not four hex digits: the backslash is dropped, 'u' remains
			b.WriteRune('u')
		default:
			// Not an escape sequence: drop the backslash, keep the character
			b.WriteRune(runes[i])
		}
	}

	return b.String()
}

// lowSurrogateAt reads a \uXXXX escape at runes[at:] that is a low surrogate.
func lowSurrogateAt(runes []rune, at int) (rune, bool) {
	if at+5 >= len(runes) || runes[at] != '\\' || runes[at+1] != 'u' {
		return 0, false
	}
	code, err := strconv.ParseUint(string(runes[at+2:at+6]), 16, 16)
	if err != nil || code < 0xDC00 || code > 0xDFFF {
		return 0, false
	}
	return rune(code), true
}

// UnquoteName returns the name a token writes: an identifier as it is, a
// delimited identifier or a string without its delimiters and with its escape
// sequences decoded.
func UnquoteName(token string) string {
	// "FHIRPath escape sequences for strings also work for delimited
	// identifiers" (Identifiers)
	if strings.HasPrefix(token, "`") || strings.HasPrefix(token, "'") {
		return unquoteString(token)
	}
	return token
}

// QualifiedName returns the text of a tree that names a type, as a type
// specifier or a type argument does, with each delimited identifier read as
// UnquoteName reads it.
func QualifiedName(tree antlr.Tree) string {
	var name strings.Builder
	writeName(&name, tree)
	return name.String()
}

// writeName escribe en name cada terminal del árbol. Se lee del árbol y no se
// corta el texto en los puntos: una parte delimitada puede contener uno.
func writeName(name *strings.Builder, tree antlr.Tree) {
	if leaf, ok := tree.(antlr.TerminalNode); ok {
		text := leaf.GetText()
		if strings.HasPrefix(text, "`") {
			text = UnquoteName(text)
		}
		name.WriteString(text)
		return
	}
	for _, child := range tree.GetChildren() {
		writeName(name, child)
	}
}

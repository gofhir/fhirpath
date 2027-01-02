package fhirpath

import (
	"math/bits"
	"slices"
	"sort"

	"github.com/antlr4-go/antlr/v4"

	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/parser/grammar"
)

// Call is a function call as an expression writes it.
type Call struct {
	// Name is the function's name, its delimiters removed and its escapes decoded.
	Name string
	// Receivers are the variables the expression writes, without "%", that the
	// input of the call may come from, each once, in the order they appear. It
	// can name one the input does not come from. It omits none, save what a
	// registered function does to the context by itself, which an expression
	// does not show: a variable it sets or reads is not followed, as what
	// resolve() reads from the contained resources is not. Empty when there is
	// none.
	Receivers []string
}

// Calls returns the function calls e writes, at any depth, in source order,
// those that an evaluation would skip among them. The slices are the caller's.
//
// Nothing is evaluated and no registry is read: a call to a function that does
// not exist is listed too.
//
// Receivers is conservative, and does not depend on what each function does.
// An expression may come from every variable written in it and, where it reads
// the scope it is in ($this, $total, or a member or call with nothing on its
// left), from what that scope comes from. %x also stands for what any
// defineVariable('x', ...) of the expression may come from, and a
// defineVariable whose name is not a literal stands for every variable.
func (e *Expression) Calls() []Call {
	w := &callWalker{ids: map[string]int{}}
	w.collect(e.tree)
	if !w.anyCall {
		return []Call{}
	}
	w.defs = make([]varSet, len(w.names))
	w.anyName = w.empty()
	w.walk(e.tree, w.empty())

	defined := w.followDefinitions()
	calls := make([]Call, len(w.calls))
	for i, call := range w.calls {
		from := slices.Clone(call.input)
		call.input.each(func(id int) { from.add(defined[id]) })
		calls[i].Name = call.name
		from.each(func(id int) { calls[i].Receivers = append(calls[i].Receivers, w.names[id]) })
	}
	return calls
}

// varSet es un conjunto de variables, un bit por cada una en el orden en que
// aparece: recorrerlo da el orden de Receivers, y unir dos cuesta según las
// variables distintas, no según el largo de la expresión.
type varSet []uint64

func (s varSet) add(o varSet) {
	for i := range o {
		s[i] |= o[i]
	}
}

func (s varSet) each(f func(id int)) {
	for i, word := range s {
		for ; word != 0; word &= word - 1 {
			f(i*64 + bits.TrailingZeros64(word))
		}
	}
}

type callWalker struct {
	names []string // las variables escritas, en orden de aparición
	ids   map[string]int
	uses  []variableUse // cada %x, en orden de token

	// Los conjuntos del recorrido son los escritos, sin seguir definiciones:
	// como todo es unión, basta seguirlas una vez al final
	defs    []varSet // lo que defineVariable('x', …) da a x; nil si nadie la define
	anyName varSet   // lo de un defineVariable cuyo nombre no es un literal
	calls   []writtenCall
	anyCall bool
}

type variableUse struct{ token, id int }

type writtenCall struct {
	name  string
	input varSet
}

func (w *callWalker) empty() varSet {
	return make(varSet, (len(w.names)+63)/64)
}

func variableName(ctx *grammar.ExternalConstantContext) string {
	if id := ctx.Identifier(); id != nil {
		return eval.UnquoteName(id.GetText())
	}
	return eval.UnquoteName(ctx.STRING().GetText())
}

// collect numera las variables antes del recorrido, que necesita saber
// cuántas son.
func (w *callWalker) collect(tree antlr.Tree) {
	if ctx, ok := tree.(*grammar.ExternalConstantContext); ok {
		name := variableName(ctx)
		id, seen := w.ids[name]
		if !seen {
			id = len(w.names)
			w.ids[name] = id
			w.names = append(w.names, name)
		}
		w.uses = append(w.uses, variableUse{ctx.GetStart().GetTokenIndex(), id})
		return
	}
	if _, ok := tree.(*grammar.FunctionContext); ok {
		w.anyCall = true
	}
	for _, child := range tree.GetChildren() {
		w.collect(child)
	}
}

// writtenIn añade a into las variables escritas dentro de ctx.
func (w *callWalker) writtenIn(ctx antlr.ParserRuleContext, into varSet) {
	first, last := ctx.GetStart().GetTokenIndex(), ctx.GetStop().GetTokenIndex()
	i := sort.Search(len(w.uses), func(i int) bool { return w.uses[i].token >= first })
	for ; i < len(w.uses) && w.uses[i].token <= last; i++ {
		id := w.uses[i].id
		into[id/64] |= 1 << (id % 64)
	}
}

// walk devuelve de qué variables puede venir tree, evaluado en scope, y anota
// las llamadas que escribe.
func (w *callWalker) walk(tree antlr.Tree, scope varSet) varSet {
	from := w.empty()
	switch ctx := tree.(type) {
	case *grammar.ExternalConstantContext:
		w.writtenIn(ctx, from)
	case *grammar.InvocationTermContext:
		// Sin nada a la izquierda, la entrada es el scope
		return w.invocation(ctx.Invocation(), scope, scope)
	case *grammar.InvocationExpressionContext:
		left := w.walk(ctx.Expression(), scope)
		switch ctx.Invocation().(type) {
		case *grammar.FunctionInvocationContext, *grammar.TotalInvocationContext:
			from.add(w.invocation(ctx.Invocation(), left, scope))
		}
		from.add(left)
	default:
		for _, child := range tree.GetChildren() {
			from.add(w.walk(child, scope))
		}
	}
	return from
}

// invocation sigue lo que va detrás de un punto, o está solo. input es de lo que
// viene su entrada y scope, el de la expresión que la contiene.
func (w *callWalker) invocation(node grammar.IInvocationContext, input, scope varSet) varSet {
	switch inv := node.(type) {
	case *grammar.MemberInvocationContext, *grammar.ThisInvocationContext:
		return input
	case *grammar.TotalInvocationContext:
		// $total es del scope aunque siga a un punto
		return scope
	case *grammar.FunctionInvocationContext:
		return w.call(inv.Function(), input, scope)
	}
	return w.empty() // $index
}

func (w *callWalker) call(function grammar.IFunctionContext, input, scope varSet) varSet {
	name := eval.UnquoteName(function.Identifier().GetText())
	w.calls = append(w.calls, writtenCall{name, input})

	from := slices.Clone(input)
	list := function.ParamList()
	if list == nil {
		return from
	}

	argScope := slices.Clone(input)
	argScope.add(scope)
	switch name {
	case repeatFunction, repeatAllFunction, aggregateFunction:
		// Se alimentan de lo que devuelven
		w.writtenIn(list, argScope)
	}

	args := list.AllExpression()
	for _, arg := range args {
		from.add(w.walk(arg, argScope))
	}
	if name == "defineVariable" {
		w.define(args[0], from)
	}
	return from
}

// define registra lo que defineVariable puede dar a la variable que nombra.
func (w *callWalker) define(nameArg grammar.IExpressionContext, from varSet) {
	literal, ok := stringLiteralText(nameArg)
	if !ok {
		w.anyName.add(from)
		return
	}
	// Una variable que nadie escribe no llega a ningún receptor
	if id, written := w.ids[literal]; written {
		if w.defs[id] == nil {
			w.defs[id] = w.empty()
		}
		w.defs[id].add(from)
	}
}

func stringLiteralText(node grammar.IExpressionContext) (string, bool) {
	term, ok := node.(*grammar.TermExpressionContext)
	if !ok {
		return "", false
	}
	literal, ok := term.Term().(*grammar.LiteralTermContext)
	if !ok {
		return "", false
	}
	text, ok := literal.Literal().(*grammar.StringLiteralContext)
	if !ok {
		return "", false
	}
	return eval.UnquoteName(text.GetText()), true
}

// followDefinitions devuelve, por variable, todo lo que %x representa además
// de sí misma. Las definiciones se siguen entre sí en cualquier orden, hasta
// que una vuelta no añade nada: los conjuntos solo crecen, así que termina.
func (w *callWalker) followDefinitions() []varSet {
	// anyName puede ser la definición de cualquiera, y es la única de la que
	// nadie define: se sigue una vez, no una por variable
	sets := []varSet{w.anyName}
	for id, def := range w.defs {
		if def == nil {
			w.defs[id] = w.anyName
			continue
		}
		def.add(w.anyName)
		sets = append(sets, def)
	}
	for changed := true; changed; {
		changed = false
		for _, set := range sets {
			before := slices.Clone(set)
			before.each(func(id int) { set.add(w.defs[id]) })
			changed = changed || !slices.Equal(before, set)
		}
	}
	return w.defs
}

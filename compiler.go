package fhirpath

import (
	"errors"
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/gofhir/fhirpath/eval"
	"github.com/gofhir/fhirpath/parser/grammar"
)

const (
	// maxNesting es cuántos niveles puede anidar el texto: paréntesis,
	// corchetes, llaves y signos seguidos
	maxNesting = 256
	// maxDepth es cuántos nodos puede tener el árbol de la raíz a una hoja
	maxDepth = 10000
)

var (
	errNesting = fmt.Errorf("expression nests more than %d levels deep", maxNesting)
	errDepth   = fmt.Errorf("expression is more than %d levels deep", maxDepth)
)

// errorListener captures parsing errors.
type errorListener struct {
	*antlr.DefaultErrorListener
	errors []string
}

func (l *errorListener) SyntaxError(_ antlr.Recognizer, _ interface{}, line, column int, msg string, _ antlr.RecognitionException) {
	l.errors = append(l.errors, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// syntaxStop es lo que lanza stoppingListener al primer error de sintaxis.
type syntaxStop struct{}

// stoppingListener anota el primer error del parser y lo detiene.
type stoppingListener struct{ errorListener }

func (l *stoppingListener) SyntaxError(r antlr.Recognizer, symbol interface{}, line, column int, msg string, e antlr.RecognitionException) {
	l.errorListener.SyntaxError(r, symbol, line, column, msg, e)
	panic(syntaxStop{})
}

// closedComments entrega los tokens de un lexer hasta el primer comentario que
// no se cierra, que es un error del texto. La gramática no tiene un token para
// él: lo lee como un / y un *, que juntos no son de ninguna expresión.
type closedComments struct {
	antlr.Lexer
	errors *errorListener
}

func (l *closedComments) NextToken() antlr.Token {
	token := l.Lexer.NextToken()
	input := l.GetInputStream()
	if token.GetStart() != token.GetStop() || token.GetText() != "/" || input.LA(1) != '*' {
		return token
	}
	l.errors.SyntaxError(nil, nil, token.GetLine(), token.GetColumn(), "comment is not closed", nil)
	input.Seek(input.Size())
	return l.Lexer.NextToken() // EOF
}

// compile parses a FHIRPath expression into a compiled Expression.
func compile(expr string) (*Expression, error) {
	if expr == "" {
		return nil, fmt.Errorf("empty expression")
	}

	// SLL prediction first, which reads no further context than the
	// decision at hand and builds far less while predicting. Where only full
	// context would decide, it reports a syntax error, and the parser's errors
	// send the expression to full LL prediction: an expression that parses
	// has the tree LL gives it, and one that does not has LL's errors. A
	// lexer's errors do not depend on the mode, nor does the nesting limit
	tree, err := parse(expr, antlr.PredictionModeSLL)
	var lexing *lexerError
	if err != nil && !errors.As(err, &lexing) && !errors.Is(err, errNesting) {
		tree, err = parse(expr, antlr.PredictionModeLL)
	}
	if err != nil {
		return nil, err
	}
	// eval.Compile recibe un árbol dentro del límite
	if tooDeep(tree) {
		return nil, errDepth
	}

	return &Expression{
		source: expr,
		tree:   tree,
		node:   eval.Compile(tree),
	}, nil
}

// lexerError is the lexer's errors on an expression.
type lexerError struct {
	errors []string
}

func (e *lexerError) Error() string {
	return fmt.Sprintf("lexer errors: %v", e.errors)
}

// parse parses an expression with a prediction mode, reporting the lexer's
// errors, or else that the text nests too deep, or else the parser's first.
func parse(expr string, mode int) (*grammar.EntireExpressionContext, error) {
	// Create lexer
	input := antlr.NewInputStream(expr)
	lexer := grammar.NewfhirpathLexer(input)

	// Set up error listener for lexer
	lexerErrors := &errorListener{}
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(lexerErrors)

	// Todos los tokens antes de analizar: la cuenta los necesita
	stream := antlr.NewCommonTokenStream(&closedComments{lexer, lexerErrors}, antlr.TokenDefaultChannel)
	stream.Fill()
	if len(lexerErrors.errors) > 0 {
		return nil, &lexerError{lexerErrors.errors}
	}
	if nesting(stream.GetAllTokens()) > maxNesting {
		return nil, errNesting
	}

	// Create parser
	parser := grammar.NewfhirpathParser(stream)
	parser.GetInterpreter().SetPredictionMode(mode)

	// Set up error listener for parser
	parserErrors := &stoppingListener{}
	parser.RemoveErrorListeners()
	parser.AddErrorListener(parserErrors)

	// Parse the expression
	tree := entireExpression(parser.EntireExpression)

	// Check for errors
	if len(parserErrors.errors) > 0 {
		return nil, fmt.Errorf("parser errors: %v", parserErrors.errors)
	}

	return tree.(*grammar.EntireExpressionContext), nil
}

// entireExpression analiza hasta el final o hasta el primer error de sintaxis,
// y entonces no devuelve árbol. Cualquier otro panic sigue.
func entireExpression(rule func() grammar.IEntireExpressionContext) (tree grammar.IEntireExpressionContext) {
	defer func() {
		if r := recover(); r != nil {
			if _, stopped := r.(syntaxStop); !stopped {
				panic(r)
			}
		}
	}()
	return rule()
}

// nesting cuenta los niveles del texto, sin analizarlo: un nivel por cada
// paréntesis, corchete o llave abierto, y uno por cada signo que sigue a otro.
// La racha de signos más larga de un nivel, desde que abrió o desde su última
// coma, acompaña a lo que se abre después hasta que se cierra.
func nesting(tokens []antlr.Token) int {
	runs := []int{0} // la racha más larga de cada nivel abierto
	carried, most, run := 0, 0, -1
	for _, token := range tokens {
		if token.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		// Los que cuentan son de un carácter; leer el texto de los demás asigna
		if token.GetStart() != token.GetStop() {
			run = -1
			continue
		}
		top := len(runs) - 1
		switch text := token.GetText(); text {
		case "-", "+":
			run++
			runs[top] = max(runs[top], run)
		default:
			run = -1
			switch text {
			case "(", "[", "{":
				carried += runs[top]
				runs = append(runs, 0)
			case ")", "]", "}":
				// Uno que no abrió nada lo informa el parser
				if top > 0 {
					runs = runs[:top]
					carried -= runs[top-1]
				}
			case ",":
				runs[top] = 0
			}
		}
		most = max(most, len(runs)-1+carried+runs[len(runs)-1])
	}
	return most
}

// tooDeep dice si alguna hoja del árbol está a más de maxDepth nodos de la
// raíz.
func tooDeep(tree antlr.Tree) bool {
	type pending struct {
		tree  antlr.Tree
		depth int
	}
	stack := []pending{{tree, 1}}
	for len(stack) > 0 {
		next := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if next.depth > maxDepth {
			return true
		}
		for _, child := range next.tree.GetChildren() {
			stack = append(stack, pending{child, next.depth + 1})
		}
	}
	return false
}

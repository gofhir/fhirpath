package eval

import (
	"bytes"
	"sync"

	"github.com/gofhir/fhirpath/types"
)

// Plan 030 (docs/plans/030-collection-size-limit.md): lo que el límite de
// colecciones acota fuera de where(), select(), repeat(), repeatAll() y
// aggregate() es hasta dónde puede crecer una colección más allá de la entrada, y
// no el tamaño de la entrada. El piso es el de la entrada: sus nodos para lo que
// produce nodos, sus bytes para split() y toChars(), que producen a lo sumo un
// elemento por carácter.

// floorCache guarda el piso de una evaluación. Va por puntero: un
// Context se copia por valor, y las copias de WithThis usan la misma caché.
type floorCache struct {
	computed bool
	nodes    int
	size     int
}

// evaluation es lo que una evaluación sobre un Context tiene propio: el
// instante que responde now() (a menos que SetNow fije uno) y la caché del piso.
// Se reservan juntos, de una vez, porque una evaluación pasa por aquí cada vez.
type evaluation struct {
	c        *Context
	clock    clock // el instante propio, si ownClock
	floor    floorCache
	previous *clock // el reloj que tenía el contexto
	ownClock bool
	ownFloor bool
}

// startEvaluation prepara una evaluación sobre c: le da su propio instante,
// salvo que SetNow haya fijado uno, y una caché del piso, que vive lo que dura
// la evaluación, de modo que un SetVariable entre dos evaluaciones siempre se
// ve. Una evaluación anidada sobre el mismo contexto usa la caché de la que la
// contiene. end deja el contexto como estaba.
func startEvaluation(c *Context) *evaluation {
	ownClock := c.clock == nil || !c.clock.fixed
	ownFloor := c.floor == nil
	if !ownClock && !ownFloor {
		return nil
	}
	ev := &evaluation{c: c, previous: c.clock, ownClock: ownClock, ownFloor: ownFloor}
	if ownClock {
		c.clock = &ev.clock
	}
	if ownFloor {
		c.floor = &ev.floor
	}
	return ev
}

func (ev *evaluation) end() {
	if ev == nil {
		return
	}
	// Un reloj que SetNow puso durante la evaluación se queda.
	if ev.ownClock && ev.c.clock == &ev.clock {
		ev.c.clock = ev.previous
	}
	if ev.ownFloor {
		ev.c.floor = nil
	}
}

// floorSizes devuelve los nodos y los bytes de la entrada: la raíz y las
// variables que puso quien llama con SetVariable, que es como un validador
// pasa %resource y %rootResource. Las de defineVariable() no cuentan: una
// expresión no debe subir su propio piso. Se calcula al primer pedido; un
// contexto sin caché, uno que nunca arrancó una evaluación, lo calcula cada
// vez. Nunca es cero: cada elemento de la entrada cuenta al menos uno.
func (c *Context) floorSizes() (nodes, size int) {
	if cache := c.floor; cache != nil && cache.computed {
		return cache.nodes, cache.size
	}
	nodes, size = c.rootSizes()
	for _, value := range c.variables {
		n, b := measure(value)
		nodes += n
		size += b
	}
	if cache := c.floor; cache != nil {
		cache.computed, cache.nodes, cache.size = true, nodes, size
	}
	return nodes, size
}

// RootSizes holds the node and byte counts of a root that is evaluated many
// times, such as a Document's: its bytes never change, so they are measured
// once however many evaluations ask. The zero value is ready to use; hand it to
// a context with UseRootSizes. A RootSizes is safe for concurrent use; that
// says nothing about the Document that holds it.
type RootSizes struct {
	once  sync.Once
	nodes int
	size  int
}

// UseRootSizes makes the context take what its root measures from sizes
// instead of measuring it on every evaluation. Only correct if the context's
// root is always the same one.
func (c *Context) UseRootSizes(sizes *RootSizes) {
	c.rootMemo = sizes
}

// rootSizes mide la raíz, una sola vez si hay un RootSizes.
func (c *Context) rootSizes() (nodes, size int) {
	memo := c.rootMemo
	if memo == nil {
		return measure(c.root)
	}
	memo.once.Do(func() { memo.nodes, memo.size = measure(c.root) })
	return memo.nodes, memo.size
}

// measure suma los nodos y los bytes de una colección.
func measure(col types.Collection) (nodes, size int) {
	for _, value := range col {
		n, b := measureValue(value)
		nodes += n
		size += b
	}
	return nodes, size
}

// measureValue mide un valor de la entrada. Un objeto se lee en sus bytes
// crudos, que se comparten y no se modifican, de modo que es seguro sobre una
// raíz compartida y no carga lo que un Document guarda. Un primitivo cuenta
// uno, y su elemento (_x) aparte.
func measureValue(value types.Value) (nodes, size int) {
	if obj, ok := value.(*types.ObjectValue); ok {
		data := obj.Data()
		return max(1, countNodes(data)), max(1, len(data))
	}
	nodes, size = 1, max(1, len(value.String()))
	if element, ok := types.ElementOf(value); ok {
		data := element.Data()
		nodes += countNodes(data)
		size += len(data)
	}
	return nodes, size
}

// onScan lo llama cada escaneo; solo los tests lo ponen.
var onScan func()

// countNodes cuenta, en una sola pasada por los bytes, los valores JSON que no
// son arreglos: objetos, elementos de arreglo y valores de campo, null y el
// valor de resourceType incluidos, la raíz incluida. Todos los entrega la
// navegación (entry.resource.resourceType lo da), así que todos cuentan.
//
// Las cadenas son casi todo lo que hay en un recurso, así que se saltan con
// bytes.IndexByte, que busca la comilla de cierre con instrucciones vectoriales.
func countNodes(data []byte) int {
	if onScan != nil {
		onScan()
	}
	nodes := 0
	for i := 0; i < len(data); {
		switch data[i] {
		case '{':
			nodes++
			i++
		case '"':
			end := closingQuote(data, i+1)
			next := end + 1
			for next < len(data) && isSpace(data[next]) {
				next++
			}
			if next < len(data) && data[next] == ':' { // un nombre de campo
				i = next + 1
				continue
			}
			nodes++
			i = next
		case '[', ']', '}', ',', ':', ' ', '\t', '\r', '\n':
			i++
		default: // número, true, false, null
			for i < len(data) && !isDelimiter(data[i]) {
				i++
			}
			nodes++
		}
	}
	return nodes
}

// closingQuote devuelve el índice de la comilla que cierra la cadena cuyo
// contenido empieza en start, o len(data) si no cierra. Una comilla precedida
// por un número impar de barras invertidas es parte de la cadena.
func closingQuote(data []byte, start int) int {
	for i := start; i < len(data); {
		j := bytes.IndexByte(data[i:], '"')
		if j < 0 {
			return len(data)
		}
		end := i + j
		slashes := 0
		for k := end - 1; k >= start && data[k] == '\\'; k-- {
			slashes++
		}
		if slashes%2 == 0 {
			return end
		}
		i = end + 1
	}
	return len(data)
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\n' }

func isDelimiter(b byte) bool {
	return b == ',' || b == ']' || b == '}' || b == ':' || isSpace(b)
}

func growthError(count, allowed int) error {
	return NewEvalError(ErrInvalidExpression,
		"collection size %d exceeds maximum allowed %d", count, allowed)
}

// CheckGrowth reports an error when a collection of count items is larger than
// the larger of the collection-size limit and the nodes of the input: what a
// collection that yields nodes can hold without repeating any of them. A limit
// of 0 or less disables it. Unlike CheckCollectionSize, which holds a
// collection to the plain limit, this one bounds growth beyond the input.
func (c *Context) CheckGrowth(count int) error {
	if c == nil || c.maxCollectionSize <= 0 || count <= c.maxCollectionSize {
		return nil
	}
	nodes, _ := c.floorSizes()
	if allowed := max(c.maxCollectionSize, nodes); count > allowed {
		return growthError(count, allowed)
	}
	return nil
}

// CheckTextGrowth is CheckGrowth for what split() and toChars() yield, one item
// per character at most, against the bytes of the input.
func (c *Context) CheckTextGrowth(count int) error {
	if c == nil || c.maxCollectionSize <= 0 || count <= c.maxCollectionSize {
		return nil
	}
	_, size := c.floorSizes()
	if allowed := max(c.maxCollectionSize, size); count > allowed {
		return growthError(count, allowed)
	}
	return nil
}

// CheckCombineGrowth is CheckGrowth for combine(), which joins two collections
// of left and right items before building the result. The bound is the nodes
// of the input, or its bytes when an operand alone is past that: such an
// operand can only come from split() or toChars(), which the bytes bound.
func (c *Context) CheckCombineGrowth(left, right int) error {
	if c == nil || c.maxCollectionSize <= 0 || left+right <= c.maxCollectionSize {
		return nil
	}
	nodes, size := c.floorSizes()
	allowed := max(c.maxCollectionSize, nodes)
	if left > allowed || right > allowed {
		allowed = max(allowed, size)
	}
	if left+right > allowed {
		return growthError(left+right, allowed)
	}
	return nil
}

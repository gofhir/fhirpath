package types

import (
	"bytes"
	"hash/maphash"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/buger/jsonparser"
	"github.com/shopspring/decimal"
)

// indexFrom es el tamaño desde el que un índice reemplaza al recorrido de la
// colección: bajo él, el recorrido no pide el mapa ni calcula una clave por
// elemento. Es una variable solo para que las pruebas la midan; nada la cambia.
var indexFrom = 32

// hashSeed es la semilla de las claves del índice, fija por proceso.
var hashSeed = maphash.MakeSeed()

// UnknownQueries es lo que se pasa a NewEqualityIndex cuando no se sabe
// cuántas preguntas vendrán.
const UnknownQueries = -1

// EqualityIndex guarda elementos y responde si alguno es igual, por =, a un
// valor. Bajo cierto tamaño revisa los elementos, como Collection.Contains;
// desde ahí los reparte por una clave de igualdad, de modo que un valor se
// compara solo con los de su cubeta y con los que no tienen clave: ver
// equalityKey.
//
// La respuesta es la misma en los dos casos: la clave solo elige a quién se
// pregunta, y Equal decide. Cada comparación conserva el receptor y el
// argumento, guardado.Equal(valor), porque = entre unidades de calendario no es
// simétrica (0.0833333333333333 year = 1 month, y al revés no).
//
// Los valores guardados no deben cambiar mientras se use el índice: cada uno
// queda en la cubeta de la clave que tenía al entrar. Ver ObjectValue.Data.
//
// Un índice no es seguro para varias goroutines.
type EqualityIndex struct {
	items Collection
	// worth dice que habrá preguntas de sobra para pagar el índice; hint es lo
	// que cabe en el arreglo de elementos, para dimensionar el mapa
	worth   bool
	hint    int
	indexed bool
	head    map[uint64]chain
	next    []int // por elemento: el siguiente de su cubeta, o -1
	unkeyed []int // los elementos sin clave, en orden de inserción
	writer  keyWriter
	// reads guarda la lectura por tipo de cada elemento objeto, que se hace a lo
	// más una vez y solo si una pregunta con un objeto la necesita: 0 es sin
	// leer, -1 un objeto que no puede ser cantidad ni Money, k > 0 la lectura
	// pool[k-1]. Un objeto sin clave (una cantidad) se compara con cada
	// pregunta, y leerlo cada vez costaba un análisis por pareja.
	reads []int32
	pool  []typedRead
}

// chain es la cubeta de una clave: su primer y su último elemento.
type chain struct{ first, last int }

// NewEqualityIndex crea un índice vacío, que se llena con AddIfAbsent. queries
// es cuántas preguntas se harán, o UnknownQueries: con menos que el umbral
// recorrer sale más barato que construir el índice, que cuesta una clave por
// elemento.
func NewEqualityIndex(queries int) *EqualityIndex {
	x := new(EqualityIndex)
	x.init(nil, queries)
	return x
}

// init prepara un índice con los elementos dados, todos conservados, los
// iguales también. Las operaciones de este paquete lo declaran como variable y
// llaman a init, de modo que el índice, que bajo el umbral no es más que un
// recorrido, no pide memoria al montón. No copia items: quien llama no los
// cambia mientras use el índice, y a uno que se le agregan elementos le da un
// arreglo propio.
func (x *EqualityIndex) init(items Collection, queries int) {
	*x = EqualityIndex{items: items, worth: queries < 0 || queries >= indexFrom, hint: cap(items)}
	x.activate()
}

// activate construye el índice cuando los elementos llegan al umbral.
func (x *EqualityIndex) activate() {
	if x.indexed || !x.worth || len(x.items) < indexFrom {
		return
	}
	x.indexed = true
	x.head = make(map[uint64]chain, max(x.hint, len(x.items)))
	x.next = make([]int, 0, cap(x.items))
	for i, item := range x.items {
		hash, keyed := x.keyOf(item)
		x.insert(i, hash, keyed)
	}
}

// insert agrega a su cubeta el elemento i, que es el siguiente que el índice
// no tenía.
func (x *EqualityIndex) insert(i int, hash uint64, keyed bool) {
	x.next = append(x.next, -1)
	if !keyed {
		x.unkeyed = append(x.unkeyed, i)
		return
	}
	if c, found := x.head[hash]; found {
		x.next[c.last] = i
		x.head[hash] = chain{c.first, i}
		return
	}
	x.head[hash] = chain{i, i}
}

// keyOf es el resumen de la clave de v: dos valores con la misma clave caen en
// la misma cubeta, y uno de otra clave no se pregunta. Un resumen igual para
// claves distintas solo suma comparaciones.
func (x *EqualityIndex) keyOf(v Value) (hash uint64, keyed bool) {
	if !x.writer.write(v) {
		return 0, false
	}
	return maphash.Bytes(hashSeed, x.writer.buf), true
}

// containsScan es Collection.Contains.
//
// Contra un objeto, cada elemento objeto se compara una vez por su JSON y, si
// no es igual, por su tipo contra la lectura del objeto, que se hace una sola
// vez y solo cuando hace falta: la mayoría de los objetos no pueden ser
// cantidad ni Money, y nada más que su JSON los iguala. Es lo que
// ObjectValue.Equal responde, sin leer dos veces.
func containsScan(items Collection, v Value) bool {
	probe, isObject := v.(*ObjectValue)
	if !isObject {
		for _, item := range items {
			if item.Equal(v) {
				return true
			}
		}
		return false
	}
	var (
		read   typedRead
		isRead bool
	)
	for _, item := range items {
		if other, ok := item.(*ObjectValue); ok {
			if equalJSON(other.data, probe.data) {
				return true
			}
			if !isRead {
				read, isRead = probe.readTyped(), true
			}
			// El elemento recibe la comparación, como en other.Equal(v)
			switch {
			case !read.may:
			case read.money:
				// Un Money solo es igual a otro por monto y moneda
				if a, c, ok := other.money(); ok && bytes.Equal(c, read.currency) && sameAmount(a, read.amount) {
					return true
				}
			case other.readTyped().equal(read):
				return true
			}
			continue
		}
		if item.Equal(v) {
			return true
		}
	}
	return false
}

// objectProbe es la pregunta de un objeto contra muchos elementos: su lectura
// por tipo se hace una sola vez, y solo si algún elemento la necesita.
type objectProbe struct {
	object *ObjectValue // nil si la pregunta no es un objeto
	read   typedRead
	isRead bool
}

// equalAt compara el elemento i, que recibe la comparación como en
// item.Equal(v). Entre dos objetos responde lo que ObjectValue.Equal: su JSON y,
// si no es igual, su tipo, con la lectura del elemento que guarda el índice.
func (x *EqualityIndex) equalAt(i int, v Value, p *objectProbe) bool {
	item := x.items[i]
	other, ok := item.(*ObjectValue)
	if !ok || p.object == nil {
		return item.Equal(v)
	}
	return equalJSON(other.data, p.object.data) || x.typedEqualAt(i, other, p)
}

// typedEqualAt compara por su tipo el elemento objeto i, other, que no es
// igual a la pregunta por su JSON.
func (x *EqualityIndex) typedEqualAt(i int, other *ObjectValue, p *objectProbe) bool {
	if !p.isRead {
		p.read, p.isRead = p.object.readTyped(), true
	}
	// Si la pregunta no puede ser cantidad ni Money, nada más que su JSON la
	// iguala: el elemento no se lee
	return p.read.may && x.readOf(i, other).equal(p.read)
}

// readOf es la lectura por tipo del elemento objeto i, hecha la primera vez
// que se pide.
func (x *EqualityIndex) readOf(i int, o *ObjectValue) typedRead {
	if x.reads == nil {
		x.reads = make([]int32, len(x.items), cap(x.items))
	}
	switch k := x.reads[i]; {
	case k > 0:
		return x.pool[k-1]
	case k < 0:
		return typedRead{}
	}
	r := o.readTyped()
	if !r.may {
		x.reads[i] = -1
		return r
	}
	// Más de 2^31 lecturas no caben en el índice: se leen cada vez
	if len(x.pool) < math.MaxInt32 {
		x.pool = append(x.pool, r)
		x.reads[i] = int32(len(x.pool)) //nolint:gosec // acotado arriba por math.MaxInt32
	}
	return r
}

// contains busca v entre los elementos con la clave dada, y entre los que no
// tienen clave. Un valor sin clave se compara con todos.
func (x *EqualityIndex) contains(v Value, hash uint64, keyed bool) bool {
	if !keyed {
		return x.scan(v)
	}
	probe, isObject := v.(*ObjectValue)
	if !isObject {
		if c, found := x.head[hash]; found {
			for i := c.first; i >= 0; i = x.next[i] {
				if x.items[i].Equal(v) {
					return true
				}
			}
		}
		for _, i := range x.unkeyed {
			if x.items[i].Equal(v) {
				return true
			}
		}
		return false
	}
	p := objectProbe{object: probe}
	if c, found := x.head[hash]; found {
		for i := c.first; i >= 0; i = x.next[i] {
			if x.equalAt(i, v, &p) {
				return true
			}
		}
	}
	for _, i := range x.unkeyed {
		if x.equalAt(i, v, &p) {
			return true
		}
	}
	return false
}

// scan compara v con todos los elementos, como containsScan, con la lectura
// por tipo que el índice guarda de cada uno: bajo el umbral, un elemento Money
// o cantidad se lee una vez y no una por pregunta.
func (x *EqualityIndex) scan(v Value) bool {
	probe, isObject := v.(*ObjectValue)
	if !isObject {
		for _, item := range x.items {
			if item.Equal(v) {
				return true
			}
		}
		return false
	}
	// La lectura por tipo de la pregunta se prepara con el primer objeto que
	// no es igual por su JSON, en scanFrom: el que lo es, el caso común, no la
	// necesita
	for i, item := range x.items {
		other, ok := item.(*ObjectValue)
		if !ok {
			if item.Equal(v) {
				return true
			}
			continue
		}
		if equalJSON(other.data, probe.data) {
			return true
		}
		return x.scanFrom(i, other, probe)
	}
	return false
}

// scanFrom sigue scan desde el elemento objeto i, other, que no es igual a la
// pregunta probe por su JSON.
func (x *EqualityIndex) scanFrom(i int, other, probe *ObjectValue) bool {
	p := objectProbe{object: probe}
	if x.typedEqualAt(i, other, &p) {
		return true
	}
	for i++; i < len(x.items); i++ {
		if x.equalAt(i, probe, &p) {
			return true
		}
	}
	return false
}

// Contains dice si algún elemento guardado es igual a v: guardado.Equal(v).
func (x *EqualityIndex) Contains(v Value) bool {
	if !x.indexed {
		return x.scan(v)
	}
	hash, keyed := x.keyOf(v)
	return x.contains(v, hash, keyed)
}

// AddIfAbsent guarda v si ningún elemento guardado es igual a él, y dice si lo
// guardó.
func (x *EqualityIndex) AddIfAbsent(v Value) bool {
	if !x.indexed {
		if x.scan(v) {
			return false
		}
		x.items = append(x.items, v)
		if x.reads != nil {
			x.reads = append(x.reads, 0)
		}
		x.activate()
		return true
	}
	hash, keyed := x.keyOf(v)
	if x.contains(v, hash, keyed) {
		return false
	}
	x.items = append(x.items, v)
	if x.reads != nil {
		x.reads = append(x.reads, 0)
	}
	x.insert(len(x.items)-1, hash, keyed)
	return true
}

// equalityKey es la clave de un valor: si a.Equal(b), los dos con clave,
// tienen la misma. Una clave más gruesa que = solo cuesta tiempo, nunca una
// respuesta; una más fina perdería elementos. Un valor sin clave
// (keyed == false) se compara con todos.
func equalityKey(v Value) (key string, keyed bool) {
	var w keyWriter
	if !w.write(v) {
		return "", false
	}
	return string(w.buf), true
}

// keyWriter escribe claves de igualdad, y reutiliza entre una y otra el búfer
// de la clave y el espacio donde se leen los objetos.
type keyWriter struct {
	buf []byte
	// arena es donde se leen los hijos de los objetos, de a uno dentro de otro;
	// used es lo que ocupan los objetos que se están escribiendo
	arena []jsonChild
	used  int
}

// write escribe en buf la clave de v, y dice si v tiene una.
//
// Tienen clave los valores que solo son iguales a otros de su tipo, o de la
// pareja Integer y Decimal, que lo son por valor. No la tienen la cantidad, ni
// el objeto que se lee como una, ni las fechas y horas: son iguales entre tipos
// y entre unidades (5 '1' = 5, 1 'g' = 1000 'mg', @2020-01-01 = un DateTime, un
// desfase y otro), y una clave tendría que seguir esos cambios de unidad.
func (w *keyWriter) write(v Value) bool {
	w.buf, w.used = w.buf[:0], 0
	switch v := v.(type) {
	case String:
		w.buf = append(append(w.buf, 's'), v.value...)
		return true
	case Boolean:
		if v.value {
			w.buf = append(w.buf, 'b', 't')
		} else {
			w.buf = append(w.buf, 'b', 'f')
		}
		return true
	case Integer:
		w.integer(v.value)
		return true
	case Decimal:
		w.decimal(v.value)
		return true
	case *ObjectValue:
		// Un objeto que se lee como cantidad es igual a un número o a una
		// cantidad: ver ObjectValue.Equal
		// Una cantidad o un Money tiene un "value" numérico entre sus claves
		number, hasCurrency := v.ownKeys()
		if number {
			// Un Money tiene la clave de su moneda y su monto canónico, no la
			// de su JSON: dos Money son iguales por monto y moneda, con otro
			// id, otra escritura del monto o una clave escapada
			if w.money(v) {
				return true
			}
			// Ni la cantidad ni la que está más allá de la cota, que es igual
			// por valor y unidad aunque = no responda
			if _, isQuantity := v.ToQuantity(); isQuantity {
				return false
			}
			if _, overflows := v.OverflowingQuantity(); overflows {
				return false
			}
		}
		// Un "currency" que no se leyó como Money (un monto que es lista o
		// nulo, una moneda que no es cadena) puede ser igual a un Money por
		// su JSON, que lee distinto que el monto: se compara con todos. Un Money
		// tiene un "value" numérico, y un objeto igual a uno por su JSON también
		// tiene la clave: sin la primera etapa no se busca
		if hasCurrency {
			return false
		}
		w.buf = append(w.buf, 'o')
		return w.object(v.data)
	}
	return false
}

// integer escribe un entero como el decimal que es: la clave del 10 es la del
// 10.0.
func (w *keyWriter) integer(v int64) {
	w.buf = append(w.buf, 'n')
	if v == 0 {
		w.buf = append(w.buf, '0')
		return
	}
	var digits [20]byte
	text := strconv.AppendInt(digits[:0], v, 10)
	trimmed := bytes.TrimRight(text, "0")
	w.buf = strconv.AppendInt(append(append(w.buf, trimmed...), 'e'), int64(len(text)-len(trimmed)), 10)
}

// decimal escribe un decimal en su forma canónica: signo y cifras sin los
// ceros del final, y el exponente que queda. Es exacta, también más allá de
// DecimalDigits, y dos decimales que CompareDecimals da por iguales la
// comparten.
func (w *keyWriter) decimal(d decimal.Decimal) {
	w.buf = append(w.buf, 'n')
	if d.Sign() == 0 {
		w.buf = append(w.buf, '0')
		return
	}
	text := d.Coefficient().Text(10)
	trimmed := strings.TrimRight(text, "0")
	w.buf = strconv.AppendInt(append(append(w.buf, trimmed...), 'e'), int64(d.Exponent())+int64(len(text)-len(trimmed)), 10)
}

// money escribe la clave de un Money, y dice si v es uno: ver moneyFields. El
// monto sin exponente, casi todos, se escribe desde su texto, sin leerlo como
// decimal.
func (w *keyWriter) money(v *ObjectValue) bool {
	amount, currency, isMoney := v.moneyFields()
	if !isMoney {
		return false
	}
	exponent := bytes.ContainsAny(amount, "eE")
	var value Decimal
	if exponent {
		var err error
		if value, err = ReadDecimal(string(amount)); err != nil {
			return false
		}
	}
	w.buf = strconv.AppendInt(append(w.buf, 'm'), int64(len(currency)), 10)
	w.buf = append(append(w.buf, ':'), currency...)
	if exponent {
		w.decimal(value.Value())
	} else {
		w.decimalText(amount)
	}
	return true
}

// decimalText escribe, en la forma de decimal, un número JSON sin exponente:
// sin los ceros de adelante ni los del final, y el exponente que queda.
func (w *keyWriter) decimalText(text []byte) {
	w.buf = append(w.buf, 'n')
	sign := len(w.buf)
	if text[0] == '-' {
		text = text[1:]
		w.buf = append(w.buf, '-')
	}
	whole, fraction, _ := bytes.Cut(text, []byte("."))
	digits := len(w.buf)
	for _, part := range [2][]byte{whole, fraction} {
		for _, c := range part {
			if c == '0' && len(w.buf) == digits {
				continue
			}
			w.buf = append(w.buf, c)
		}
	}
	if len(w.buf) == digits {
		w.buf = append(w.buf[:sign], '0')
		return
	}
	end := len(w.buf)
	for w.buf[end-1] == '0' {
		end--
	}
	trailing := len(w.buf) - end
	w.buf = strconv.AppendInt(append(w.buf[:end], 'e'), int64(trailing-len(fraction)), 10)
}

// object escribe la lectura canónica de un objeto, con los mismos lectores con
// que equalJSON lo compara: parseJSONObject y childValues.
//
// Las claves van ordenadas por nombre; de un nombre escrito dos veces cuenta la
// aparición que la lectura conserva. Cada nombre con algún valor se escribe
// como la lista de sus valores, en orden: un número como decimal, una cadena
// decodificada, un objeto con esta misma lectura, un arreglo anidado como
// "[]". Un nombre sin valores, y todo _elemento según elementOf, quedan fuera:
// la clave es más gruesa que =, que los compara. "" y "_" son nombres como los
// demás. Un objeto o un arreglo que no se lee no tiene clave.
func (w *keyWriter) object(data []byte) bool {
	start := w.used
	ok := w.children(data)
	w.used = start
	return ok
}

// children es object, que deja en w.used lo que ocupan los hijos del objeto.
func (w *keyWriter) children(data []byte) bool {
	if w.arena == nil {
		w.arena = make([]jsonChild, 0, 64)
	}
	start := w.used
	object, ok := parseJSONObjectInto(w.arena[start:start], data)
	if !ok {
		return false
	}
	// Si cupo en la arena, la ocupa hasta que este objeto esté escrito; si no,
	// se leyó aparte
	if start+len(object.children) <= cap(w.arena) {
		w.used = start + len(object.children)
	}

	// Los hijos son nuestros: se filtran y se ordenan donde están
	children := object.children[:0]
	for _, child := range object.children {
		if _, isElement := elementOf(child.key); isElement {
			continue
		}
		children = append(children, child)
	}
	slices.SortFunc(children, func(a, b jsonChild) int { return bytes.Compare(a.key, b.key) })

	for _, child := range children {
		if !w.member(child) {
			return false
		}
	}
	return true
}

// member escribe un hijo de un objeto, con sus valores, o nada si no tiene.
func (w *keyWriter) member(child jsonChild) bool {
	mark := len(w.buf)
	w.buf = append(append(w.buf, 'k'), child.key...)
	values := 0
	if child.dataType != jsonparser.Array {
		if !w.value(child.data, child.dataType) {
			return false
		}
		values++
	} else {
		failed := false
		// Un null, o un número fuera de la gramática, no es un valor: ver childValues
		_, err := jsonparser.ArrayEach(child.data, func(value []byte, dataType jsonparser.ValueType, _ int, _ error) {
			dataType = readAs(value, dataType)
			if dataType == jsonparser.Null || failed {
				return
			}
			failed = !w.value(value, dataType)
			values++
		})
		if err != nil || failed {
			return false
		}
	}
	if values == 0 {
		w.buf = w.buf[:mark]
		return true
	}
	w.buf = append(w.buf, ';')
	return true
}

// value escribe la clave de un valor de un objeto, como lo lee equalValues.
func (w *keyWriter) value(data []byte, dataType jsonparser.ValueType) bool {
	w.buf = append(w.buf, ',')
	switch dataType {
	case jsonparser.Object:
		w.buf = append(w.buf, '{')
		ok := w.object(data)
		w.buf = append(w.buf, '}')
		return ok
	case jsonparser.Number:
		if n, ok := smallInteger(data); ok {
			w.integer(n)
			return true
		}
		d, err := decodeDecimal(string(data))
		if err != nil {
			// Solo es igual a lo escrito igual
			w.buf = append(append(w.buf, 'r'), data...)
			return true
		}
		w.decimal(d)
	case jsonparser.String:
		if bytes.IndexByte(data, '\\') < 0 {
			w.buf = append(append(w.buf, 's'), data...)
			return true
		}
		text, err := jsonparser.ParseString(data)
		if err != nil {
			w.buf = append(append(w.buf, 'r'), data...)
			return true
		}
		w.buf = append(append(w.buf, 's'), text...)
	case jsonparser.Array:
		w.buf = append(w.buf, '[')
	default:
		w.buf = append(append(w.buf, 'l'), data...)
	}
	return true
}

// smallInteger lee un número escrito solo con cifras y signo, que cabe en un
// int64 sin pasar por un decimal: la clave es la misma.
func smallInteger(data []byte) (int64, bool) {
	if len(data) == 0 || len(data) > 18 {
		return 0, false
	}
	for i, c := range data {
		if (c < '0' || c > '9') && (c != '-' || i != 0 || len(data) == 1) {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(string(data), 10, 64)
	return n, err == nil
}

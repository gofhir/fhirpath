package types

import (
	"bytes"
	"hash/maphash"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/buger/jsonparser"
	"github.com/shopspring/decimal"

	"github.com/gofhir/fhirpath/internal/ucum"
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
// pareja Integer y Decimal, que lo son por valor, y la cantidad, sea System o un
// objeto que se lee como una, por su forma canónica: ver quantity. No la tienen
// las fechas y horas: son iguales entre tipos y entre desfases
// (@2020-01-01 = un DateTime), y una clave tendría que seguir esos cambios.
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
		return w.objectValue(v)
	case Quantity:
		return w.quantity(v)
	}
	return false
}

// objectValue escribe la clave de un objeto. Una cantidad o un Money tiene un
// "value" numérico entre sus claves; un objeto que se lee como cantidad es
// igual a un número o a una cantidad: ver ObjectValue.Equal.
func (w *keyWriter) objectValue(v *ObjectValue) bool {
	number, hasCurrency := v.ownKeys()
	if !number && !v.mayHaveValueKey() {
		// Sin "value" propio no es cantidad ni Money, y solo su JSON lo iguala
		return w.jsonObject(v, hasCurrency)
	}

	// Un objeto que repite un miembro que leen los lectores de cantidad y de
	// Money no tiene clave: el JSON conserva la última aparición no nula y los
	// lectores la primera, de modo que dos objetos iguales por JSON pueden leerse
	// distinto (plan 028, B1). Tampoco la tiene uno cuyo "value" es una lista con
	// un número, que el JSON lee como el número (A1)
	members, ok := v.quantityMembers()
	if !ok || members.repeated || members.numberInList {
		return false
	}
	if !number {
		return w.jsonObject(v, hasCurrency)
	}

	// Un Money tiene la clave de su moneda y su monto canónico, no la de su
	// JSON: dos Money son iguales por monto y moneda, con otro id, otra escritura
	// del monto o una clave escapada
	if w.money(v) {
		return true
	}
	// Un "currency" que no se leyó como Money (una moneda que es lista o no es
	// cadena) puede ser igual a un Money por su JSON, que lee distinto que el
	// monto: se compara con todos
	if hasCurrency {
		return false
	}
	// Una cantidad escrita con escalares tiene la clave de lo que lee =: dos
	// objetos iguales por JSON tienen los mismos miembros y se leen igual. Con
	// una lista en value, unit, code o system el JSON la lee como su elemento y
	// = no: se compara con todos
	if q, isQuantity, err := v.AsQuantity(); isQuantity && err == nil {
		return !members.list && w.quantity(q)
	}
	// Ni la que está más allá de la cota, que es igual por valor y unidad aunque
	// = no responda, ni un número propio que no se lee como cantidad (por su
	// tipo) ni como Money, que su JSON iguala a una cantidad con lista
	return false
}

// jsonObject escribe la clave del JSON de un objeto que no es cantidad ni Money.
// Un "currency" que no se leyó como Money puede ser igual a un Money por su
// JSON, que lee distinto que el monto: se compara con todos. Un Money tiene un
// "value" numérico, y un objeto igual a uno por su JSON también tiene la clave:
// sin la primera etapa no se busca.
func (w *keyWriter) jsonObject(v *ObjectValue, hasCurrency bool) bool {
	if hasCurrency {
		return false
	}
	w.buf = append(w.buf, 'o')
	return w.object(v.data)
}

// quantity escribe la clave de una cantidad: 'q', su unidad canónica y su valor
// canónico exacto, de ucum.Canonical. Dos cantidades iguales por = tienen el mismo
// valor en la unidad canónica de su dimensión, y la misma unidad.
//
// No la tienen la que no tiene unidad (toma la del otro lado), la de un año o un
// mes de calendario (1 year = 12 months y 1 year = 365 days, y 12 months no es
// igual a 365 days: ninguna clave sirve), una unidad que la biblioteca no lee o
// que no es racional, una fuera del presupuesto (unitWithinKeyBudget) o de recta
// enorme (ucum.ErrLineTooLarge), ni un valor más allá de la cota. Leer la recta
// lo paga la biblioteca una vez por unidad, y dentro del presupuesto puede costar
// medio segundo ('99. dieciséis veces): pérdida conocida, UC-1 en
// docs/upstream-findings.md. Las unidades de calendario
// de una semana hacia abajo son su código UCUM, como las convierte =.
//
// Una cantidad sin dimensión con valor terminante es igual a un número (500 '%'
// = 5) y tiene la clave de ese número; la que no termina (1/3) no es igual a
// ninguno, y tiene la suya.
func (w *keyWriter) quantity(q Quantity) bool {
	if q.unit == "" || !InDecimalRange(q.value) {
		return false
	}
	if _, calendar := yearsAndMonths[q.unit]; calendar {
		return false
	}
	code := convertibleUnit(q.unit)
	if !unitWithinKeyBudget(code) {
		return false
	}
	value, unit, err := ucum.Canonical(q.value.Rat(), code)
	// Una recta enorme (ucum.ErrLineTooLarge) da una clave que pesa más de lo
	// que ahorra, y se compara con todos. Con la recta acotada, un valor dentro
	// de la cota da un racional de a lo sumo unos 14.000 bits
	if err != nil {
		return false
	}
	// Un número dentro de la cota tiene a lo sumo DecimalDigits lugares, así que
	// su divisor reducido divide a 10^DecimalDigits: un divisor más largo no es
	// el de ningún número que = iguale, y no se descompone (cuesta el cuadrado
	// de su largo, y la unidad viene de la entrada)
	if unit == "1" && value.Denom().BitLen() <= decimalDenominatorBits {
		if terminating, ok := terminatingDecimal(value); ok {
			w.decimal(terminating)
			return true
		}
	}
	w.buf = append(append(append(w.buf, 'q'), unit...), ':')
	w.buf = append(value.Num().Append(w.buf, 10), '/')
	w.buf = value.Denom().Append(w.buf, 10)
	return true
}

// maxKeyedUnitBytes acota el largo de una unidad que tiene clave.
const maxKeyedUnitBytes = 64

// unitWithinKeyBudget dice si leer la forma canónica de una unidad cuesta poco.
// La unidad viene de la entrada, y la biblioteca calcula exacto cada exponente:
// [pi]999 es un racional de 426.000 bits, y tres seguidos cuestan minutos
// (code review 028, ronda 2). Una unidad de más de maxKeyedUnitBytes, o con un
// número de tres cifras o más, no tiene clave y se compara con todos, como
// antes de 028; las unidades de los recursos (mg/dL, 10*3/uL, mL/min/{1.73_m2})
// caben de sobra.
func unitWithinKeyBudget(unit string) bool {
	if len(unit) > maxKeyedUnitBytes {
		return false
	}
	digits := 0
	for i := range len(unit) {
		if unit[i] < '0' || unit[i] > '9' {
			digits = 0
			continue
		}
		digits++
		if digits > 2 {
			return false
		}
	}
	return true
}

// decimalDenominatorBits es el largo en bits de 10^DecimalDigits, el mayor
// divisor de un número dentro de la cota.
var decimalDenominatorBits = new(big.Int).Exp(big.NewInt(10), big.NewInt(DecimalDigits), nil).BitLen()

// terminatingDecimal es r como decimal, si lo tiene: si el divisor de la
// fracción reducida solo tiene los primos 2 y 5.
func terminatingDecimal(r *big.Rat) (decimal.Decimal, bool) {
	den := new(big.Int).Set(r.Denom())
	twos := int(den.TrailingZeroBits())
	den.Rsh(den, uint(twos))
	fives := 0
	five, rest, remainder := big.NewInt(5), new(big.Int), new(big.Int)
	for {
		rest.QuoRem(den, five, remainder)
		if remainder.Sign() != 0 {
			break
		}
		den.Set(rest)
		fives++
	}
	if den.Cmp(big.NewInt(1)) != 0 {
		return decimal.Decimal{}, false
	}
	// num/(2^twos 5^fives) = num 2^(places-twos) 5^(places-fives) / 10^places
	places := max(twos, fives)
	scaled := new(big.Int).Lsh(r.Num(), uint(places-twos))
	scaled.Mul(scaled, new(big.Int).Exp(five, big.NewInt(int64(places-fives)), nil))
	return decimal.NewFromBigInt(scaled, int32(-places)), true //nolint:gosec // places is at most the bits of a denominator the library produced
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

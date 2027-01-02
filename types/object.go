package types

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/buger/jsonparser"
	"github.com/shopspring/decimal"
)

// ObjectValue represents a FHIR resource or complex type as a JSON object.
type ObjectValue struct {
	data []byte
	// Cache of accessed fields, created when the first field is read. Most
	// objects an expression walks past are never read through Get, and a
	// navigation over a Bundle creates one ObjectValue per entry, so the map
	// is worth its own allocation only for the ones that are.
	fields map[string]Value
	// Cache of fields read as collections, which is how navigation reads them.
	// Kept only when caching is on. See cachedCollection.
	collections map[fieldKey]Collection
	// caching is off by default: an object read for a single evaluation is
	// discarded with it, so keeping what it read would cost memory that nothing
	// goes on to use. It is turned on for an object that outlives one
	// evaluation, which is what a Document is for.
	caching bool
	// private records that one goroutine reads the object, so it can keep
	// what it works out about itself. See MarkPrivate.
	private bool
	// role records, as flags, an object that is the root of the input it was
	// read from, see Location, and the element of a primitive written with no
	// value, see Valueless. A caller can hand the engine such an element as
	// the root, so one byte holds both.
	role objectRole
	// kept es lo que el objeto guarda de sí mismo mientras lo lee un solo
	// goroutine: cuántas veces se leyó un campo recorriéndolo (ver readField)
	// y la respuesta de ownKeys. A diferencia de role, ningún otro goroutine
	// lo lee.
	kept keptState
	// position is the object's index in the field it was read from plus one,
	// or zero when the field is not an array. A root is read from no field,
	// so for a root it says instead whether field holds its name yet, and is
	// only read and written atomically. See Location and rootName.
	position    int32
	index       []indexedField // the object's fields once indexed. See readField.
	elementPath string         // the element the object was reached as. See ElementPath.
	// typeName is the type the object was read as — a polymorphic field's,
	// valueQuantity's Quantity — or the type once worked out, which does not
	// change. See Type.
	typeName string
	// Where the object sits: the object it was read out of, nil for a root or
	// an object no read created, and the field of it the object was read from,
	// "" where the read did not name one. A root keeps its name in field once
	// asked for it. They fit in the 128 bytes the struct takes, with position
	// in the room the flags leave. See Location.
	parent *ObjectValue
	field  string
}

// EnableCaching makes the object keep the fields it reads, and the objects it
// reads them into keep theirs.
//
// This is for a resource that several expressions are evaluated against, where
// what one expression navigates is worth keeping for the next. It trades memory
// for that, and an object that caches must not be read from two goroutines at
// once.
func (o *ObjectValue) EnableCaching() {
	o.caching = true
}

// ElementPath is the path of the element the object was reached as —
// "Claim.diagnosis" for an entry of a Claim's diagnosis — which is what a model
// resolves the object's own fields beneath. It is "" for an object a model did
// not place, and a resource needs none: its type is its path.
//
// It belongs to the object rather than to the evaluation because it is a fact
// about where the object sits in the resource, which nothing evaluated before
// or after it changes.
func (o *ObjectValue) ElementPath() string {
	return o.elementPath
}

// SetElementPath records the path of the element the object was reached as.
func (o *ObjectValue) SetElementPath(path string) {
	o.elementPath = path
}

// Location is where the object sits in the input it was read from, spelled
// from the root with the index of each item of an array:
//
//	Patient
//	Patient.contact[1]
//	Patient.contact[0].name
//	Bundle.entry[0].resource.contact[2].name
//
// Two objects with the same content are equal, and reached by the same
// expression they have the same ElementPath, but they do not sit in the same
// place. Location tells them apart, which is what checking a result against an
// element found some other way — a validator's own walk of the resource —
// takes.
//
// The root is named by its resourceType, and a root without one, an element
// read as the root, by nothing: its fields are located as "given[0]". A field
// is named by its key as the JSON spells it, so a choice element is
// "Patient.deceasedBoolean", and an index counts every position of the JSON
// array, nulls included, so it matches the instance's own indexing rather
// than a FHIRPath collection's, which drops a position with neither a value
// nor an element.
//
// A primitive has no location of its own. The element FHIR writes beside it
// under _name, which [ElementOf] returns, is located as the primitive is
// named: "Patient.name[0].given[1]" for the element of the second given,
// "Patient.birthDate" for what is read from _birthDate.
//
// The location is the same however the object was reached — a path,
// children(), descendants(), a where() or an ofType() keeping it, resolve()
// to a contained resource or an entry of the same Bundle. It is "" for an
// object that was not read from the input: one a function made, a resource
// a Resolver handed back, the items of a JSON array read as the root.
//
// A read records on the object the object it was read out of, the field and
// the index, in the room the struct already takes, so navigation pays nothing
// for them, and Location spells the path from them and the root's name,
// which is read once, the first time any object under the root is located. It
// costs the depth of the path, not the size of what holds it or where the
// root's resourceType is written in it, so locating every entry of a large
// Bundle is linear. It allocates only the string, and may be called on
// objects other goroutines read.
func (o *ObjectValue) Location() string {
	// Collect the chain up to the root, on the stack for any ordinary depth.
	var stack [16]*ObjectValue
	chain := stack[:0]
	top := o
	for ; top.parent != nil; top = top.parent {
		chain = append(chain, top)
	}
	if top.role&roleRoot == 0 {
		return ""
	}

	// Spelled into a buffer on the stack, so that the string is the one
	// allocation for any ordinary path.
	var buf [128]byte
	path := append(buf[:0], top.rootName()...)
	for i := len(chain) - 1; i >= 0; i-- {
		child := chain[i]
		if len(path) > 0 {
			path = append(path, '.')
		}
		// The read recorded the field and index; only a read that did not
		// name the field leaves it to be found in the parent's JSON.
		index := int(child.position) - 1
		if child.field != "" {
			path = append(path, child.field...)
		} else {
			key, at, found := child.parent.locate(child.data)
			if !found {
				return ""
			}
			path = append(path, key...)
			index = at
		}
		if index >= 0 {
			path = append(path, '[')
			path = strconv.AppendInt(path, int64(index), 10)
			path = append(path, ']')
		}
	}
	return string(path)
}

// Parent returns the object this one was read out of, or nil for a root, an
// object no read created, or one a Resolver handed back. It is what resolve()
// walks to find where a reference is written: the resource that makes it, and
// in a Bundle, the entry that holds that resource.
//
// The parent may still be held by the evaluation that read it, or read by
// other goroutines, and reading an object writes to it where one goroutine
// holds it. So Parent returns a fresh object over the parent's JSON, placed
// where the parent is and with nothing read, marked shared: like a result of
// an evaluation, it keeps nothing it reads — Get and GetCollection write
// nothing to it — and any goroutine may read it. A parent that caches, as the
// objects of a Document do, is read by one goroutine at a time by contract,
// and is returned itself, with what it has read.
func (o *ObjectValue) Parent() *ObjectValue {
	parent := o.parent
	if parent == nil || parent.caching {
		return parent
	}
	return parent.reread()
}

// reread returns a new, shared object over the same JSON, where the object
// sits, with nothing read. It reads only what does not change once the object
// is read — its JSON, its parent, the field and index it was read from — and
// leaves a root to name itself again, since a root records its name lazily.
func (o *ObjectValue) reread() *ObjectValue {
	if o.role&roleRoot != 0 {
		return &ObjectValue{data: o.data, role: o.role}
	}
	return &ObjectValue{data: o.data, parent: o.parent, field: o.field, position: o.position, role: o.role}
}

// ParentField returns the field of Parent that holds the object, as the JSON
// spells it, or "" when there is no parent.
func (o *ObjectValue) ParentField() string {
	if o.parent == nil {
		return ""
	}
	if o.field != "" {
		return o.field
	}
	key, _, found := o.parent.locate(o.data)
	if !found {
		return ""
	}
	return string(key)
}

// ReadString reads a field that holds a string as the JSON writes it — an id
// or a version that looks like a date is still the string it is. An object
// that caches reads it through its cache, which keeps the string it reads; any
// other reads the JSON and writes nothing to itself. It reports false when the
// field is absent or holds something else.
func (o *ObjectValue) ReadString(field string) (string, bool) {
	if o.caching {
		v, ok := o.Get(field)
		if !ok {
			return "", false
		}
		if text, isString := v.(String); isString {
			return text.Value(), true
		}
		if !IsTemporal(v) {
			return "", false
		}
		// A string read as a date: its text, from the JSON
	}
	raw, kind, _, err := jsonparser.Get(o.data, field)
	if err != nil || kind != jsonparser.String {
		return "", false
	}
	return decodeJSONString(raw), true
}

// locate finds the field of the object that holds child, which was read out
// of it: the key, without the underscore of a primitive's element, and the
// index in the field's array, or -1 when the field is not an array.
//
// The child is a slice of the object's JSON, so it is found by where it
// starts rather than by what it holds: an equal sibling starts elsewhere.
func (o *ObjectValue) locate(child []byte) (key []byte, index int, found bool) {
	index = -1
	//nolint:errcheck // The only error is errFieldsFound, which ends the scan
	jsonparser.ObjectEach(o.data, func(k, entry []byte, entryType jsonparser.ValueType, _ int) error {
		switch entryType {
		case jsonparser.Object:
			found = sameStart(entry, child)
		case jsonparser.Array:
			index = arrayIndexOf(entry, child)
			found = index >= 0
		}
		if !found {
			return nil
		}
		key = k
		if len(key) > 1 && key[0] == '_' {
			key = key[1:]
		}
		return errFieldsFound
	})
	return key, index, found
}

// arrayIndexOf returns the index of the item of a JSON array that starts
// where child does, or -1 when none does. It stops at that item, which
// jsonparser.ArrayEach cannot: an object is found in a long array — an entry
// of a Bundle — by reading only the items before it.
func arrayIndexOf(array, child []byte) int {
	offset := 1 // past the [
	for i := 0; ; i++ {
		item, _, end, err := jsonparser.Get(array[offset:])
		if err != nil {
			return -1
		}
		if sameStart(item, child) {
			return i
		}
		offset += end
		for offset < len(array) && isJSONSpace(array[offset]) {
			offset++
		}
		if offset >= len(array) || array[offset] != ',' {
			return -1
		}
		offset++
	}
}

// sameStart reports whether two slices start at the same byte of the same
// JSON.
func sameStart(a, b []byte) bool {
	return len(a) > 0 && len(b) > 0 && &a[0] == &b[0]
}

// The states of a root's name, kept in its position. See rootName.
const (
	rootNameUnread int32 = iota
	rootNameReading
	rootNameRead
)

// rootName is the resourceType a root is named by in Location, "" for a root
// without one.
//
// It is read from the root's JSON the first time it is asked for and kept,
// so that locating every entry of a Bundle reads it once: JSON does not order
// keys, and a producer that writes resourceType after the entries — Go's
// encoding/json sorts a map's keys — would have each Location read past them
// all. It is not read when the root is: a root read under a declared type, an
// element a validator evaluates its invariants on, has no resourceType, and
// looking for one would read the whole of it, which reading such a root was
// made to avoid.
//
// A root may be shared by goroutines, so the name is published as a sync.Once
// would, without the room for one: the goroutine that claims the position
// writes the name, then marks it read; one that sees it read reads the name,
// and one that finds another reading it works the name out for itself.
func (o *ObjectValue) rootName() string {
	if atomic.LoadInt32(&o.position) == rootNameRead {
		return o.field
	}

	// Read as Type reads it, so that the root is named by the resource type
	// navigation gives it: decoded, and the first resourceType that names one.
	_, name := o.fieldSummary()
	if atomic.CompareAndSwapInt32(&o.position, rootNameUnread, rootNameReading) {
		o.field = name
		atomic.StoreInt32(&o.position, rootNameRead)
	}
	return name
}

// asRoot records that the objects of a collection read as the root of an
// input are its root. See Location.
//
// A root read without a declared type has its type worked out here, once.
// A root may be shared by goroutines, and an object that is shared works its
// type out on every Type() rather than write it down, which for a resource
// means reading as far as its resourceType: past every entry of a Bundle whose
// producer wrote resourceType last, as Go's encoding/json does sorting a map's
// keys, and on every evaluation against it. Here the root is not shared yet.
// Navigation asks a root its type before anything else, so the read is the one
// the first evaluation made, moved; a root read under a declared type has its
// type already.
func asRoot(col Collection) Collection {
	for _, value := range col {
		if obj, ok := value.(*ObjectValue); ok {
			obj.role |= roleRoot
			if obj.typeName == "" {
				obj.typeName = obj.readType()
			}
		}
	}
	return col
}

// MarkPrivate records that only one goroutine reads the object, which lets it
// keep what it works out about itself — its type, the fields read through Get
// — instead of working them out again each time.
//
// An object that is not private is only ever read, so a root a caller builds
// can be evaluated against from several goroutines at once. An object that
// caches is private as well. Objects read out of a private or caching one are
// private in turn: each is created by the read, not shared.
func (o *ObjectValue) MarkPrivate() {
	o.private = true
}

// MarkShared undoes MarkPrivate: the object may be read from several goroutines
// from now on, so it no longer writes what it works out to itself. What it
// wrote while private stays, and is only read.
//
// An evaluation marks what it returns shared: the objects it read privately
// are handed to a caller who may share them. An object that caches stays
// single-goroutine, as caching documents.
func (o *ObjectValue) MarkShared() {
	// An object already shared is only read: other goroutines may be reading
	// it now, so it is not written even to the value it already has.
	if o.private {
		o.private = false
	}
}

// keeps reports whether the object may write what it works out to itself.
func (o *ObjectValue) keeps() bool {
	return o.private || o.caching
}

// NewObjectValue creates a new ObjectValue from JSON bytes.
func NewObjectValue(data []byte) *ObjectValue {
	return &ObjectValue{
		data: data,
	}
}

// NewObjectValueWithType creates a new ObjectValue with an explicit FHIR type.
// Used when the type is known from polymorphic field resolution (e.g., valueQuantity → "Quantity").
//
// An object of a FHIR primitive's type is the element of a primitive written
// with no value, as a validator builds "_family" to evaluate it, and is
// Valueless.
func NewObjectValueWithType(data []byte, typeName string) *ObjectValue {
	o := &ObjectValue{
		data:     data,
		typeName: typeName,
	}
	if isPrimitiveTypeName(typeName) {
		o.role |= roleValueless
	}
	return o
}

// FHIR type constants for type inference.
const (
	typeQuantity        = "Quantity"
	typeCoding          = "Coding"
	typeCodeableConcept = "CodeableConcept"
	typeReference       = "Reference"
	typePeriod          = "Period"
	typeIdentifier      = "Identifier"
	typeRange           = "Range"
	typeRatio           = "Ratio"
	typeAttachment      = "Attachment"
	typeHumanName       = "HumanName"
	typeAddress         = "Address"
	typeContactPoint    = "ContactPoint"
	typeAnnotation      = "Annotation"
	typeObject          = "Object"
)

// Type returns the FHIR type of this object.
// Checks explicit type (from polymorphic resolution), then resourceType, then infers from structure.
//
// The answer is kept: an object's data does not change, and navigation asks for
// the type of every object it passes — for an inferred type that means the
// structural checks below, each of which scans the object.
func (o *ObjectValue) Type() string {
	// A type given when the object was read, or one already worked out
	if o.typeName != "" {
		return o.typeName
	}

	// Kept only where no other goroutine reads the object; a shared one works
	// it out each time rather than write to it.
	typeName := o.readType()
	if o.keeps() {
		o.typeName = typeName
	}
	return typeName
}

// readType reads the object once and answers what it is.
//
// A resource says so in a resourceType field, and anything else is inferred
// from the fields it carries. Both were read separately, which meant scanning
// the object twice for everything that is not a resource — and a navigation
// passes far more elements than resources.
func (o *ObjectValue) readType() string {
	summary, resourceType := o.fieldSummary()
	if resourceType != "" {
		return resourceType
	}
	return summary.inferType()
}

// fields is which of the fields that distinguish a complex type the object
// carries, and of what kind. The set is small and fixed, so membership is a bit
// in a word rather than a map an inference would have to allocate.
type fields struct {
	present    uint32
	valueKind  jsonparser.ValueType
	givenKind  jsonparser.ValueType
	codingKind jsonparser.ValueType
}

// The fields the inference rules ask about.
const (
	fieldValue uint32 = 1 << iota
	fieldUnit
	fieldCode
	fieldSystem
	fieldCoding
	fieldReference
	fieldStart
	fieldEnd
	fieldLow
	fieldHigh
	fieldNumerator
	fieldDenominator
	fieldContentType
	fieldFamily
	fieldGiven
	fieldCity
	fieldPostalCode
	fieldUse
	fieldText
	fieldTime
	fieldAuthorReference
	fieldAuthorString
)

var inferenceFields = map[string]uint32{
	"value": fieldValue, "unit": fieldUnit, "code": fieldCode,
	"system": fieldSystem, "coding": fieldCoding, "reference": fieldReference,
	"start": fieldStart, "end": fieldEnd, "low": fieldLow, "high": fieldHigh,
	"numerator": fieldNumerator, "denominator": fieldDenominator,
	"contentType": fieldContentType, "family": fieldFamily, "given": fieldGiven,
	"city": fieldCity, "postalCode": fieldPostalCode, "use": fieldUse,
	"text": fieldText, "time": fieldTime,
	"authorReference": fieldAuthorReference, "authorString": fieldAuthorString,
}

func (f fields) has(field uint32) bool { return f.present&field != 0 }

// inferType attempts to infer the FHIR type from the object's structure.
//
// The shape of a complex type is decided by which fields it carries and of what
// kind, so the object is read once into a summary of that and the rules below
// consult the summary. Asking the object one field at a time meant a scan per
// question, a dozen of them per object, which navigation over a Bundle pays for
// every element it passes.
func (f fields) inferType() string {
	if t := f.quantityType(); t != "" {
		return t
	}
	if t := f.codingType(); t != "" {
		return t
	}
	if t := f.complexType(); t != "" {
		return t
	}
	return typeObject
}

// fieldSummary reads the object once, recording the fields the rules ask about.
func (o *ObjectValue) fieldSummary() (summary fields, resourceType string) {
	//nolint:errcheck // The only error is errFieldsFound, which ends the scan
	jsonparser.ObjectEach(o.data, func(key, entry []byte, entryType jsonparser.ValueType, _ int) error {
		// A resource names its type in a string. A resourceType that is null,
		// a number or an object names nothing, and neither does an empty one,
		// so the object is read on as though the field were not there — which
		// is what looking the name up separately did, since that lookup failed
		// on anything but a string.
		if string(key) == "resourceType" && entryType == jsonparser.String {
			if name := decodeJSONString(entry); name != "" {
				// Nothing else the object carries can change the answer now,
				// so the scan is over. FHIR writes the field first, which is
				// what the separate lookup took advantage of and what this
				// keeps.
				resourceType = name
				return errFieldsFound
			}
		}

		// A field written as null or as {} is not there to tell the type by.
		field, ok := inferenceFields[string(key)]
		// A number outside JSON's grammar is read as null is (#238).
		if !ok || entryType == jsonparser.Null || entryType == jsonparser.Object && emptyObject(entry) ||
			entryType == jsonparser.Number && !jsonNumber(entry) {
			return nil
		}

		summary.present |= field
		switch field {
		case fieldValue:
			summary.valueKind = entryType
		case fieldGiven:
			summary.givenKind = entryType
		case fieldCoding:
			summary.codingKind = entryType
		}
		return nil
	})

	return summary, resourceType
}

// quantityType checks if the object is a Quantity type.
// The value must be numeric: an Identifier also carries "value" and "system",
// but its value is a string, and misreading it as a Quantity made
// identifier.ofType(Identifier) return nothing.
func (f fields) quantityType() string {
	if f.valueKind == jsonparser.Number {
		if f.has(fieldUnit) || f.has(fieldCode) || f.has(fieldSystem) {
			return typeQuantity
		}
	}
	return ""
}

// codingType checks if the object is a Coding type.
func (f fields) codingType() string {
	if f.has(fieldSystem) && f.has(fieldCode) && !f.has(fieldValue) {
		return typeCoding
	}
	return ""
}

// complexType checks for various FHIR complex types, in the order the rules
// have to be read: an object carrying the fields of two of them is the first
// one named here.
func (f fields) complexType() string {
	if t := f.codedOrReferencedType(); t != "" {
		return t
	}
	return f.namedPartyType()
}

// codedOrReferencedType covers the types built around a code, a reference or a
// pair of bounds.
func (f fields) codedOrReferencedType() string {
	switch {
	case f.codingKind == jsonparser.Array:
		return typeCodeableConcept
	case f.has(fieldReference):
		return typeReference
	case f.has(fieldStart) || f.has(fieldEnd):
		return typePeriod
	case f.has(fieldSystem) && f.valueKind == jsonparser.String:
		return typeIdentifier
	case f.has(fieldLow) || f.has(fieldHigh):
		return typeRange
	case f.has(fieldNumerator) || f.has(fieldDenominator):
		return typeRatio
	}
	return ""
}

// namedPartyType covers the types that describe a party or an attachment.
func (f fields) namedPartyType() string {
	switch {
	case f.has(fieldContentType):
		return typeAttachment
	case f.has(fieldFamily) || f.givenKind == jsonparser.Array:
		return typeHumanName
	case f.has(fieldCity) || f.has(fieldPostalCode):
		return typeAddress
	case f.has(fieldSystem) && f.has(fieldUse):
		return typeContactPoint
	case f.has(fieldText) && (f.has(fieldTime) || f.has(fieldAuthorReference) || f.has(fieldAuthorString)):
		return typeAnnotation
	}
	return ""
}

// Equal reports two objects whose children are equal, recursively, found by
// key wherever each object writes them: see equalJSON.
//
// Entre dos objetos, lo que = decide por su tipo manda sobre el JSON escrito:
// dos que se leen como cantidades son iguales como cantidades (misma unidad
// convertida, sin importar id, display ni orden de claves); dos cantidades más
// allá de la cota, de la misma unidad y el mismo valor leído, lo son también
// aunque = no responda (D1 de 027: siguen siendo duplicados); dos Money lo son
// por monto y moneda. El resto, por equalJSON.
func (o *ObjectValue) Equal(other Value) bool {
	if ov, ok := other.(*ObjectValue); ok {
		// Dos objetos con los mismos hijos lo son también como cantidades y
		// como Money, y la mayoría de los pares iguales lo son al byte
		return o.EqualElements(ov) || o.equalByType(ov)
	}
	// A FHIR Quantity against a quantity or a number answers as = does, so
	// that in, contains and union find it: 5 'mg' in Observation.value is
	// true where Observation.value = 5 'mg' is, as in fhirpath.js and the HL7
	// validator
	if q, ok, err := o.AsQuantity(); ok && err == nil {
		return q.Equal(other)
	}
	return false
}

// EqualElements compara dos objetos elemento por elemento, de forma recursiva,
// sin mirar el tipo como el que se leen. Es la primera mitad de Equal: 1 'g' y
// 1000 'mg' de FHIR son iguales para =, que los lee como cantidades, y aquí no,
// ni 1 'g' y uno con comparador, con id o con otro texto en unit. Un nombre que
// solo escribe null no es un elemento, y dos números que valen lo mismo son
// iguales.
//
// Es para quien aplica otra igualdad que la de FHIRPath a los valores de un
// modelo, como CQL, que compara sus tipos estructurados por sus elementos.
func (o *ObjectValue) EqualElements(other *ObjectValue) bool {
	return equalJSON(o.data, other.data)
}

// typedRead es lo que ObjectValue.Equal necesita saber de un objeto para
// compararlo por su tipo: se lee una vez, y la comparación de un objeto contra
// muchos (containsScan) no vuelve a leer el que se repite.
type typedRead struct {
	may        bool // puede ser cantidad o Money: mayBeQuantityOrMoney
	money      bool
	amount     []byte // el monto y la moneda de un Money: ver moneyFields
	currency   []byte
	quantity   Quantity // la cantidad, si se lee como tal
	isQuantity bool
	overflow   Quantity // la cantidad más allá de la cota, si lo es
	overflows  bool
}

// readTyped lee un objeto para compararlo por su tipo. Un objeto que no puede
// ser cantidad ni Money no se lee: costaría un análisis que casi ningún par
// necesita.
func (o *ObjectValue) readTyped() typedRead {
	var r typedRead
	if r.may = o.mayBeQuantityOrMoney(); !r.may {
		return r
	}
	if r.amount, r.currency, r.money = o.moneyFields(); r.money {
		return r
	}
	if q, ok, err := o.AsQuantity(); ok && err == nil {
		r.quantity, r.isQuantity = q, true
	} else {
		r.overflow, r.overflows = o.OverflowingQuantity()
	}
	return r
}

// equal compara dos lecturas en el sentido de ObjectValue.Equal: l es el
// objeto que recibe y r el otro. Dos Money, por monto y moneda; dos cantidades,
// como cantidades; dos que desbordan, por unidad y valor.
func (l typedRead) equal(r typedRead) bool {
	switch {
	case !l.may || !r.may:
		return false
	case l.money && r.money:
		return bytes.Equal(l.currency, r.currency) && sameAmount(l.amount, r.amount)
	case l.isQuantity && r.isQuantity:
		return l.quantity.Equal(r.quantity)
	case l.overflows && r.overflows:
		return l.overflow.Equal(r.overflow)
	}
	return false
}

// equalByType compara dos objetos por su tipo, sin mirar su JSON: ver Equal.
func (o *ObjectValue) equalByType(ov *ObjectValue) bool {
	l := o.readTyped()
	return l.may && l.equal(ov.readTyped())
}

// mayBeQuantityOrMoney descarta por sus bytes un objeto que no es ninguno de
// los dos: ambos tienen un "value" numérico entre sus claves. La primera etapa
// busca `"value"` seguido de dos puntos, que un bloque anidado o una cadena
// también pueden tener, y un escape que escriba una letra de la clave; la
// segunda decide, leyendo el "value" propio del objeto, como lo leen
// quantityValue y moneyFields.
func (o *ObjectValue) mayBeQuantityOrMoney() bool {
	number, _ := o.ownKeys()
	return number
}

// ownKeys responde las dos etapas: si el "value" propio del objeto es un
// número y si tiene una clave "currency" propia. Los bytes del objeto no
// cambian, así que un objeto que puede escribir lo que calcula de sí mismo
// (keeps) guarda la respuesta en kept y no vuelve a recorrerse; uno
// compartido solo se lee, y se lee entero cada vez.
func (o *ObjectValue) ownKeys() (number, hasCurrency bool) {
	if o.kept&keptOwnKeysRead != 0 {
		return o.kept&keptOwnValueNumber != 0, o.kept&keptOwnCurrency != 0
	}
	if o.mayHaveValueKey() {
		number, hasCurrency = o.readOwnKeys()
	}
	if o.keeps() {
		o.kept |= keptOwnKeysRead
		if number {
			o.kept |= keptOwnValueNumber
		}
		if hasCurrency {
			o.kept |= keptOwnCurrency
		}
	}
	return number, hasCurrency
}

// readOwnKeys lee en un solo recorrido del objeto si su "value" propio es un
// número y si tiene una clave "currency" propia, de cualquier tipo JSON. Solo
// se llama con un objeto que pasó mayHaveValueKey. Un recorrido de bytes que
// sigue la profundidad lo resuelve sin decodificar nada, que cuesta menos que
// el de jsonparser en un recurso largo; una clave propia con escape, o una
// forma que no se espera, lo pasa a jsonparser.Get.
func (o *ObjectValue) readOwnKeys() (number, hasCurrency bool) {
	var ok bool
	if number, hasCurrency, ok = scanOwnKeys(o.data); ok {
		return number, hasCurrency
	}
	return ownKeysByGet(o.data)
}

// ownKeysByGet lee las dos claves con jsonparser.Get, el lector de
// moneyFields y quantityValue, que decodifica las claves con escape y tiene su
// propia lectura del JSON mal formado.
func ownKeysByGet(data []byte) (number, hasCurrency bool) {
	value, dataType, _, err := jsonparser.Get(data, "value")
	number = err == nil && dataType == jsonparser.Number && jsonNumber(value)
	_, dataType, _, err = jsonparser.Get(data, "currency")
	hasCurrency = err == nil && dataType != jsonparser.NotExist
	return number, hasCurrency
}

// scanStops marca los bytes que scanOwnKeys mira: los de estructura y la
// comilla de una cadena.
var scanStops = [256]bool{'{': true, '}': true, '[': true, ']': true, '"': true}

// stringEndAt da el índice de la comilla que cierra la cadena que abre la de i,
// o -1. Se lee de a 8 bytes: quoteOrBackslash marca en una palabra los que
// son comilla o barra, y solo esos se miran uno a uno; una barra escapa el
// byte que sigue.
func stringEndAt(data []byte, i int) int {
	for j := i + 1; j < len(data); {
		if j+8 <= len(data) {
			m := quoteOrBackslash(binary.LittleEndian.Uint64(data[j:]))
			if m == 0 {
				j += 8
				continue
			}
			j += bits.TrailingZeros64(m) >> 3
		}
		switch data[j] {
		case '"':
			return j
		case '\\':
			j += 2
		default:
			j++
		}
	}
	return -1
}

// quoteOrBackslash marca con su bit alto los bytes de w que son '"' o '\\'.
// Un byte cero en w^c es uno igual a c, y (x-0x01…)&^x&0x80… marca el primero
// de ellos sin error: el préstamo de una resta solo puede marcar bytes más
// altos, y de esos no se usa ninguno.
func quoteOrBackslash(w uint64) uint64 {
	const ones, highs = 0x0101010101010101, 0x8080808080808080
	q := w ^ (ones * '"')
	b := w ^ (ones * '\\')
	return ((q-ones)&^q | (b-ones)&^b) & highs
}

// scanOwnKeys lee los bytes de un objeto y mira solo sus claves propias
// (profundidad 1). ok es falso si una de ellas lleva un escape o el objeto no
// tiene la forma esperada: la lectura decodificada decide entonces. Como
// jsonparser, el primer "value" es el que cuenta, y es clave toda cadena de la
// profundidad 1 a la que siguen, tras los espacios, dos puntos, haya o no una
// coma antes; una cadena sin dos puntos es un valor y se salta.
func scanOwnKeys(data []byte) (number, hasCurrency, ok bool) {
	var (
		r      ownKeys
		levels brackets
	)
	for i := 0; i < len(data); i++ {
		// Entre dos bytes que importan no hay nada que mirar
		for i < len(data) && !scanStops[data[i]] {
			i++
		}
		if i >= len(data) {
			break
		}
		switch data[i] {
		case '{', '[':
			if !levels.open(data[i]) {
				return false, false, false
			}
		case '}', ']':
			if !levels.close(data[i]) {
				return false, false, false
			}
		case '"':
			start := i
			end := stringEndAt(data, start)
			if end < 0 {
				return false, false, false
			}
			i = end
			if levels.depth != 1 {
				continue
			}
			key, at, isKey, valid := ownKeyAt(data, start, end)
			if !valid {
				return false, false, false
			}
			if !isKey {
				continue
			}
			if r.note(data, key, at) {
				return r.number, r.hasCurrency, true
			}
			i = at - 1
		}
	}
	return r.number, r.hasCurrency, true
}

// brackets son los niveles que scanOwnKeys tiene abiertos, con un bit por
// nivel: si es un arreglo.
type brackets struct {
	depth  int
	arrays uint64
}

// open abre un nivel. Más de 64 no caben en arrays: los lee jsonparser.
func (b *brackets) open(c byte) bool {
	if b.depth == 64 {
		return false
	}
	if c == '[' {
		b.arrays |= 1 << b.depth
	} else {
		b.arrays &^= 1 << b.depth
	}
	b.depth++
	return true
}

// close cierra un nivel, y es falso si no es el cierre de su apertura: no es
// la forma esperada, y jsonparser lo lee a su manera ({"x"]"value":1},
// {[{]"value":1}). Lo que sigue al cierre del objeto, y un objeto sin cerrar,
// no esconden claves de jsonparser.Get: a lo más sobra una comparación.
func (b *brackets) close(c byte) bool {
	b.depth--
	return b.depth >= 0 && (c == ']') == (b.arrays&(1<<b.depth) != 0)
}

// ownKeys es lo que scanOwnKeys halló hasta ahora.
type ownKeys struct {
	number, hasCurrency, seenValue bool
}

// note registra una clave propia con su valor en data[at:] y dice si ya se
// halló todo lo que se busca.
func (r *ownKeys) note(data, key []byte, at int) bool {
	switch string(key) {
	case "value":
		if !r.seenValue {
			r.seenValue, r.number = true, numberAt(data, at)
		}
	case "currency":
		r.hasCurrency = true
	}
	return r.seenValue && r.hasCurrency
}

// ownKeyAt lee la cadena que abre la comilla de i y cierra la de end: si le
// siguen dos puntos es una clave (isKey), con su texto y el índice donde
// empieza su valor; si no, es un valor. No es válida una clave con un escape,
// que la lectura decodificada resuelve.
func ownKeyAt(data []byte, i, end int) (key []byte, valueAt int, isKey, valid bool) {
	j := skipSpace(data, end+1)
	if j >= len(data) || data[j] != ':' {
		return nil, 0, false, true
	}
	key = data[i+1 : end]
	if bytes.IndexByte(key, '\\') >= 0 {
		return nil, 0, true, false
	}
	return key, skipSpace(data, j+1), true, true
}

// skipSpace da el índice del primer byte desde i que no es un espacio JSON.
func skipSpace(data []byte, i int) int {
	for i < len(data) && (data[i] == ' ' || data[i] == '\t' || data[i] == '\n' || data[i] == '\r') {
		i++
	}
	return i
}

// numberAt dice si en i empieza un número JSON.
func numberAt(data []byte, i int) bool {
	if i >= len(data) || data[i] != '-' && (data[i] < '0' || data[i] > '9') {
		return false
	}
	end := i
	for end < len(data) && !strings.ContainsRune(",}] \t\n\r", rune(data[end])) {
		end++
	}
	return jsonNumber(data[i:end])
}

// membersOfQuantity es lo que quantityMembers halla de los miembros propios que
// leen los lectores de cantidad y de Money.
type membersOfQuantity struct {
	// repeated: alguno de value, unit, code, system o currency aparece más de una
	// vez, con cualquier valor
	repeated bool
	// list: value, unit, code o system es una lista
	list bool
	// numberInList: "value" es una lista con un número entre sus elementos
	numberInList bool
}

// quantityMembers lee los miembros propios de un objeto y dice cuáles de
// value, unit, code, system y currency repite o escribe como lista. Los
// nombres con escape cuentan como el nombre que escriben. ok es falso si el
// objeto no se lee.
func (o *ObjectValue) quantityMembers() (m membersOfQuantity, ok bool) {
	var seen [5]bool
	err := jsonparser.ObjectEach(o.data, func(key, value []byte, dataType jsonparser.ValueType, _ int) error {
		var name int
		switch string(key) {
		case "value":
			name = 0
		case "unit":
			name = 1
		case "code":
			name = 2
		case "system":
			name = 3
		case "currency":
			name = 4
		default:
			return nil
		}
		if seen[name] {
			m.repeated = true
		}
		seen[name] = true
		if dataType != jsonparser.Array || name == 4 {
			return nil
		}
		m.list = true
		if name == 0 {
			//nolint:errcheck // ArrayEach solo falla en una lista mal formada, y el objeto ya la leyó
			jsonparser.ArrayEach(value, func(_ []byte, itemType jsonparser.ValueType, _ int, _ error) {
				if itemType == jsonparser.Number {
					m.numberInList = true
				}
			})
		}
		return nil
	})
	return m, err == nil
}

// mayHaveValueKey es la primera etapa de mayBeQuantityOrMoney, solo por bytes.
func (o *ObjectValue) mayHaveValueKey() bool {
	data := o.data
	// La búsqueda de la clave entera la hace un solo recorrido de bytes; cada
	// hallazgo se mira hasta los dos puntos. Se busca desde la v y la comilla
	// que abre se mira después: bytes.Index salta hasta el primer byte del
	// patrón, y en un JSON hay una comilla cada pocos bytes y pocas v
	for from := 0; ; {
		i := bytes.Index(data[from:], []byte(`value"`))
		if i < 0 {
			return hasValueLetterEscape(data)
		}
		if at := from + i; at == 0 || data[at-1] != '"' {
			from = at + 1
			continue
		}
		j := from + i + len(`value"`)
		for j < len(data) && (data[j] == ' ' || data[j] == '\t' || data[j] == '\n' || data[j] == '\r') {
			j++
		}
		if j < len(data) && data[j] == ':' {
			return true
		}
		from += i + 1
	}
}

// hasValueLetterEscape dice si los bytes tienen un escape \u00XX de una letra
// de "value" (v, a, l, u, e): JSON no escribe una letra de otra manera, así que
// un \" o un \n de un texto narrativo no pasa. Un \\u0076 (barra escapada y
// texto) también pasa, y la segunda etapa lo descarta.
func hasValueLetterEscape(data []byte) bool {
	for from := 0; ; {
		i := bytes.Index(data[from:], []byte(`\u00`))
		if i < 0 {
			return false
		}
		i += from
		if i+5 < len(data) {
			switch hi, lo := hexDigit(data[i+4]), hexDigit(data[i+5]); {
			case hi == 6 && (lo == 1 || lo == 5 || lo == 12), hi == 7 && (lo == 5 || lo == 6):
				return true
			}
		}
		from = i + 1
	}
}

// hexDigit es el valor de un dígito hexadecimal, o 255 si no lo es.
func hexDigit(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	}
	return 255
}

// Equivalent compares two objects child by child, each with the equivalence
// of its type, recursively: see equivalentJSON. Two Quantities compare as
// quantities, at any depth, as in the HL7 validator: a reference range whose
// low is 1 'g' is equivalent to one whose low is 1000 'mg'.
func (o *ObjectValue) Equivalent(other Value) bool {
	ov, ok := other.(*ObjectValue)
	if !ok {
		return false
	}
	if sameJSON(o.data, ov.data) {
		return true
	}
	if lq, ok := o.typedQuantity(); ok {
		if rq, ok := ov.typedQuantity(); ok {
			return lq.Equivalent(rq)
		}
	}
	return equivalentJSON(o.data, ov.data)
}

// mayHoldQuantity es el filtro barato antes de leer un objeto como cantidad: un
// objeto sin la clave "value" escrita tal cual y sin el escape de una de sus
// letras no puede tener un value, porque una clave puede escribirse con un
// escape (RFC 8259: "\u0076alue" es "value"). Una comilla escapada de un texto
// narrativo no cuenta: ver hasValueLetterEscape.
func mayHoldQuantity(data []byte) bool {
	return bytes.Contains(data, []byte(`"value"`)) || hasValueLetterEscape(data)
}

// typedQuantity is the System.Quantity of an object whose type is Quantity or
// one of its profiles, as a model gives it or its unit, code or system tells
// it. An object of no known type is not one here: nested in a complex value,
// an adjudication would compare by its value alone.
func (o *ObjectValue) typedQuantity() (Quantity, bool) {
	if !mayHoldQuantity(o.data) || !quantityTypes[o.Type()] {
		return Quantity{}, false
	}
	q, ok, err := o.AsQuantity()
	return q, ok && err == nil
}

// String returns the JSON representation.
func (o *ObjectValue) String() string {
	return nullBadNumbers(o.data)
}

// IsEmpty returns false for object values.
func (o *ObjectValue) IsEmpty() bool {
	return false
}

// Data returns the raw JSON data. The bytes are shared, not copied, and must
// not be modified: objects read out of them, caches and equality indexes
// keep what they read.
func (o *ObjectValue) Data() []byte {
	return o.data
}

// Get retrieves a field value, caching the result.
func (o *ObjectValue) Get(field string) (Value, bool) {
	// Check cache first
	if v, ok := o.fields[field]; ok {
		return v, true
	}

	// Parse from JSON
	value, dataType, _, err := jsonparser.Get(o.data, field)
	if err != nil {
		return nil, false
	}

	// A field written as null is not there.
	v := jsonValueToFHIRValue(value, dataType)
	if v == nil {
		return nil, false
	}

	// Keep it where no other goroutine reads the object. What it reads is
	// new, so it is private either way.
	o.adoptAt(v, field, -1)
	if o.keeps() {
		if o.fields == nil {
			o.fields = make(map[string]Value, 4)
		}
		o.fields[field] = v
	}

	return v, true
}

// GetCollection retrieves a field as a Collection.
// If the field is an array, returns all elements.
// If the field is a single value, returns a singleton collection.
//
// When caching is on, the result is kept, so reading the same field again — a
// second expression over the same document, or a second mention of the field in
// one expression — costs a map lookup rather than another scan of the object.
// The objects read out of the field cache in turn, so the saving compounds down
// a path: the invariants of one resource share the whole of what they navigate.
//
// The collection handed back cannot grow into the cached one: it is capped at
// its length, so appending to it copies. Its values are immutable.
func (o *ObjectValue) GetCollection(field string) Collection {
	return o.cachedCollection(fieldKey{field: field}, func() Collection {
		return o.fieldCollection(field, "")
	})
}

// adopt records what was just read out of the object: the value, or the
// element of a primitive, is private, since nothing else holds it, and was
// read out of this object, which is where it sits. See Location.
func (o *ObjectValue) adopt(value Value) {
	if obj, ok := ElementOf(value); ok {
		obj.private = true
		obj.parent = o
	}
}

// adoptAt adopts a value read from the given field of the object, at the
// given index of it, -1 when the field is not an array, and records where.
func (o *ObjectValue) adoptAt(value Value, field string, index int) {
	if obj, ok := ElementOf(value); ok {
		obj.private = true
		obj.parent = o
		obj.place(field, index)
	}
}

// adoptAll adopts each value of a collection just read out of the object.
func (o *ObjectValue) adoptAll(col Collection) {
	for _, value := range col {
		o.adopt(value)
	}
}

// fieldKey identifies a field together with the way it was read: the same field
// parsed under a type hint is not the same collection, and a name whose type
// was read off its spelling is different again, and so is a choice element
// looked up by its base name. A struct rather than a composed string, so that a
// lookup costs nothing to build.
type fieldKey struct {
	field    string
	fhirType string
	parsedAs bool
	choice   bool
}

// cachedCollection answers a field from the cache when caching is on, and
// builds it otherwise.
//
// The objects in a cached collection cache in turn: what one expression
// navigated is what the next one starts from.
func (o *ObjectValue) cachedCollection(key fieldKey, build func() Collection) Collection {
	if !o.caching {
		// What was just read is created by the read and belongs to whoever
		// reads this object, even when this object is shared.
		col := build()
		o.adoptAll(col)
		return col
	}

	if col, ok := o.collections[key]; ok {
		return col[:len(col):len(col)]
	}

	col := build()
	for _, value := range col {
		// A primitive's element is read through as an object is, so it keeps
		// what it reads as well.
		if child, ok := ElementOf(value); ok {
			child.caching = true
			child.private = true
			child.parent = o
		}
	}

	if o.collections == nil {
		o.collections = make(map[fieldKey]Collection, 4)
	}
	o.collections[key] = col

	return col[:len(col):len(col)]
}

// fieldCollection reads a field together with the FHIR element stored under the
// same name prefixed with an underscore, which is how FHIR serializes a
// primitive that carries extensions or an id.
//
//	"birthDate": "1974-12-25",
//	"_birthDate": {"extension": [{"url": ".../patient-birthTime", ...}]}
//
// The two are one element, and the pairing is positional when both are arrays:
//
//	"given": [null, "James"],
//	"_given": [{"extension": [...]}]
//
// A null in the value array is a position that has extensions but no value —
// exactly what a data-absent-reason records. It is still an item of the
// collection, so it is kept as its element alone, and hasValue() answers false
// for it. Positions with neither a value nor an element are dropped.
func (o *ObjectValue) fieldCollection(field, fhirType string) Collection {
	value, element := o.readField(field)
	return pairedCollection(field, value, element, fhirType)
}

// pairedCollection is the collection a field holds, from its value and the
// element beside it, as fieldCollection describes.
//
// Each item records the field it was read from and its index there, which is
// all Location needs of it.
func pairedCollection(field string, value, element jsonField, fhirType string) Collection {
	if value.missing() && element.missing() {
		return Collection{}
	}

	// A single value, with or without its element beside it
	if !value.isArray() && !element.isArray() {
		elementValue := elementBeside(element)
		result := pairValueWithElement(value, elementValue, fhirType)
		for _, v := range result {
			placePaired(v, elementValue, field, 0, value, element)
		}
		return result
	}

	values := positionalEntries(value)
	elements := positionalEntries(element)

	length := len(values)
	if len(elements) > length {
		length = len(elements)
	}

	result := make(Collection, 0, length)
	for i := 0; i < length; i++ {
		var elementValue *ObjectValue
		if i < len(elements) {
			elementValue = elementBeside(elements[i])
		}

		var entry jsonField
		if i < len(values) {
			entry = values[i]
		}

		for _, v := range pairValueWithElement(entry, elementValue, fhirType) {
			placePaired(v, elementValue, field, i, value, element)
			result = append(result, v)
		}
	}

	return result
}

// elementBeside is the element written beside a primitive, or nil when
// there is none. One written as an empty object is still an element: beside a
// null it is the item, as it is in the HL7 validator; see HoldsNoValue.
func elementBeside(element jsonField) *ObjectValue {
	if !element.found || element.dataType != jsonparser.Object {
		return nil
	}
	return NewObjectValue(element.data)
}

// Valueless reports the element of a primitive written with no value: an
// item of its collection, which navigation reaches, but one whose value is
// null, as the HL7 validator reads it. Where a value is wanted, in a Boolean
// reading, an operator or a String function, it is empty: Patient.active or
// false is empty on "_active": {}, not true.
//
// One a caller builds itself is one too: NewObjectValueWithType of a
// primitive's type marks it, since a primitive with a value is read as its
// value and an object of a primitive's type is only ever the element standing
// for one with none. Evaluated as the root, it keeps the mark, and answers as
// navigation does: hasValue() false, and ele-1 failing on "_family":
// {"id": "x"}. The element beside a primitive that has a value is not marked:
// it is no item.
func (o *ObjectValue) Valueless() bool { return o.role&roleValueless != 0 }

// objectRole is what sets an object apart from the others, as flags; see
// ObjectValue.role.
type objectRole uint8

const (
	roleRoot objectRole = 1 << iota
	roleValueless
)

// keptState es ObjectValue.kept: en los bits bajos, la cuenta de lecturas de
// campos; encima, la respuesta de ownKeys.
type keptState uint8

const (
	// keptReads guarda la cuenta de lecturas de campos, o unindexed.
	keptReads keptState = 0b11
	// unindexed marca, en keptReads, un objeto cuyos campos no se pueden
	// indexar, para no volver a intentarlo.
	unindexed keptState = 0b11
	// Lo que ownKeys leyó de las claves propias, en un objeto que lo guarda:
	// que ya se leyó, que el "value" es un número y que hay "currency".
	keptOwnKeysRead    keptState = 1 << 2
	keptOwnValueNumber keptState = 1 << 3
	keptOwnCurrency    keptState = 1 << 4
)

// reads es cuántas veces se leyó un campo recorriendo el objeto, o unindexed.
func (o *ObjectValue) reads() keptState { return o.kept & keptReads }

// setReads guarda la cuenta de lecturas de campos, o unindexed, sin tocar lo
// demás que guarda kept.
func (o *ObjectValue) setReads(n keptState) { o.kept = o.kept&^keptReads | n }

// isPrimitiveTypeName reports a type name that names a FHIR primitive, as a
// model or a caller may write it: string, FHIR.string, or the System type R4
// declares for Resource.id, http://hl7.org/fhirpath/System.String.
func isPrimitiveTypeName(typeName string) bool {
	typeName = strings.TrimPrefix(typeName, "FHIR.")
	if system, ok := strings.CutPrefix(typeName, systemTypePrefix); ok {
		typeName = system
	}
	return fhirPrimitives[lowerFirst(typeName)]
}

// HoldsNoValue reports an object under which nothing holds a value: an
// element written as {}, as {"extension": [{}]}, or a resource written with
// nothing but its resourceType. ele-1, which every element inherits, says
// "All FHIR elements must have a @value or children", and such an element has
// neither. It is still an item of its collection, as it is in the HL7
// validator, which reads it as there for every function but exists() and
// empty(): those answer as though it were not.
func HoldsNoValue(v Value) bool {
	o, ok := v.(*ObjectValue)
	return ok && holdsNoValue(o.data, jsonparser.Object)
}

// holdsNoValue reports a JSON value under which nothing holds a value: a null,
// an object whose members hold none, an array whose items hold none. A
// string, even an empty one, a number and a boolean are values. A
// resourceType names the resource, and is no child of it.
func holdsNoValue(data []byte, dataType jsonparser.ValueType) bool {
	switch dataType {
	case jsonparser.Null:
		return true
	case jsonparser.Object, jsonparser.Array:
		noValue, _ := holdsNoValueAt(data, skipJSONSpace(data, 0))
		return noValue
	}
	return false
}

// holdsNoValueAt reads the JSON value that starts at offset, and reports
// whether nothing under it holds a value and, when nothing does, where it
// ends. It stops at the first value it meets: an object or array is read only
// up to there, where finding its members first, as ObjectEach does, would read
// it all, and exists() on a Bundle whose entries come before its type would
// cost the whole Bundle each time. A value that does not parse is not known
// to hold nothing.
func holdsNoValueAt(data []byte, offset int) (noValue bool, end int) {
	if offset >= len(data) {
		return false, 0
	}
	switch data[offset] {
	case 'n':
		if !bytes.HasPrefix(data[offset:], []byte("null")) {
			return false, 0
		}
		return true, offset + len("null")

	case '[':
		return arrayHoldsNoValueAt(data, offset)
	case '{':
		return objectHoldsNoValueAt(data, offset)
	}
	// A number outside JSON's grammar reads as null does (#238)
	if startsNumber[data[offset]] {
		if end := tokenEnd(data, offset); !jsonNumber(data[offset:end]) {
			return true, end
		}
	}
	return false, 0
}

// arrayHoldsNoValueAt is holdsNoValueAt for the array that starts at offset.
func arrayHoldsNoValueAt(data []byte, offset int) (noValue bool, end int) {
	offset = skipJSONSpace(data, offset+1)
	if offset < len(data) && data[offset] == ']' {
		return true, offset + 1
	}
	for offset < len(data) {
		noValue, end := holdsNoValueAt(data, offset)
		if !noValue {
			return false, 0
		}
		offset = skipJSONSpace(data, end)
		switch {
		case offset < len(data) && data[offset] == ',':
			offset = skipJSONSpace(data, offset+1)
		case offset < len(data) && data[offset] == ']':
			return true, offset + 1
		default:
			return false, 0
		}
	}
	return false, 0
}

// objectHoldsNoValueAt is holdsNoValueAt for the object that starts at offset.
func objectHoldsNoValueAt(data []byte, offset int) (noValue bool, end int) {
	offset = skipJSONSpace(data, offset+1)
	if offset < len(data) && data[offset] == '}' {
		return true, offset + 1
	}
	for offset < len(data) && data[offset] == '"' {
		key, valueAt, ok := objectKey(data, offset)
		if !ok {
			return false, 0
		}
		offset = valueAt

		if string(key) == "resourceType" {
			_, _, skipped, err := jsonparser.Get(data[offset:])
			if err != nil {
				return false, 0
			}
			offset += skipped
		} else {
			noValue, end := holdsNoValueAt(data, offset)
			if !noValue {
				return false, 0
			}
			offset = end
		}

		offset = skipJSONSpace(data, offset)
		switch {
		case offset < len(data) && data[offset] == ',':
			offset = skipJSONSpace(data, offset+1)
		case offset < len(data) && data[offset] == '}':
			return true, offset + 1
		default:
			return false, 0
		}
	}
	return false, 0
}

// objectKey reads the member key that starts at offset, unescaped, and
// returns it with the offset of the member's value.
func objectKey(data []byte, offset int) (key []byte, valueAt int, ok bool) {
	keyEnd := stringEnd(data, offset)
	if keyEnd < 0 {
		return nil, 0, false
	}
	key = data[offset+1 : keyEnd-1]
	// A key written with escapes is read as what they spell
	if bytes.IndexByte(key, '\\') >= 0 {
		unescaped, err := jsonparser.Unescape(key, nil)
		if err != nil {
			return nil, 0, false
		}
		key = unescaped
	}
	offset = skipJSONSpace(data, keyEnd)
	if offset >= len(data) || data[offset] != ':' {
		return nil, 0, false
	}
	return key, skipJSONSpace(data, offset+1), true
}

// stringEnd returns the offset just past the JSON string that starts at
// offset, or -1 when it does not close.
func stringEnd(data []byte, offset int) int {
	for i := offset + 1; i < len(data); i++ {
		switch data[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return -1
}

// skipJSONSpace returns the offset of the first byte from offset on that is
// not JSON whitespace.
func skipJSONSpace(data []byte, offset int) int {
	for offset < len(data) && isJSONSpace(data[offset]) {
		offset++
	}
	return offset
}

// emptyObject reports whether a JSON object has no members.
func emptyObject(data []byte) bool {
	for _, c := range data {
		if c != '{' && c != '}' && !isJSONSpace(c) {
			return false
		}
	}
	return true
}

// placePaired records where an item of a paired field sits: in the field, at
// index i when the array its object was read from — the value's, or the
// element's beside it — is one.
func placePaired(v Value, elementValue *ObjectValue, field string, i int, value, element jsonField) {
	obj, ok := ElementOf(v)
	if !ok {
		return
	}
	inArray := value.isArray()
	if obj == elementValue {
		inArray = element.isArray()
	}
	if !inArray {
		i = -1
	}
	obj.place(field, i)
}

// place records the field the object was read from and its index there, -1
// when the field is not an array. An index past what position holds is left
// to Location to find.
func (o *ObjectValue) place(field string, index int) {
	if index >= math.MaxInt32 {
		return
	}
	o.field = field
	o.position = int32(index + 1) //nolint:gosec // below MaxInt32, checked above
}

// errFieldsFound stops a scan that has nothing left to look for. jsonparser
// ends ObjectEach when the callback returns an error, and this one is never
// reported.
var errFieldsFound = errors.New("fields found")

// readField finds a field and the element stored beside it in one pass over the
// object.
//
// Looking each of them up separately means scanning the object twice, and
// naming the element means building the string "_" + field on every access.
// Both are paid per field of every element an expression walks over, which over
// a Bundle is the greater part of the work.
func (o *ObjectValue) readField(field string) (value, element jsonField) {
	if o.index != nil {
		return o.lookup(field)
	}

	// A field read scans the object to its end: the element beside a value is
	// rarely there, and only finding both stops early. An object read more
	// than once — a resource every constraint reads, an element whose fields
	// an expression compares — is therefore scanned whole each time, and
	// indexing it on the second read answers every read after that without
	// scanning. An object read once, as most are, pays nothing for it. Only an
	// object one goroutine reads is indexed, since indexing writes to it.
	if o.keeps() && o.reads() != unindexed {
		if o.reads() > 0 {
			o.buildIndex()
			if o.index != nil {
				return o.lookup(field)
			}
			o.setReads(unindexed)
		} else {
			o.setReads(1)
		}
	}

	//nolint:errcheck // The only error is errFieldsFound, which ends the scan
	jsonparser.ObjectEach(o.data, func(key, entry []byte, entryType jsonparser.ValueType, _ int) error {
		switch {
		// A repeated key is not valid JSON to rely on, but if one appears the
		// first occurrence is what jsonparser.Get would have returned.
		case !value.found && string(key) == field:
			value = jsonField{data: entry, dataType: entryType, found: true}
		case !element.found && len(key) > 1 && key[0] == '_' && string(key[1:]) == field:
			element = jsonField{data: entry, dataType: entryType, found: true}
		default:
			return nil
		}

		if value.found && element.found {
			return errFieldsFound
		}
		return nil
	})

	return value, element
}

// indexedField is a field of an object as its index keeps it: where its key
// and value lie in the object's JSON, rather than the slices themselves, which
// would take three times the room for every field of every indexed object.
type indexedField struct {
	keyStart, keyEnd     uint32
	valueStart, valueEnd uint32
	dataType             jsonparser.ValueType
}

// buildIndex reads every field of the object once, keeping where each is.
func (o *ObjectValue) buildIndex() {
	// Offsets are kept in 32 bits; an object too large for them is read by
	// scanning, as it always was.
	if uint64(len(o.data)) > math.MaxUint32 {
		return
	}

	index := make([]indexedField, 0, 8)
	base := cap(o.data)
	unindexable := false
	//nolint:errcheck // ObjectEach only returns errors for non-objects; o.data is always a valid object
	jsonparser.ObjectEach(o.data, func(key, entry []byte, entryType jsonparser.ValueType, end int) error {
		// A key written with escapes is handed over unescaped, from a buffer of
		// its own, and is then not where its capacity says. FHIR does not
		// write one, but an object that does is read by scanning.
		keyStart := base - cap(key)
		if keyStart < 0 || keyStart+len(key) > len(o.data) || !bytes.Equal(o.data[keyStart:keyStart+len(key)], key) {
			unindexable = true
			return errFieldsFound
		}

		// A key is a slice of o.data, so its offset follows from its capacity,
		// as above. A value is handed over capped at its length, so its offset
		// follows from where it ends instead: end is past it, and past the
		// closing quote of a string, which the value leaves out.
		valueEnd := end
		if entryType == jsonparser.String {
			valueEnd--
		}
		index = append(index, indexedField{
			keyStart:   uint32(keyStart),              //nolint:gosec // within len(o.data), checked above
			keyEnd:     uint32(keyStart + len(key)),   //nolint:gosec // within len(o.data), checked above
			valueStart: uint32(valueEnd - len(entry)), //nolint:gosec // within len(o.data), checked above
			valueEnd:   uint32(valueEnd),              //nolint:gosec // within len(o.data), checked above
			dataType:   entryType,
		})
		return nil
	})
	if unindexable {
		return
	}
	o.index = index
}

// lookup answers readField from the index, the first occurrence of a repeated
// key as a scan would.
func (o *ObjectValue) lookup(field string) (value, element jsonField) {
	for i := range o.index {
		f := &o.index[i]
		key := o.data[f.keyStart:f.keyEnd]
		switch {
		case !value.found && string(key) == field:
			value = jsonField{data: o.data[f.valueStart:f.valueEnd:f.valueEnd], dataType: f.dataType, found: true}
		case !element.found && len(key) == len(field)+1 && key[0] == '_' && string(key[1:]) == field:
			element = jsonField{data: o.data[f.valueStart:f.valueEnd:f.valueEnd], dataType: f.dataType, found: true}
		}
	}
	return value, element
}

// jsonField is a field as it was found in the object, or the absence of one.
// The zero value is absent, which is what readField starts from.
type jsonField struct {
	data     []byte
	dataType jsonparser.ValueType
	found    bool
}

// missing reports that the field was not in the object.
func (f jsonField) missing() bool { return !f.found }

// isArray reports that the field holds a JSON array.
func (f jsonField) isArray() bool { return f.dataType == jsonparser.Array }

// pairValueWithElement turns one value and its element into the item, or items,
// they stand for: the value carrying the element, the element alone when there
// is no value, or nothing when there is neither.
func pairValueWithElement(value jsonField, element *ObjectValue, fhirType string) Collection {
	if value.noValue() {
		if element == nil {
			return Collection{}
		}
		// It stands for the primitive, and is of its type, as in the HL7
		// validator: "_active" with only a data-absent-reason is a boolean,
		// which ofType(boolean) keeps. The type is the one the model declares
		// for the field, or the one a choice element's name tells; without
		// either there is none to give.
		element.role |= roleValueless
		if primitiveType := primitiveTypeOf(fhirType); primitiveType != "" {
			element.typeName = primitiveType
		}
		return Collection{element}
	}

	parsed := jsonValueToFHIRValueWithType(value.data, value.dataType, fhirType)
	if parsed == nil {
		return Collection{}
	}
	if element != nil {
		// The element has no type of its own; it is the primitive's, which
		// its fields are read beneath and ordered by: _effectiveDateTime is
		// a dateTime's, whose definition lists id, extension, value. One read
		// as a System type, as R4 types Resource.id System.String, is FHIR's
		// primitive of that kind, string, whose definition lists the same.
		if _, primitive := SystemValue(parsed); primitive {
			t := parsed.Type()
			if IsSystemTypeName(t) {
				t = lowerFirst(t)
			}
			element.typeName = t
		}
		parsed = withElement(parsed, element)
	}
	return Collection{parsed}
}

// positionalEntries lists a JSON array's entries in order, preserving nulls so
// that a position with extensions but no value can be told from an absent one.
func positionalEntries(field jsonField) []jsonField {
	if field.missing() {
		return nil
	}
	if !field.isArray() {
		return []jsonField{field}
	}

	var entries []jsonField
	//nolint:errcheck // ArrayEach only errors on non-arrays, and this is one
	jsonparser.ArrayEach(field.data, func(entry []byte, entryType jsonparser.ValueType, _ int, _ error) {
		entries = append(entries, jsonField{data: entry, dataType: entryType, found: true})
	})
	return entries
}

// withElement returns the value carrying the given element, for the primitive
// types that can hold one. Anything else is returned unchanged: a complex type
// already holds its extensions among its own fields.
func withElement(value Value, element *ObjectValue) Value {
	switch v := value.(type) {
	case String:
		return v.WithElement(element)
	case Boolean:
		return v.WithElement(element)
	case Integer:
		return v.WithElement(element)
	case Decimal:
		return v.WithElement(element)
	case Date:
		return v.WithElement(element)
	case DateTime:
		return v.WithElement(element)
	case Time:
		return v.WithElement(element)
	}
	return value
}

// Keys returns all field names in the object.
func (o *ObjectValue) Keys() []string {
	var keys []string
	//nolint:errcheck // ObjectEach only returns errors for non-objects; o.data is always a valid object
	jsonparser.ObjectEach(o.data, func(key []byte, _ []byte, _ jsonparser.ValueType, _ int) error {
		keys = append(keys, string(key))
		return nil
	})
	return keys
}

// isOwnResourceType reports whether a field is the object's own
// resourceType, which is how JSON says which resource the object is rather
// than an element of it: no StructureDefinition lists it, and the HL7
// validator skips it when it reads a resource's children. It is not a child,
// though navigation can still read it by name.
//
// Only a resource's is: an element may have a field of that name, as R4's
// ExampleScenario.instance.resourceType, a code naming the type of the
// instance it describes. A resource is the type its resourceType names; that
// element is a BackboneElement, as a model types it. Only an object holding
// such a key is asked, which is a resource or that element.
func (o *ObjectValue) isOwnResourceType(key, value []byte, dataType jsonparser.ValueType) bool {
	if string(key) != "resourceType" || dataType != jsonparser.String {
		return false
	}
	// Compared as written, which allocates nothing, unless it is escaped.
	if bytes.IndexByte(value, '\\') < 0 {
		return o.Type() == string(value)
	}
	return o.Type() == decodeJSONString(value)
}

// Children returns a collection of all child values.
func (o *ObjectValue) Children() Collection {
	var result Collection
	//nolint:errcheck // ObjectEach only returns errors for non-objects; o.data is always a valid object
	jsonparser.ObjectEach(o.data, func(key []byte, value []byte, dataType jsonparser.ValueType, _ int) error {
		if o.isOwnResourceType(key, value, dataType) {
			return nil
		}
		if dataType == jsonparser.Array {
			result = append(result, jsonArrayToCollection(value)...)
		} else {
			v := jsonValueToFHIRValue(value, dataType)
			if v != nil {
				result = append(result, v)
			}
		}
		return nil
	})
	o.adoptAll(result)
	return result
}

// ElementTypeResolver resolves a FHIR element path to its type, e.g.
// "Observation.subject" to "Reference". It is the single slice of the engine's
// FHIR model that type-aware child navigation needs, declared here so that this
// package stays independent of the evaluator.
type ElementTypeResolver interface {
	TypeOf(path string) string
}

// TypedChild is a child value together with the FHIR path it was reached by, so
// that a recursive walk (descendants()) can keep resolving types as it descends.
type TypedChild struct {
	Value Value
	Path  string
}

// TypedChildren returns the object's children with their FHIR types resolved
// through res, which makes the model — not structural inference — decide what
// each child is. A child whose type the model does not know falls back to
// inference, exactly like [ObjectValue.Children].
//
// basePath is this object's FHIR path (e.g. "Observation.component"); it may be
// empty, in which case only the object's own type is used to resolve children.
func (o *ObjectValue) TypedChildren(basePath string, res ElementTypeResolver) []TypedChild {
	// A primitive and the element FHIR writes beside it under _name are one
	// child, read together as navigation reads them, not two: birthDate carries
	// the id and extensions of _birthDate, and _birthDate is not a node of its
	// own. A name held only as an element is still a child.
	//
	// Most objects have no such element, and are read field by field as they
	// stand; only one that does is read again to pair its fields.
	//
	// With a model that knows the order a definition lists its children in,
	// they are returned in that order, which the JSON does not keep.
	definition := o.definitionOrder(basePath, res)

	if children, unpaired := o.unpairedChildren(basePath, res); unpaired {
		return inDefinitionOrder(children, definition)
	}

	fields := o.pairedFields()
	result := make([]TypedChild, 0, len(fields))
	for i := range fields {
		result = o.appendPairedChild(result, &fields[i], basePath, res)
	}
	return inDefinitionOrder(result, definition)
}

// ElementOrderResolver is implemented by a model that knows the order an
// element's definition lists its children in: for "Reference", "id",
// "extension", "reference", "type", "identifier", "display"; a choice element
// by its name with [x], "value[x]". The path is a type name or an element's
// path, as TypeOf takes it. It returns nil for a path it does not know.
//
// The specification leaves the order of children() and descendants()
// undefined, and allows "the logical order implied by the object model",
// which is the order the HL7 validator returns them in. A model that does not
// implement it leaves them in the order the JSON writes them.
type ElementOrderResolver interface {
	ChildElements(path string) []string
}

// definitionOrder is the order the object's definition lists its children
// in, or nil when res does not order children or does not know the object,
// which leaves them as the JSON writes them.
//
// The path it was reached by is asked first: a backbone element is defined
// there, "Observation.component", and its type, BackboneElement, lists only
// what every backbone element has. A path defined elsewhere, as R4's
// Questionnaire.item.item is by Questionnaire.item, is asked as the model
// resolves it. Then the type the path declares, which is how the element FHIR
// writes beside a primitive, _birthDate, is known: "date" lists id,
// extension, value. Last the object's own type, a resource's or one a model
// gave it.
func (o *ObjectValue) definitionOrder(basePath string, res ElementTypeResolver) []string {
	order, ok := res.(ElementOrderResolver)
	if !ok {
		return nil
	}
	if basePath != "" {
		if names := order.ChildElements(basePath); names != nil {
			return names
		}
		if resolver, ok := res.(interface{ ResolvePath(string) string }); ok {
			if resolved := resolver.ResolvePath(basePath); resolved != basePath {
				if names := order.ChildElements(resolved); names != nil {
					return names
				}
			}
		}
		// A path typed Resource, Bundle.entry.resource or contained, holds a
		// resource of its own type, which Resource's definition does not
		// list the fields of.
		if declared := res.TypeOf(basePath); declared != "" && !IsAbstractResourceType(declared) {
			if names := order.ChildElements(declared); names != nil {
				return names
			}
		}
	}
	if t := o.Type(); o.knownType(t, res) {
		return order.ChildElements(t)
	}
	return nil
}

// knownType reports whether the object's type is one it was given rather
// than one guessed from the shape of its fields, which a Quantity's shape at
// a path no definition lists cannot confirm: one a model placed it at, a
// resource's, named by resourceType, or a primitive's, which an element FHIR
// writes beside one takes from it and no guess ever names.
func (o *ObjectValue) knownType(t string, res ElementTypeResolver) bool {
	switch {
	case t == "" || t == typeObject:
		return false
	case o.elementPath != "", t[0] >= 'a' && t[0] <= 'z':
		return true
	}
	resources, ok := res.(interface{ IsResource(string) bool })
	return ok && resources.IsResource(t)
}

// inDefinitionOrder returns children in the order definition lists the
// fields they were read from, which the last step of each child's path names.
// Children of one field keep their order, an array's, and so do fields the
// definition does not list, after the rest. Children already in that order,
// as a producer that writes the definition's order leaves them, are returned
// as they are.
func inDefinitionOrder(children []TypedChild, definition []string) []TypedChild {
	if definition == nil || len(children) < 2 {
		return children
	}

	// Most producers write the definition's order, so that is checked first,
	// and costs no allocation.
	sorted, previous := true, -1
	for i := range children {
		position := definitionPosition(fieldName(children[i].Path), definition)
		if position < previous {
			sorted = false
			break
		}
		previous = position
	}
	if sorted {
		return children
	}

	// One allocation: each child with its position, sorted stably, written
	// back over the slice, which the read made and nothing else holds.
	positioned := make([]positionedChild, len(children))
	for i := range children {
		positioned[i] = positionedChild{definitionPosition(fieldName(children[i].Path), definition), children[i]}
	}
	slices.SortStableFunc(positioned, func(a, b positionedChild) int { return a.position - b.position })
	for i := range positioned {
		children[i] = positioned[i].child
	}
	return children
}

// positionedChild is a child with where its field sits in the definition.
type positionedChild struct {
	position int
	child    TypedChild
}

// fieldName is the field a child was read from: the last step of its path.
func fieldName(path string) string {
	if i := strings.LastIndexByte(path, '.'); i >= 0 {
		return path[i+1:]
	}
	return path
}

// definitionPosition is where a field sits in the definition: the element of
// its name, or the choice element its name is a variant of, valueQuantity of
// value[x]; after every element the definition lists when it lists none.
func definitionPosition(name string, definition []string) int {
	for i, element := range definition {
		if element == name {
			return i
		}
	}
	for i, element := range definition {
		base, choice := strings.CutSuffix(element, "[x]")
		if !choice || len(name) <= len(base) || !strings.HasPrefix(name, base) {
			continue
		}
		// The variant spells its type capitalized after the name: valueQuantity
		if c := name[len(base)]; c >= 'A' && c <= 'Z' {
			return i
		}
	}
	return len(definition)
}

// pairedField is a field of an object read with the element beside it.
type pairedField struct {
	name           string
	value, element jsonField
}

// pairedFields reads an object's fields, each with the element FHIR writes
// beside it under _name, in the order the names first appear. They are paired
// in a slice rather than a map: an element has few fields, and descendants()
// pairs those of every node it walks.
func (o *ObjectValue) pairedFields() []pairedField {
	var fields []pairedField

	//nolint:errcheck // ObjectEach only returns errors for non-objects; o.data is always a valid object
	jsonparser.ObjectEach(o.data, func(key []byte, value []byte, dataType jsonparser.ValueType, _ int) error {
		if o.isOwnResourceType(key, value, dataType) {
			return nil
		}
		entry := jsonField{data: value, dataType: dataType, found: true}

		// Only what FHIR writes beside a primitive is its element; any other
		// field named with an underscore is a field like any other.
		isElement := len(key) > 1 && key[0] == '_' && elementShaped(entry)
		if isElement {
			key = key[1:]
		}

		i := 0
		for i < len(fields) && fields[i].name != string(key) {
			i++
		}
		switch {
		case i == len(fields):
			fields = append(fields, pairedField{name: string(key)})
		case !isElement && fields[i].value.found:
			// A repeated key is invalid JSON to rely on, but every occurrence
			// is a child, as it is for an object without elements.
			fields = append(fields, pairedField{name: string(key), value: entry})
			return nil
		case isElement && fields[i].element.found:
			fields = append(fields, pairedField{name: string(key), element: entry})
			return nil
		}

		switch {
		case isElement && !fields[i].element.found:
			fields[i].element = entry
		case !isElement:
			fields[i].value = entry
		}
		return nil
	})

	return fields
}

// elementShaped reports whether a field holds what FHIR writes beside a
// primitive: an object, or an array of objects and nulls.
func elementShaped(field jsonField) bool {
	switch field.dataType {
	case jsonparser.Object:
		return true
	case jsonparser.Array:
		shaped := true
		//nolint:errcheck // ArrayEach only returns errors for non-arrays; the field is an array
		jsonparser.ArrayEach(field.data, func(_ []byte, itemType jsonparser.ValueType, _ int, _ error) {
			if itemType != jsonparser.Object && itemType != jsonparser.Null {
				shaped = false
			}
		})
		return shaped
	}
	return false
}

// appendPairedChild appends the children a paired field holds: one per value,
// each carrying its element, or the element alone where there is no value.
func (o *ObjectValue) appendPairedChild(result []TypedChild, f *pairedField, basePath string, res ElementTypeResolver) []TypedChild {
	typing := o.typeField(basePath, f.name, res)
	if typing.choice {
		return result
	}
	childPath, fhirType := typing.path, typing.fhirType

	for _, v := range pairedCollection(f.name, f.value, f.element, fhirType) {
		// A resource resolves its fields beneath its own type, so it is not
		// placed at the element that holds it. A primitive's element is placed
		// at the primitive's path, which its type is read from.
		if obj, ok := ElementOf(v); ok && typing.placed() {
			obj.elementPath = childPath
		}
		o.adopt(v)
		result = append(result, TypedChild{Value: v, Path: childPath})
	}
	return result
}

// unpairedChildren reads the children of an object that holds no element
// beside a primitive: each field as it stands, the items of an array each. It
// stops at the first _name field, and reports that the object has to be read
// with its fields paired.
func (o *ObjectValue) unpairedChildren(basePath string, res ElementTypeResolver) (result []TypedChild, unpaired bool) {
	unpaired = true

	//nolint:errcheck // The only error is errFieldsFound, which ends the scan
	jsonparser.ObjectEach(o.data, func(key []byte, value []byte, dataType jsonparser.ValueType, _ int) error {
		if len(key) > 1 && key[0] == '_' {
			unpaired = false
			return errFieldsFound
		}
		if o.isOwnResourceType(key, value, dataType) {
			return nil
		}
		name := string(key)
		typing := o.typeField(basePath, name, res)
		if typing.choice {
			return nil
		}
		childPath, fhirType := typing.path, typing.fhirType

		appendChild := func(data []byte, dt jsonparser.ValueType, index int) {
			var v Value
			if fhirType != "" {
				v = jsonValueToFHIRValueWithType(data, dt, fhirType)
			} else {
				v = jsonValueToFHIRValue(data, dt)
			}
			if v != nil {
				// A resource resolves its fields beneath its own type, so it
				// is not placed at the element that holds it.
				if obj, ok := ElementOf(v); ok && typing.placed() {
					obj.elementPath = childPath
				}
				o.adoptAt(v, name, index)
				result = append(result, TypedChild{Value: v, Path: childPath})
			}
		}

		if dataType == jsonparser.Array {
			index := 0
			//nolint:errcheck // ArrayEach only returns errors for non-arrays; value is already an array
			jsonparser.ArrayEach(value, func(item []byte, itemType jsonparser.ValueType, _ int, _ error) {
				appendChild(item, itemType, index)
				index++
			})
			return nil
		}
		appendChild(value, dataType, -1)
		return nil
	})

	if !unpaired {
		return nil, false
	}
	return result, true
}

// fieldTyping is what navigation resolves for a named field of an object: the
// path the field carries onward, the FHIR type the model gives it, "" when it
// knows none, and whether the name is the bare name of a choice element, which
// is no field at all.
type fieldTyping struct {
	path     string
	fhirType string
	choice   bool
}

// placed reports whether the object a field holds is placed at the field's
// path. A resource resolves its fields beneath its own type, so it is not
// placed at the element that holds it, and an untyped field is placed nowhere.
func (f fieldTyping) placed() bool {
	return f.fhirType != "" && !IsAbstractResourceType(f.fhirType)
}

// typeField types a named field of the object, reached by basePath, as
// navigation does: the one place a field's path and type are resolved, so
// that navigation and the comparison of ~ cannot disagree on a type. It builds
// no value.
func (o *ObjectValue) typeField(basePath, name string, res ElementTypeResolver) fieldTyping {
	return typeFieldOf(o.Type(), basePath, name, res)
}

// typeFieldOf is typeField for an object of the type given: a field is typed
// by the object's type and the path it was reached by, and by nothing else
// about the object.
func typeFieldOf(objType, basePath, name string, res ElementTypeResolver) fieldTyping {
	candidates := childCandidates(objType, basePath, name, res)
	childPath, fhirType := childElement(&candidates, objType, basePath, name, res)
	return fieldTyping{
		path:     childPath,
		fhirType: fhirType,
		choice:   fhirType == "" && isChoiceName(&candidates, res),
	}
}

// isChoiceName says whether name, as a field of this object, is the bare name
// of a choice element the model knows, value for value[x]: FHIR's JSON writes
// a choice only with its type suffix, so such a field is no element. Only a
// resolver that knows choice types can tell.
func isChoiceName(candidates *candidatePaths, res ElementTypeResolver) bool {
	choices, ok := res.(interface{ ChoiceTypes(string) []string })
	if !ok {
		return false
	}
	for _, candidate := range candidates.paths[:candidates.n] {
		if len(choices.ChoiceTypes(candidate)) > 0 {
			return true
		}
	}
	return false
}

// childElement resolves a named child's FHIR type and the path it should carry
// onward. It tries both ways a FHIR model indexes elements: a complex type or
// resource indexes its own elements ("Identifier.system", "Observation.subject"),
// while a backbone element only exists beneath the path it was reached by
// ("Observation.component.valueQuantity").
//
// The returned path is the one that resolved, so a recursive walk keeps a path
// the model can still answer for. fhirType is "" when there is no resolver or
// the model knows neither form, leaving the caller on structural inference.
func childElement(candidates *candidatePaths, objType, basePath, name string, res ElementTypeResolver) (childPath, fhirType string) {
	if res != nil {
		for _, candidate := range candidates.paths[:candidates.n] {
			if t := res.TypeOf(candidate); t != "" {
				return candidate, t
			}
		}
		// The element FHIR writes beside a primitive has no type of its own
		// to read, and nothing is defined beneath a primitive's path; its
		// fields are its type's: _birthDate's extension is date.extension,
		// an Extension.
		if candidate, t := primitiveChildElement(objType, basePath, name, res); t != "" {
			return candidate, t
		}
		// Every element's extension and modifierExtension are Extensions:
		// Element and BackboneElement define them so. A model that does not
		// list a primitive type's elements, date.extension, still types it.
		if t := extensionFieldType(name); t != "" {
			path := name
			if candidates.n > 0 {
				path = candidates.paths[0]
			}
			return path, t
		}
	}

	if candidates.n > 0 {
		return candidates.paths[0], ""
	}
	return name, ""
}

// childCandidates lists the paths a named child may be defined at, in the
// order they are asked. The object's own type covers complex types and
// contained resources, whose type comes from resourceType; the path it was
// reached by covers backbone elements. A path defined elsewhere, R4's
// PlanDefinition.action.action by PlanDefinition.action, is asked as the
// model resolves it, so that a walk keeps typing what lies beneath it.
//
// A backbone element is defined where it was reached, and BackboneElement
// says only what every one has, so its path comes first: R5 makes
// BackboneElement.id an id, and Patient.contact.id a string.
func childCandidates(objType, basePath, name string, res ElementTypeResolver) candidatePaths {
	var candidates candidatePaths
	var reached string
	if basePath != "" {
		reached = basePath + "." + name
		if resolver, ok := res.(interface{ ResolvePath(string) string }); ok {
			reached = resolver.ResolvePath(reached)
		}
	}
	t := objType
	backbone := t == "BackboneElement"
	if reached != "" && backbone {
		candidates.add(reached)
	}
	if t != "" && t != typeObject {
		candidates.add(t + "." + name)
	}
	if reached != "" && !backbone {
		candidates.add(reached)
	}
	return candidates
}

// candidatePaths are the paths a child may be defined at, at most two: the
// path it was reached by and the one its object's type gives. They are kept
// in the array, which a list of them would allocate for every field typed.
type candidatePaths struct {
	paths [2]string
	n     int
}

func (c *candidatePaths) add(path string) {
	c.paths[c.n] = path
	c.n++
}

// primitiveChildElement resolves a field of the element FHIR writes beside a
// primitive with no value, which has no type of its own and nothing defined
// beneath its path: its fields are its primitive type's, _birthDate's
// extension date.extension. Only a primitive type not yet tried is, so that
// the path it builds is off every other read.
func primitiveChildElement(objType, basePath, name string, res ElementTypeResolver) (childPath, fhirType string) {
	if basePath == "" {
		return "", ""
	}
	declared := res.TypeOf(basePath)
	if declared == "" || declared[0] < 'a' || declared[0] > 'z' || declared == objType {
		return "", ""
	}
	candidate := declared + "." + name
	return candidate, res.TypeOf(candidate)
}

// extensionFieldType is Extension for a field every FHIR element defines
// with that type, extension and modifierExtension, and "" for any other.
func extensionFieldType(name string) string {
	if name == "extension" || name == "modifierExtension" {
		return "Extension"
	}
	return ""
}

// decodeJSONString reads the contents of a JSON string, which jsonparser hands
// over without its quotes and with its escapes intact.
//
// A string without a backslash has nothing to unescape, and that is the
// ordinary case in a FHIR resource, so it is taken as it stands rather than
// through the JSON decoder — which would cost two slices and a reflective
// decode per string in the document.
func decodeJSONString(data []byte) string {
	if bytes.IndexByte(data, '\\') < 0 {
		return string(data)
	}

	// Unescaped by the parser that read the document, into one buffer, rather
	// than by wrapping the content in quotes for encoding/json to validate and
	// copy again.
	// A surrogate escape, \uD800 to \uDFFF, is left to encoding/json: the
	// parser refuses a lone one and decodes an invalid pair into the wrong
	// character without an error, where encoding/json writes U+FFFD. FHIR
	// content all but never carries one.
	if !hasSurrogateEscape(data) && plainContent(data) {
		if unescaped, err := jsonparser.Unescape(data, nil); err == nil {
			return string(unescaped)
		}
	}

	// Content the parser refuses, or one with a surrogate escape, is read as
	// encoding/json reads it, as it always was.
	var s string
	if err := json.Unmarshal(append([]byte{'"'}, append(data, '"')...), &s); err != nil {
		return string(data)
	}
	return s
}

// plainContent reports whether JSON string content is valid UTF-8 without raw
// control characters, which is all the parser decodes as encoding/json does:
// encoding/json writes U+FFFD for an invalid byte, and refuses a control
// character, where the parser copies either through.
func plainContent(data []byte) bool {
	for _, b := range data {
		if b < 0x20 {
			return false
		}
	}
	return utf8.Valid(data)
}

// hasSurrogateEscape reports whether JSON string content may hold a \u escape
// for a UTF-16 surrogate. An escaped backslash before one is taken as one too,
// which costs only taking the slower way.
func hasSurrogateEscape(data []byte) bool {
	for {
		i := bytes.Index(data, []byte(`\u`))
		if i < 0 || i+3 >= len(data) {
			return false
		}
		if data[i+2] == 'd' || data[i+2] == 'D' {
			switch data[i+3] {
			case '8', '9', 'a', 'b', 'c', 'd', 'e', 'f', 'A', 'B', 'C', 'D', 'E', 'F':
				return true
			}
		}
		data = data[i+2:]
	}
}

// jsonValueToFHIRValue converts a JSON value to a FHIRPath Value. A primitive
// is read from the input, so it is a FHIR primitive. See IsFHIRPrimitive.
func jsonValueToFHIRValue(data []byte, dataType jsonparser.ValueType) Value {
	return jsonValue(data, dataType, true)
}

// jsonValue is what a JSON value reads as, a primitive by its shape, read from
// the input when read says so. The mark is set before the value is boxed in a
// Value: setting it after would box the value a second time, an allocation for
// every primitive read.
func jsonValue(data []byte, dataType jsonparser.ValueType, read bool) Value {
	switch dataType {
	case jsonparser.String:
		s := decodeJSONString(data)
		// Heuristic: try to detect ISO 8601 date/datetime patterns
		if v := tryParseTemporalString(s, read); v != nil {
			return v
		}
		v := NewString(s)
		v.read = read
		return v

	case jsonparser.Number:
		// A token outside JSON's grammar is no number, and reads as null
		// does (#238)
		if !jsonNumber(data) {
			return nil
		}
		s := string(data)
		// Check if it's an integer
		if !strings.Contains(s, ".") && !strings.Contains(s, "e") && !strings.Contains(s, "E") {
			if i, err := jsonparser.ParseInt(data); err == nil {
				v := NewInteger(i)
				v.read = read
				return v
			}
		}
		// Parse as decimal; one beyond the bound is held, see ReadDecimal
		d, err := ReadDecimal(s)
		if err != nil {
			return nil
		}
		d.read = read
		return d

	case jsonparser.Boolean:
		b, err := jsonparser.ParseBoolean(data)
		if err != nil {
			return nil
		}
		v := NewBoolean(b)
		v.read = read
		return v

	case jsonparser.Object:
		return NewObjectValue(data)

	case jsonparser.Array:
		// Arrays should be handled separately as collections
		return nil

	case jsonparser.Null:
		return nil
	}

	return nil
}

// tryParseTemporalString attempts to parse a string as a Date or DateTime
// using strict pattern matching. Returns nil if the string doesn't match temporal patterns.
// This provides heuristic type detection when no Model is available.
func tryParseTemporalString(s string, read bool) Value {
	if !looksTemporal(s) {
		return nil
	}
	// Try Date first for short strings (4-10 chars: YYYY to YYYY-MM-DD)
	if len(s) <= 10 {
		if d, err := NewDate(s); err == nil {
			d.read = read
			return d
		}
	}
	// Try DateTime for anything that could be a datetime (contains T, Z, or TZ offset)
	if strings.ContainsAny(s, "TZ") || (len(s) > 10 && (s[10] == '+' || s[10] == '-')) {
		if dt, err := NewDateTime(s); err == nil {
			dt.read = read
			return dt
		}
	}
	return nil
}

// looksTemporal reports whether a string could be a date or a dateTime, both of
// which begin with a four-digit year.
//
// Every string in a resource is offered to this, since which of them are
// temporal is exactly what is being worked out, and the parsers underneath try
// a regular expression per shape. A code, a name or a URL fails on its first
// character instead.
func looksTemporal(s string) bool {
	if len(s) < 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// jsonValueToFHIRValueWithType converts a JSON value to a FHIRPath Value,
// using the FHIR type hint to parse strings as Date, DateTime, Time, etc.
func jsonValueToFHIRValueWithType(data []byte, dataType jsonparser.ValueType, fhirType string) Value {
	if system, ok := strings.CutPrefix(fhirType, systemTypePrefix); ok {
		return systemValue(data, dataType, system)
	}
	// Objects carry the type so that Type() reports it
	if dataType == jsonparser.Object && fhirType != "" {
		if IsAbstractResourceType(fhirType) {
			if resource := asResource(data); resource != nil {
				return resource
			}
		}
		return NewObjectValueWithType(data, fhirType)
	}

	// A decimal is a number whose representation is kept, so one without a
	// fraction is a Decimal as it is written, not an Integer by its shape:
	// -0 keeps its sign, and 100 its type. A choice variant read without a
	// model names the type as its key spells it, Decimal for valueDecimal.
	if dataType == jsonparser.Number && strings.EqualFold(fhirType, "decimal") {
		return declaredDecimal(data, fhirType)
	}

	// A string may hold a date, a time or an instant, which the untyped path
	// guesses at; the declared type decides.
	if dataType == jsonparser.String && fhirType != "" {
		if value, ok := fhirString(data, fhirType); ok {
			return value
		}
		if typed, ok := parseTypedString(data, fhirType); ok {
			return withFHIRType(typed, fhirType)
		}
	}

	value := jsonValueToFHIRValue(data, dataType)
	if value == nil || fhirType == "" {
		return value
	}
	return withFHIRType(value, fhirType)
}

// systemTypePrefix is how a StructureDefinition names a System type as an
// element's type code: Resource.id and Extension.url are
// http://hl7.org/fhirpath/System.String in R4.
const systemTypePrefix = "http://hl7.org/fhirpath/System."

// declaredDecimal reads a number a model declares a decimal, nil for one outside
// JSON's grammar or beyond what is read (#238).
func declaredDecimal(data []byte, fhirType string) Value {
	if !jsonNumber(data) {
		return nil
	}
	d, err := ReadDecimal(string(data))
	if err != nil {
		return nil
	}
	d.read = true
	return d.WithFHIRType(fhirType)
}

// systemValue reads a value the model declares as a System type. It is that
// System type — String in namespace System, not a FHIR type named by a URL —
// and a string is read as it, so an id of "2020" is not taken for a Date.
//
// It is still a FHIR primitive, read from the resource: R4 types Resource.id,
// Element.id and Extension.url http://hl7.org/fhirpath/System.String, and also
// names their FHIR type, id, string and uri, in structuredefinition-fhir-type,
// which is what the HL7 validator reads. So Patient.id.hasValue() is true.
func systemValue(data []byte, dataType jsonparser.ValueType, system string) Value {
	if dataType == jsonparser.String {
		if typed, ok := parseTypedString(data, system); ok {
			return typed
		}
		// A System Date, DateTime or Time outside its grammar is the string it
		// is, as a FHIR one is: the untyped path would read a date with a time
		// as a DateTime
		v := NewString(decodeJSONString(data))
		v.read = true
		return v
	}
	return jsonValue(data, dataType, true)
}

// IsAbstractResourceType reports whether a declared type is one of the abstract
// resource types an element can hold any resource under: Bundle.entry.resource
// and every contained are Resource.
//
// La lista es la unión, a mano, de los recursos abstractos de R4, R4B y R5
// (CanonicalResource y MetadataResource solo existen en R5); no sale de un
// modelo porque este paquete no tiene ninguno. Los tipos complejos abstractos
// (Element, BackboneElement, DataType...) no son recursos y quedan fuera. Está
// atada a la especificación por corpusdiff/TestAbstractResourceTypesAreTheSpecifications
// y a los modelos por conformance/TestAbstractResourceTypesFollowTheModels
// (FP-18, plan 035).
func IsAbstractResourceType(fhirType string) bool {
	switch fhirType {
	case "Resource", "DomainResource", "CanonicalResource", "MetadataResource":
		return true
	}
	return false
}

// asResource reads an object held by an element of an abstract resource type.
// A resource names its own type in resourceType, which FHIR writes on every
// resource because the element's type does not say which one it is; that type
// is the object's, and the declared one only the base it derives from. An
// object without a resourceType is not a resource, and nil leaves it to the
// declared type.
func asResource(data []byte) *ObjectValue {
	obj := NewObjectValue(data)
	if _, resourceType := obj.fieldSummary(); resourceType != "" {
		obj.typeName = resourceType
		return obj
	}
	return nil
}

// fhirInstant is the name of FHIR's instant, the one temporal type always
// written to the second and with its offset.
const fhirInstant = "instant"

// fhirInteger64 is the name of FHIR R5's 64-bit integer.
const fhirInteger64 = "integer64"

// fhirString reads a JSON string as the FHIR primitive the model declares,
// tagged with that type, rather than leaving it to pattern matching. A
// temporal type is read by the form FHIR gives it, narrower than the FHIRPath
// literal grammar NewDate, NewDateTime and NewTime parse, and a value outside
// that form is the string it is: never what the untyped path would guess,
// which read a date with a time as a DateTime (#231).
//
// The names are FHIR's, which a model declares. A choice variant read without
// a model is typed by its key's spelling, DateTime for valueDateTime, which
// names no FHIR type: it is a guess at the field, and false leaves it to
// parseTypedString, which reads it by the FHIRPath grammar as before.
func fhirString(data []byte, fhirType string) (Value, bool) {
	switch fhirType {
	case "Date", "DateTime", "Instant", "Time":
		return nil, false
	}
	text := decodeJSONString(data)

	if strings.EqualFold(fhirType, fhirInteger64) {
		// json.html §2.1.6.4.2 writes integer, unsignedInt, positiveInt and
		// decimal as JSON numbers and "all other types (including
		// integer64)" as strings. Of the types written as strings it is the
		// only one whose value is an integer, so it is read as one: an
		// exception to reading from the packages, from that prose, as the
		// temporal forms are (plan 016, D2). A string ParseInt refuses, past
		// int64 or with a space or an exponent, stays the string it is, as a
		// date outside its form does.
		if n, ok := parseInteger64(text); ok {
			return n.WithFHIRType(fhirType), true
		}
	}

	switch fhirType {
	case "date":
		if d, err := NewDate(text); err == nil {
			d.read = true
			return d.WithFHIRType(fhirType), true
		}
	case "dateTime", fhirInstant:
		dt, err := NewDateTime(text)
		if err == nil && fhirDateTimeForm(text, dt.hasTZ, fhirType == fhirInstant) {
			dt.read = true
			return dt.WithFHIRType(fhirType), true
		}
	case "time":
		// FHIR's time is hh:mm:ss with no T before it, which the literal
		// grammar's @T10:30 has.
		if t, err := NewTime(text); err == nil && !strings.HasPrefix(text, "T") {
			t.read = true
			return t.WithFHIRType(fhirType), true
		}
	}
	v := NewString(text)
	v.read = true
	return v.WithFHIRType(fhirType), true
}

// parseInteger64 reads the string an integer64 is written as, [+-]?[0-9]+
// within int64's range (D3), the form gofhir/models reads it by.
func parseInteger64(text string) (Integer, bool) {
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return Integer{}, false
	}
	i := NewInteger(n)
	i.read = true
	return i, true
}

// fhirDateTimeForm reports whether text, which NewDateTime has read, is in the
// form FHIR gives a dateTime: "YYYY, YYYY-MM, YYYY-MM-DD or
// YYYY-MM-DDThh:mm:ss+zz:zz", a time only after a full date and written to the
// second, where the FHIRPath grammar also has 2015-02T and 2015T10:30. An
// instant is always "YYYY-MM-DDThh:mm:ss.sss+zz:zz", with its offset.
//
// A dateTime with a time and no offset is in form here, though FHIR says one
// "SHALL be populated": fhirpath.js and the HL7 validator both read it, and
// WithDefaultOffset says what it means.
func fhirDateTimeForm(text string, hasOffset, instant bool) bool {
	t := strings.IndexByte(text, 'T')
	if t < 0 {
		return !instant
	}
	toTheSecond := t == len("YYYY-MM-DD") && len(text) >= len("YYYY-MM-DDThh:mm:ss") &&
		text[13] == ':' && text[16] == ':'
	return toTheSecond && (hasOffset || !instant)
}

// parseTypedString reads a JSON string by the FHIRPath grammar of the temporal
// type its name gives, a System type's or one read off a field name without a
// model, matched without case; a value that does not parse is false. Any
// other name is a String, even where the untyped path would read a date.
func parseTypedString(data []byte, typeName string) (Value, bool) {
	text := decodeJSONString(data)

	switch strings.ToLower(typeName) {
	case "date":
		if d, err := NewDate(text); err == nil {
			d.read = true
			return d, true
		}
	case "datetime", fhirInstant:
		if dt, err := NewDateTime(text); err == nil {
			dt.read = true
			return dt, true
		}
	case "time":
		if t, err := NewTime(text); err == nil {
			t.read = true
			return t, true
		}
	default:
		v := NewString(text)
		v.read = true
		return v, true
	}
	return nil, false
}

// withFHIRType tags a primitive read from the input with the type FHIR
// declared for it, and marks it read, in the one copy the tag costs. FHIR
// primitives are types in their own right — FHIR.boolean is not System.Boolean —
// so the value carries the name rather than being folded into the system type.
func withFHIRType(value Value, fhirType string) Value {
	switch v := value.(type) {
	case String:
		v = v.WithFHIRType(fhirType)
		v.read = true
		return v
	case Boolean:
		v = v.WithFHIRType(fhirType)
		v.read = true
		return v
	case Integer:
		v = v.WithFHIRType(fhirType)
		v.read = true
		return v
	case Decimal:
		v = v.WithFHIRType(fhirType)
		v.read = true
		return v
	case Date:
		v = v.WithFHIRType(fhirType)
		v.read = true
		return v
	case DateTime:
		v = v.WithFHIRType(fhirType)
		v.read = true
		return v
	case Time:
		v = v.WithFHIRType(fhirType)
		v.read = true
		return v
	}
	return value
}

// GetCollectionParsedAs retrieves a field as a Collection from a type read off a
// polymorphic field name, such as the Oid in valueOid.
//
// Such a name is capitalized to form the field, while FHIR writes primitive type
// names in lower camel case and complex ones capitalized. The value itself says
// which it is — a primitive parses to a primitive — so the recorded type is
// corrected accordingly rather than kept in the field's spelling.
func (o *ObjectValue) GetCollectionParsedAs(field, suffix string) Collection {
	return o.cachedCollection(fieldKey{field: field, fhirType: suffix, parsedAs: true}, func() Collection {
		// Built from its own reading of the field rather than from
		// GetCollectionWithType, because the loop below writes into what it is
		// given and that collection may be a cached one.
		collection := o.fieldCollection(field, suffix)
		typeName := lowerFirst(suffix)
		for i, value := range collection {
			if _, isObject := value.(*ObjectValue); isObject {
				continue
			}
			collection[i] = withFHIRType(value, typeName)
		}
		return collection
	})
}

// GetChoiceCollection reads the variant of a choice element the object holds —
// valueQuantity or valueString for value — trying the given type suffixes in
// order, and reads it as GetCollectionParsedAs does.
//
// Trying each suffix as a field of its own reads the object once per suffix,
// and for a name the object does not hold at all, which is what most lookups of
// this kind are, each of those reads goes to the end of the object. This reads
// the keys once and tries only the suffixes found among them. The first that
// reads as something wins: where the object holds more than one variant, which
// valid FHIR never does, that is the one listed first, and a variant written as
// null, which holds nothing, does not hide one that holds a value.
//
// The answer is kept under the name alone, so a caller passes the same suffixes
// for a name every time it asks.
func (o *ObjectValue) GetChoiceCollection(name string, suffixes []string) Collection {
	return o.cachedCollection(fieldKey{field: name, choice: true}, func() Collection {
		for _, i := range o.choiceSuffixes(name, suffixes) {
			if children := o.GetCollectionParsedAs(name+suffixes[i], suffixes[i]); len(children) > 0 {
				return children
			}
		}
		return Collection{}
	})
}

// GetChoiceCollectionWithType is GetChoiceCollection for the choice types a
// model gives an element: each is tried as name with the type
// capitalized — valueString for string — in the model's order, only where the
// object holds that key, and read as GetCollectionWithType does.
//
// The answer as a whole is not kept, since another model may give the element
// other choice types; each variant read is kept, as GetCollectionWithType keeps
// it, and the object's keys are read from its field index.
func (o *ObjectValue) GetChoiceCollectionWithType(name string, choiceTypes []string) Collection {
	for _, i := range o.choiceSuffixes(name, choiceTypes) {
		choiceType := choiceTypes[i]
		field := name + strings.ToUpper(choiceType[:1]) + choiceType[1:]
		if children := o.GetCollectionWithType(field, choiceType); len(children) > 0 {
			return children
		}
	}
	return Collection{}
}

// choiceSuffixes returns, in the order of suffixes, the index of each suffix
// that appended to name is a key of the object, either as the value or as the
// element beside it. The suffix is matched with its first letter capitalized,
// as a variant is spelled: string matches valueString.
func (o *ObjectValue) choiceSuffixes(name string, suffixes []string) []int {
	var found []int
	o.eachKey(func(key []byte) {
		if len(key) > 0 && key[0] == '_' {
			key = key[1:]
		}
		if len(key) <= len(name) || string(key[:len(name)]) != name {
			return
		}

		rest := key[len(name):]
		for i, suffix := range suffixes {
			if len(rest) == len(suffix) && rest[0] == upperASCII(suffix[0]) && string(rest[1:]) == suffix[1:] {
				if !slices.Contains(found, i) {
					found = append(found, i)
				}
				return
			}
		}
	})

	slices.Sort(found)
	return found
}

// eachKey calls fn with each of the object's keys, in order, from the index
// when the object has one. It indexes an object that caches, which will be
// read again, and one read twice before; looking for a choice's variants
// follows a field read that found nothing, so indexing on that second access
// would build an index most objects read once never use. It counts as a read
// either way. See readField.
func (o *ObjectValue) eachKey(fn func(key []byte)) {
	if o.index == nil && o.keeps() && o.reads() != unindexed && (o.caching || o.reads() >= 2) {
		o.buildIndex()
		if o.index == nil {
			o.setReads(unindexed)
		}
	}

	if o.index != nil {
		for i := range o.index {
			fn(o.data[o.index[i].keyStart:o.index[i].keyEnd])
		}
		return
	}

	if o.keeps() && o.reads() < 2 {
		o.setReads(o.reads() + 1)
	}
	//nolint:errcheck // The callback never fails
	jsonparser.ObjectEach(o.data, func(key, _ []byte, _ jsonparser.ValueType, _ int) error {
		fn(key)
		return nil
	})
}

// upperASCII capitalizes an ASCII letter and leaves any other byte as it is.
func upperASCII(b byte) byte {
	if 'a' <= b && b <= 'z' {
		return b - 'a' + 'A'
	}
	return b
}

// lowerFirst converts a capitalized type name to the lower camel case FHIR uses
// for primitive types: Oid to oid, Base64Binary to base64Binary.
func lowerFirst(name string) string {
	if name == "" {
		return name
	}
	return strings.ToLower(name[:1]) + name[1:]
}

// GetCollectionWithType retrieves a field as a Collection, using the FHIR type hint
// to properly parse string values as Date, DateTime, Time, etc.
func (o *ObjectValue) GetCollectionWithType(field, fhirType string) Collection {
	return o.cachedCollection(fieldKey{field: field, fhirType: fhirType}, func() Collection {
		return o.fieldCollection(field, fhirType)
	})
}

// primitiveTypeOf is the FHIR primitive a declared type names: a model
// declares one in lower camel case, boolean, as FHIR writes its primitives,
// and a System type for R4's Resource.id and Extension.url, read as string. A
// choice element's name capitalizes it, Boolean in valueBoolean, so a suffix
// is a primitive when FHIR lists it as one. A complex type, Quantity, and no
// type name none.
func primitiveTypeOf(fhirType string) string {
	if system, ok := strings.CutPrefix(fhirType, systemTypePrefix); ok {
		// System.Quantity and System.Long name no FHIR primitive
		if name := lowerFirst(system); fhirPrimitives[name] {
			return name
		}
		return ""
	}
	if fhirType == "" {
		return ""
	}
	if first := fhirType[0]; first >= 'a' && first <= 'z' {
		return fhirType
	}
	if name := lowerFirst(fhirType); fhirPrimitives[name] {
		return name
	}
	return ""
}

// fhirPrimitives are FHIR's primitive types, by name, which tell a choice
// element's capitalized suffix of a primitive from one of a complex type.
var fhirPrimitives = map[string]bool{
	"base64Binary": true, "boolean": true, "canonical": true, "code": true, "date": true,
	"dateTime": true, "decimal": true, "id": true, "instant": true, "integer": true,
	"integer64": true, "markdown": true, "oid": true, "positiveInt": true, "string": true,
	"time": true, "unsignedInt": true, "uri": true, "url": true, "uuid": true, "xhtml": true,
}

// jsonArrayToCollection converts a JSON array to a Collection.
func jsonArrayToCollection(data []byte) Collection {
	var result Collection
	//nolint:errcheck // ArrayEach only returns errors for non-arrays; data is already validated as array
	jsonparser.ArrayEach(data, func(value []byte, dataType jsonparser.ValueType, _ int, _ error) {
		v := jsonValueToFHIRValue(value, dataType)
		if v != nil {
			result = append(result, v)
		}
	})
	return result
}

// JSONToCollection converts JSON bytes to a Collection.
func JSONToCollection(data []byte) (Collection, error) {
	// Detect JSON type
	value, dataType, _, err := jsonparser.Get(data)
	if err != nil {
		return nil, err
	}

	switch dataType {
	case jsonparser.Object:
		return asRoot(Collection{NewObjectValue(value)}), nil
	case jsonparser.Array:
		return jsonArrayToCollection(value), nil
	case jsonparser.Null:
		return Collection{}, nil
	default:
		v := jsonValueToFHIRValue(value, dataType)
		if v == nil {
			return Collection{}, nil
		}
		return Collection{v}, nil
	}
}

// ReadRoot reads a document already known to be well formed, as
// JSONToCollection reads one, without first scanning the whole of it for where
// its value ends. An object — a resource, an element — is taken as it stands
// when it begins with { and ends with }, and its fields are read as they are
// asked for; anything else is read by JSONToCollection.
//
// That scan is what tells a malformed document, and it costs more than many
// evaluations do. Skipping it is only right for a document its caller has
// decoded or checked: one cut off after a nested object, or followed by more,
// would be read as far as it goes. A document that has not been checked is
// read with JSONToCollection.
func ReadRoot(data []byte) (Collection, error) {
	start, end := 0, len(data)
	for start < end && isJSONSpace(data[start]) {
		start++
	}
	for end > start && isJSONSpace(data[end-1]) {
		end--
	}
	if end-start >= 2 && data[start] == '{' && data[end-1] == '}' {
		return asRoot(Collection{NewObjectValue(data[start:end])}), nil
	}
	return JSONToCollection(data)
}

// isJSONSpace reports whether b is whitespace between JSON tokens.
func isJSONSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// ReadRootWithType is JSONToCollectionWithType for a document already known to
// be well formed, as ReadRoot is JSONToCollection's: an object is read as the
// declared type as it stands, without first scanning the whole of it.
func ReadRootWithType(data []byte, fhirType string) (Collection, error) {
	if fhirType == "" {
		return ReadRoot(data)
	}
	start, end := 0, len(data)
	for start < end && isJSONSpace(data[start]) {
		start++
	}
	for end > start && isJSONSpace(data[end-1]) {
		end--
	}
	if end-start >= 2 && data[start] == '{' && data[end-1] == '}' {
		if v := jsonValueToFHIRValueWithType(data[start:end], jsonparser.Object, fhirType); v != nil {
			return asRoot(Collection{v}), nil
		}
		return Collection{}, nil
	}
	return JSONToCollectionWithType(data, fhirType)
}

// JSONToCollectionWithType converts JSON bytes to a Collection, reading the
// value as the FHIR type a model declares for it, as navigation reads a value
// it reaches: "2019-12-08" declared dateTime is a dateTime, not the Date its
// shape suggests, and an object declared Quantity is a Quantity. The items of
// an array are each read as the type. An empty fhirType reads as
// JSONToCollection does.
//
// This is for a root that is an element rather than a resource — what a
// validator evaluates an element's invariants on.
func JSONToCollectionWithType(data []byte, fhirType string) (Collection, error) {
	if fhirType == "" {
		return JSONToCollection(data)
	}

	value, dataType, _, err := jsonparser.Get(data)
	if err != nil {
		return nil, err
	}

	switch dataType {
	case jsonparser.Array:
		result := Collection{}
		//nolint:errcheck // ArrayEach only returns errors for non-arrays; value is an array
		jsonparser.ArrayEach(value, func(item []byte, itemType jsonparser.ValueType, _ int, _ error) {
			if v := jsonValueToFHIRValueWithType(item, itemType, fhirType); v != nil {
				result = append(result, v)
			}
		})
		return result, nil
	case jsonparser.Null:
		return Collection{}, nil
	default:
		if v := jsonValueToFHIRValueWithType(value, dataType, fhirType); v != nil {
			return asRoot(Collection{v}), nil
		}
		return Collection{}, nil
	}
}

// stringField reads a field that holds a JSON string, decoded: a producer may
// write http://unitsofmeasure.org as http:\/\/unitsofmeasure.org, as PHP does,
// or µg as \u00b5g, as Python does, and it is the same string. A field that
// holds anything else is not read.
func (o *ObjectValue) stringField(field string) (string, bool) {
	value, dataType, _, err := jsonparser.Get(o.data, field)
	if err != nil || dataType != jsonparser.String {
		return "", false
	}
	return decodeJSONString(value), true
}

// ToQuantity attempts to convert an ObjectValue to a Quantity.
// This is used when the object represents a FHIR Quantity type
// (with fields like "value", "unit", "code", "system").
// Returns the Quantity and true if successful, or zero Quantity and false if not.
//
// A Money is not a quantity, and does not convert. A quantity with a
// comparator converts to its value, as in the HL7 validator: see
// [ObjectValue.AsQuantity].
func (o *ObjectValue) ToQuantity() (Quantity, bool) {
	q, ok, err := o.AsQuantity()
	return q, ok && err == nil
}

// ErrQuantityBound was reported for a FHIR Quantity with a comparator.
//
// Deprecated: a quantity with a comparator now converts to its value, as in
// the HL7 validator, and nothing reports this error.
var ErrQuantityBound = errors.New("a FHIR Quantity with a comparator is a bound, not a value")

// AsQuantity converts a FHIR Quantity as [ObjectValue.ToQuantity] does, and
// reports a value beyond the decimals this engine holds as ErrDecimalRange.
//
// A comparator is not read: < 5 'mg' converts to 5 'mg', as in the HL7
// validator, which reads the value of a quantity whatever bounds it. FHIR
// marks the comparator a modifier and states no FHIRPath rule for it;
// CONFORMANCE.md records the choice.
func (o *ObjectValue) AsQuantity() (Quantity, bool, error) {
	val, ok, err := o.quantityValue()
	if !ok {
		return Quantity{}, false, err
	}
	q, ok := o.quantityOf(val)
	return q, ok, nil
}

// OverflowingQuantity converts a FHIR Quantity whose value is beyond
// DecimalDigits, which AsQuantity reports as ErrDecimalRange, for what its
// unit alone decides (#232): the quantity holds the value as read, and
// nothing may compute with it.
func (o *ObjectValue) OverflowingQuantity() (Quantity, bool) {
	if _, _, err := o.quantityValue(); !errors.Is(err, ErrDecimalRange) {
		return Quantity{}, false
	}
	valueBytes, _, _, err := jsonparser.Get(o.data, "value")
	if err != nil {
		return Quantity{}, false
	}
	val, err := ReadDecimal(string(valueBytes))
	if err != nil {
		return Quantity{}, false
	}
	return o.quantityOf(val.Value())
}

// quantityOf es el valor de un Quantity FHIR con su unidad, sobre un objeto que
// quantityValue ya leyó como cantidad: el tipo lo decide él. Sin code ni unit
// la unidad es DefaultQuantityUnit ('1'); un code o unit vacío cuenta como
// ausente.
func (o *ObjectValue) quantityOf(val decimal.Decimal) (Quantity, bool) {
	// Prefer "code" over "unit": code carries the computable UCUM symbol ("mg"),
	// while unit is a human-readable display ("milligram") that no unit
	// conversion can interpret. Fall back to unit when there is no code.
	unit, hasCode := o.stringField("code")
	hasCode = hasCode && unit != ""
	if !hasCode {
		unit, _ = o.stringField("unit")
		if unit == "" {
			unit = DefaultQuantityUnit
		}
	}

	// FHIR maps time-valued UCUM codes onto FHIRPath's calendar keywords as part
	// of this conversion, and conditions the mapping on the quantity declaring
	// UCUM as its system: "The Mapping from FHIR Quantity to FHIRPath
	// System.Quantity can only be applied if the FHIR Quantity has a UCUM code —
	// i.e. a system of http://unitsofmeasure.org, and a code is present."
	if hasCode {
		if system, _ := o.stringField("system"); system == UCUMSystem {
			if keyword, mapped := CalendarUnitForUCUMCode(unit); mapped {
				unit = keyword
			}
		}
	}

	return NewQuantityFromDecimal(val, unit), true
}

// quantityTypes are the FHIR types that map to a System.Quantity: Quantity and
// the types that profile it. Without a model an object is a Quantity when it
// has a numeric value beside a unit, a code or a system, see quantityType, and
// one with a numeric value alone is of no known type.
//
// La lista se escribe a mano porque types no tiene modelo y
// NewObjectValueWithType es público; corpusdiff/TestQuantityTypesAreTheSpecifications
// y conformance/TestQuantityTypesFollowTheModels la atan a los paquetes core
// (excepción a la regla 5 en CONFORMANCE.md, FP-29).
var quantityTypes = map[string]bool{
	"Quantity": true, "SimpleQuantity": true, "MoneyQuantity": true,
	"Age": true, "Distance": true, "Duration": true, "Count": true,
}

// QuantityBound reported [ErrQuantityBound] for a FHIR Quantity with a
// comparator.
//
// Deprecated: a quantity with a comparator now converts to its value, and
// this returns nil.
func (o *ObjectValue) QuantityBound() error {
	return nil
}

// MoneyEqual compares two Money values by their amount and currency, and
// reports false for anything that is not a Money on both sides. A Money is no
// quantity, so it would otherwise compare as an object, by its JSON as
// written; 30 USD is 30.0 USD however each was written, and is not 30 EUR.
func MoneyEqual(left, right *ObjectValue) (equal, ok bool) {
	la, lc, lok := left.money()
	ra, rc, rok := right.money()
	if !lok || !rok {
		return false, false
	}
	return bytes.Equal(lc, rc) && sameAmount(la, ra), true
}

// money lee el monto y la moneda de un Money: ver moneyFields.
func (o *ObjectValue) money() (amount, currency []byte, ok bool) {
	// La mayoría de los objetos que se comparan no son Money: sus bytes los
	// descartan antes que un análisis. Una clave escrita con escape
	// ("\u0063urrency") no se halla por los bytes de su nombre: pasa a la lectura
	// decodificada el objeto con un escape \u00XX de una letra de "value", y uno
	// con un escape en una clave propia, que scanOwnKeys deja a jsonparser.Get.
	if !o.mayBeQuantityOrMoney() {
		return nil, nil, false
	}
	return o.moneyFields()
}

// moneyFields lee el monto y la moneda de un objeto que puede ser Money, como
// los escribe el JSON y sin copiarlos: el monto, un número; la moneda, una
// cadena, decodificada solo si tiene un escape. Un monto con un exponente que
// ReadDecimal no lee no es un Money.
func (o *ObjectValue) moneyFields() (amount, currency []byte, ok bool) {
	currency, dataType, _, err := jsonparser.Get(o.data, "currency")
	if err != nil || dataType != jsonparser.String {
		return nil, nil, false
	}
	amount, dataType, _, err = jsonparser.Get(o.data, "value")
	if err != nil || dataType != jsonparser.Number || !jsonNumber(amount) {
		return nil, nil, false
	}
	if bytes.ContainsAny(amount, "eE") {
		if _, err := ReadDecimal(string(amount)); err != nil {
			return nil, nil, false
		}
	}
	if bytes.IndexByte(currency, '\\') >= 0 {
		currency = []byte(decodeJSONString(currency))
	}
	return amount, currency, true
}

// sameAmount compara dos montos de Money, números JSON, por su valor exacto,
// también más allá de la cota. Sin exponente, casi siempre, los compara sus
// cifras, sin leerlos como decimales.
func sameAmount(a, b []byte) bool {
	if bytes.ContainsAny(a, "eE") || bytes.ContainsAny(b, "eE") {
		l, lerr := ReadDecimal(string(a))
		r, rerr := ReadDecimal(string(b))
		return lerr == nil && rerr == nil && CompareDecimals(l.Value(), r.Value()) == 0
	}
	return sameAmountText(a, b)
}

// sameAmountText compara dos números JSON sin exponente: valen lo mismo si
// sus partes enteras sin ceros delante y sus fracciones sin ceros al final son
// las mismas, y su signo, salvo en el cero (-0.0 = 0).
func sameAmountText(a, b []byte) bool {
	aNegative, aWhole, aFraction := amountParts(a)
	bNegative, bWhole, bFraction := amountParts(b)
	if !bytes.Equal(aWhole, bWhole) || !bytes.Equal(aFraction, bFraction) {
		return false
	}
	return aNegative == bNegative || len(aWhole)+len(aFraction) == 0
}

// amountParts da el signo, la parte entera sin ceros delante y la fracción
// sin ceros al final de un número JSON sin exponente.
func amountParts(text []byte) (negative bool, whole, fraction []byte) {
	if text[0] == '-' {
		negative, text = true, text[1:]
	}
	whole, fraction, _ = bytes.Cut(text, []byte("."))
	return negative, bytes.TrimLeft(whole, "0"), bytes.TrimRight(fraction, "0")
}

// quantityValue reads the value of a FHIR Quantity: a number, on an object that
// is not a Money. A Money has a value too, but its currency is no unit, and
// mapping it with none made a sum of money comparable to a mass.
//
// A value beyond the decimals this engine holds is reported as
// ErrDecimalRange: the object is a quantity, but its value overflows.
//
// Solo una cantidad por su tipo se lee así, también más allá de la cota: un
// objeto con modelo que no es Quantity (una adjudicación) no desborda como una.
func (o *ObjectValue) quantityValue() (decimal.Decimal, bool, error) {
	// Solo una cantidad se convierte, como en el validador de HL7, que mapea
	// los tipos llamados Quantity y ningún otro: una adjudicación también
	// tiene un valor numérico, y leídas como cantidades dos con el mismo valor
	// eran iguales sin importar su categoría. Un objeto de tipo desconocido,
	// un valor solo y sin modelo, puede serlo y se convierte como antes. El
	// tipo se pregunta antes que el valor, para que uno más allá de la cota no
	// sea un desborde (027, A6)
	if t := o.Type(); t != typeObject && !quantityTypes[t] {
		return decimal.Decimal{}, false, nil
	}
	valueBytes, dataType, _, err := jsonparser.Get(o.data, "value")
	if err != nil || dataType != jsonparser.Number || !jsonNumber(valueBytes) {
		return decimal.Decimal{}, false, nil
	}
	if _, isMoney := o.stringField("currency"); isMoney {
		return decimal.Decimal{}, false, nil
	}
	// Se lee como Get lee cualquier decimal de un recurso, para que un cero
	// escrito más allá de la cota sea un cero
	val, err := ReadDecimal(string(valueBytes))
	if err != nil {
		return decimal.Decimal{}, false, nil
	}
	if !InDecimalRange(val.Value()) {
		return decimal.Decimal{}, false, fmt.Errorf("%w: %.40s", ErrDecimalRange, valueBytes)
	}
	return val.Value(), true, nil
}

package types

import (
	"bytes"

	"github.com/buger/jsonparser"
)

// equivalentJSON reports whether two JSON objects are equivalent: "For complex
// types, equivalence requires all child properties to be equivalent,
// recursively." Each child is read as navigation reads it and compared with
// the equivalence of its type — a string ignoring case, any whitespace
// character for any other, no run collapsed, a decimal as decimals are
// equivalent, a date as dates are — and a child that repeats is compared as ~
// compares collections, in any order.
//
// A child present on one side only is not equivalent, as an empty collection
// is not equivalent to a non-empty one; a null, or an array of nothing but
// nulls, counts as absent, as navigation reads nothing there. An element
// written as {} is read as an item, and is a child. The element beside a
// primitive that holds no value adds nothing to the primitive, as in the HL7
// validator, and counts as absent too. The names compared are those of both
// objects, each once, so that the answer is the same in either direction.
//
// The comparison reads the two texts and writes to no object: either may be
// shared with other goroutines. A child written alike on both sides is
// equivalent unread, and a string that is no date compares as written, so
// most pairs, alike or not, are told apart without reading a value.
func equivalentJSON(a, b []byte) bool {
	if sameJSON(a, b) {
		return true
	}
	left, ok := parseJSONObject(a)
	if !ok {
		return false
	}
	right, ok := parseJSONObject(b)
	return ok && equivalentObjects(&left, &right)
}

// equivalentObjects compares two objects' children, read once. A primitive
// and the element FHIR writes beside it, given and _given, are one child,
// whose items, each value with the element at its position, pair in any
// order: see equivalentNamed.
func equivalentObjects(left, right *jsonObject) bool {
	if left.hasElements() || right.hasElements() {
		return everyName(left, right, true)
	}
	if len(left.children) != len(right.children) {
		return false
	}
	for i, l := range left.children {
		r, found := right.find(l.key, i)
		if !found || !equivalentChildren(l, r) {
			return false
		}
	}
	return true
}

// everyName compares two objects name by name, with equivalentNamed or with
// equalNamed, for each name either writes, a value or an element: the names of
// both, each once, so that the answer does not depend on which object is asked
// first. (The comparison is not passed as a function: the objects would leave
// the stack.)
func everyName(left, right *jsonObject, equivalent bool) bool {
	same := func(name []byte) bool {
		if equivalent {
			return equivalentNamed(left, right, name)
		}
		return equalNamed(left, right, name)
	}
	for _, l := range left.children {
		name, isElement := elementOf(l.key)
		if !isElement {
			name = l.key
		} else if _, found := left.valueOf(name); found {
			continue // compared with its primitive
		}
		if !same(name) {
			return false
		}
	}
	for _, r := range right.children {
		name, isElement := elementOf(r.key)
		if !isElement {
			name = r.key
		} else if _, found := right.valueOf(name); found {
			continue
		}
		if left.holds(name) {
			continue // compared above
		}
		if !same(name) {
			return false
		}
	}
	return true
}

// equivalentNamed compares the child a name stands for on each side: each
// item, a value with the element at its position, pairs with an unused
// equivalent item on the other side, in any order, as ~ between collections
// pairs. An extension on the second given is not one on the first.
func equivalentNamed(left, right *jsonObject, name []byte) bool {
	lv, lok, le, leok := left.namedChildren(name)
	rv, rok, re, reok := right.namedChildren(name)
	if !leok && !reok {
		return lok && rok && equivalentChildren(lv, rv)
	}
	l, r := nameItems(lv, lok, le, leok), nameItems(rv, rok, re, reok)
	return len(l) == len(r) && pairItems(l, r)
}

// pairItems reports whether each item on the left pairs with an unused
// equivalent one on the right.
func pairItems(l, r []pairedItem) bool {
	// Items written alike pair first, as pairInAnyOrder pairs values: with
	// decimals, whose equivalence is not transitive, pairing greedily from
	// the first would miss what pairing the values alone finds
	used := make([]bool, len(r))
	paired := make([]bool, len(l))
	for i, item := range l {
		for j, candidate := range r {
			if !used[j] && optionalAlike(item.value, candidate.value) &&
				optionalAlike(item.element, candidate.element) {
				used[j], paired[i] = true, true
				break
			}
		}
	}
	for i, item := range l {
		if paired[i] {
			continue
		}
		matched := false
		for j, candidate := range r {
			if !used[j] && equivalentOptional(item.value, candidate.value) &&
				equivalentOptional(item.element, candidate.element) {
				used[j], matched = true, true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// optionalAlike reports two values written alike, either of which may be
// absent.
func optionalAlike(left, right *childValue) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return writtenAlike(left.data, left.dataType, right.data, right.dataType)
}

// nameItems lists the items of a name, each value with the element at its
// position, as = and ~ both read them and as navigation counts them. A
// position is an item when it holds a value or an element. An element that
// holds no value adds nothing beside a value, as parseJSONObject has it, but
// beside a null it is the item, a primitive with no value, as in the HL7
// validator; a null beside a null is no item.
func nameItems(value jsonChild, valueFound bool, element jsonChild, elementFound bool) []pairedItem {
	values, elements := positionalValues(value, valueFound), positionalValues(element, elementFound)
	var items []pairedItem
	for i := range max(len(values), len(elements)) {
		var item pairedItem
		if i < len(values) && values[i].dataType != jsonparser.Null {
			item.value = &values[i]
		}
		if i < len(elements) && elements[i].dataType != jsonparser.Null &&
			(item.value == nil || !holdsNoValue(elements[i].data, elements[i].dataType)) {
			item.element = &elements[i]
		}
		if item.value != nil || item.element != nil {
			items = append(items, item)
		}
	}
	return items
}

// equivalentOptional compares two values either of which may be absent.
func equivalentOptional(left, right *childValue) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return writtenAlike(left.data, left.dataType, right.data, right.dataType) ||
		valuesEquivalent(*left, *right)
}

// jsonChild is one child property as written: its key, JSON text and type.
type jsonChild struct {
	key      []byte
	data     []byte
	dataType jsonparser.ValueType
}

// jsonObject is an object's children as written, with an index by key once it
// has more than a few: the other side's keys may stand in another order.
type jsonObject struct {
	children []jsonChild
	index    map[string]int
}

// indexedChildren is how many children an object has before its children are
// found by an index rather than by reading them in turn.
const indexedChildren = 16

// parseJSONObject reads the children of a JSON object in the order written,
// leaving out the ones navigation reads nothing from, a null and an array of
// nothing but nulls, and the element beside a primitive that adds nothing to its values:
// see addsNothing. A key written twice, which no valid resource has, is read
// where it first stands, as navigation reads it.
func parseJSONObject(data []byte) (jsonObject, bool) {
	return parseJSONObjectInto(make([]jsonChild, 0, 8), data)
}

// parseJSONObjectInto is parseJSONObject reading the children into the storage
// given, empty, which it grows if it holds too few: a caller that reads many
// objects reads them all into one.
func parseJSONObjectInto(children []jsonChild, data []byte) (jsonObject, bool) {
	object := jsonObject{children: children}
	besides := 0
	err := jsonparser.ObjectEach(data, func(key, value []byte, dataType jsonparser.ValueType, _ int) error {
		dataType = readAs(value, dataType)
		if _, seen := object.find(key, len(object.children)); seen {
			return nil
		}
		if dataType == jsonparser.Null || dataType == jsonparser.Array && nullsOnly(value) {
			return nil
		}
		if _, isElement := elementOf(key); isElement {
			besides++
		}
		object.add(jsonChild{key: key, data: value, dataType: dataType})
		return nil
	})
	if err != nil || besides == 0 {
		return object, err == nil
	}

	// The element beside a primitive is told by the value beside it, which
	// the object may hold before it or after: looked up among the children
	// once they are all read, so that each is found in the index rather than
	// by reading the object again
	kept := jsonObject{children: make([]jsonChild, 0, len(object.children))}
	for _, child := range object.children {
		if name, isElement := elementOf(child.key); isElement {
			value, _ := object.valueOf(name)
			if addsNothing(child, value) {
				continue
			}
		}
		kept.add(child)
	}
	return kept, true
}

// add appends a child, indexing the children once there are enough of them.
func (o *jsonObject) add(child jsonChild) {
	o.children = append(o.children, child)
	switch {
	case o.index != nil:
		o.index[string(child.key)] = len(o.children) - 1
	case len(o.children) > indexedChildren:
		o.index = make(map[string]int, 2*len(o.children))
		for i, c := range o.children {
			o.index[string(c.key)] = i
		}
	}
}

// find returns the child with a key, looking first where the other side has
// it, as one serializer writes keys in one order.
func (o *jsonObject) find(key []byte, at int) (jsonChild, bool) {
	if at < len(o.children) && bytes.Equal(o.children[at].key, key) {
		return o.children[at], true
	}
	if o.index != nil {
		i, ok := o.index[string(key)]
		if !ok {
			return jsonChild{}, false
		}
		return o.children[i], true
	}
	for _, child := range o.children {
		if bytes.Equal(child.key, key) {
			return child, true
		}
	}
	return jsonChild{}, false
}

// addsNothing reports an element beside a primitive, _given beside given,
// that holds no value and stands only beside values: given "J" with _given
// [{}] is given "J", as in the HL7 validator. One beside a null is the item
// there, and is kept. value is the primitive's child, the zero jsonChild
// where there is none; a null, or an array of nothing but nulls, is none.
func addsNothing(element, value jsonChild) bool {
	if !holdsNoValue(element.data, element.dataType) {
		return false
	}

	if element.dataType != jsonparser.Array {
		return value.key != nil && value.dataType != jsonparser.Array
	}

	var values []jsonparser.ValueType
	if value.key != nil && value.dataType == jsonparser.Array {
		//nolint:errcheck // An array that does not parse stands beside nothing
		jsonparser.ArrayEach(value.data, func(item []byte, dataType jsonparser.ValueType, _ int, _ error) {
			values = append(values, readAs(item, dataType))
		})
	}
	beside := true
	i := 0
	//nolint:errcheck // An array that does not parse holds no value, as holdsNoValue found
	jsonparser.ArrayEach(element.data, func(item []byte, dataType jsonparser.ValueType, _ int, _ error) {
		if readAs(item, dataType) != jsonparser.Null && (i >= len(values) || values[i] == jsonparser.Null) {
			beside = false
		}
		i++
	})
	return beside
}

// nullsOnly reports a JSON array whose elements, if any, are all null.
func nullsOnly(data []byte) bool {
	nulls := true
	//nolint:errcheck // An array that does not parse is compared as written
	jsonparser.ArrayEach(data, func(item []byte, dataType jsonparser.ValueType, _ int, _ error) {
		if readAs(item, dataType) != jsonparser.Null {
			nulls = false
		}
	})
	return nulls
}

// equivalentChildren compares two child properties, each a single value or an
// array, as collections: a single value is a collection of one.
func equivalentChildren(left, right jsonChild) bool {
	if writtenAlike(left.data, left.dataType, right.data, right.dataType) {
		return true
	}
	if left.dataType != jsonparser.Array && right.dataType != jsonparser.Array {
		return rawEquivalent(left.data, left.dataType, right.data, right.dataType)
	}
	l, ok := childValues(left)
	if !ok {
		return false
	}
	r, ok := childValues(right)
	return ok && len(l) == len(r) && pairInAnyOrder(l, r)
}

// pairInAnyOrder reports whether each value on the left pairs with an unused
// equivalent one on the right, taking the first that is, as ~ between
// collections does. Values written alike pair first, which reads nothing, so
// repeats in another order pair unread. Pairing is greedy: where equivalence
// is not transitive, as between decimals, which round, an order that pairs
// differently can answer differently.
func pairInAnyOrder(l, r []childValue) bool {
	used := make([]bool, len(r))
	paired := make([]bool, len(l))
	for i, item := range l {
		for j, candidate := range r {
			if !used[j] && writtenAlike(item.data, item.dataType, candidate.data, candidate.dataType) {
				used[j], paired[i] = true, true
				break
			}
		}
	}
	// Objects met again and again are read once each
	leftObjects := make([]*jsonObject, len(l))
	rightObjects := make([]*jsonObject, len(r))
	for i, item := range l {
		if paired[i] {
			continue
		}
		matched := false
		for j, candidate := range r {
			if used[j] {
				continue
			}
			if itemsEquivalent(item, candidate, leftObjects, rightObjects, i, j) {
				used[j], matched = true, true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// itemsEquivalent compara los ítems de las posiciones i y j de dos hijos que
// se repiten. Dos objetos que son Quantity se comparan como cantidades, igual
// que un hijo suelto (FP-24); cualquier otro par de objetos se compara hijo a
// hijo, leyendo cada uno una sola vez en su lugar de leftObjects o
// rightObjects.
func itemsEquivalent(item, candidate childValue, leftObjects, rightObjects []*jsonObject, i, j int) bool {
	if item.dataType != jsonparser.Object || candidate.dataType != jsonparser.Object {
		return valuesEquivalent(item, candidate)
	}
	if lq, rq, ok := quantityItems(item, candidate); ok {
		return lq.Equivalent(rq)
	}
	lo, lok := objectAt(leftObjects, i, item.data)
	ro, rok := objectAt(rightObjects, j, candidate.data)
	return lok && rok && equivalentObjects(lo, ro)
}

// quantityItems lee dos objetos como las Quantity que son por su tipo; ok es
// false salvo que ambos lo sean.
func quantityItems(left, right childValue) (lq, rq Quantity, ok bool) {
	if !mayHoldQuantity(left.data) || !mayHoldQuantity(right.data) {
		return Quantity{}, Quantity{}, false
	}
	l, lok := nestedQuantity(jsonValue(left.data, jsonparser.Object, false)).(Quantity)
	r, rok := nestedQuantity(jsonValue(right.data, jsonparser.Object, false)).(Quantity)
	return l, r, lok && rok
}

// objectAt returns the object at a place, read the first time it is asked
// for.
func objectAt(objects []*jsonObject, at int, data []byte) (*jsonObject, bool) {
	if objects[at] == nil {
		object, ok := parseJSONObject(data)
		if !ok {
			return nil, false
		}
		objects[at] = &object
	}
	return objects[at], true
}

// valuesEquivalent compares two values of a repeating child that are not
// written alike. A missing place in a primitive array matches only another,
// which pairing written alike has already done, so here it matches nothing.
func valuesEquivalent(left, right childValue) bool {
	if left.dataType == jsonparser.Null || right.dataType == jsonparser.Null {
		return false
	}
	return rawEquivalent(left.data, left.dataType, right.data, right.dataType)
}

// writtenAlike reports two values written alike: a string as the same text,
// anything else as the same JSON apart from layout. A string's text is all
// content, its spaces included, so it is compared byte for byte.
func writtenAlike(a []byte, aType jsonparser.ValueType, b []byte, bType jsonparser.ValueType) bool {
	if aType != bType {
		return false
	}
	if aType == jsonparser.String {
		return bytes.Equal(a, b)
	}
	if shortcuts && sameJSON(a, b) {
		return true
	}
	// An array is compared by value on any text, as = compares it: that is how
	// a number outside JSON's grammar reads as the null it stands for (#238),
	// which the reading of ~ below does not
	return aType == jsonparser.Array && sameArray(a, b)
}

// sameArray compares two arrays item by item, as = compares values: numbers as
// decimals, strings as they read, objects through equalJSON, arrays in turn,
// each in its place. A nested array is not flattened, and a null is compared as
// written: it equals a null, and a number outside JSON's grammar, which reads
// as null (#238), but no other item, not even an empty array.
func sameArray(a, b []byte) bool {
	l := positionalValues(jsonChild{data: a, dataType: jsonparser.Array}, true)
	r := positionalValues(jsonChild{data: b, dataType: jsonparser.Array}, true)
	if len(l) != len(r) {
		return false
	}
	for i := range l {
		if !equalValues(l[i], r[i]) {
			return false
		}
	}
	return true
}

// rawEquivalent compares two single values from their JSON. Two strings that
// are no dates, in ASCII and without escapes, compare as written, which is what
// reading them would compare; anything else is read first, an object compared
// child by child in turn.
func rawEquivalent(a []byte, aType jsonparser.ValueType, b []byte, bType jsonparser.ValueType) bool {
	if aType == jsonparser.String && bType == jsonparser.String &&
		!looksTemporalBytes(a) && !looksTemporalBytes(b) {
		if equivalent, decided := equivalentASCII(a, b); decided {
			return equivalent
		}
	}
	return valueEquivalent(jsonValue(a, aType, false), jsonValue(b, bType, false))
}

// looksTemporalBytes is looksTemporal over a string's JSON text.
func looksTemporalBytes(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	for _, c := range data[:4] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// equivalentASCII compares two strings as String.Equivalent does, a letter in
// either case and any whitespace for any other, without reading them into
// strings. It decides only texts in ASCII without escapes, where a byte is a
// character; for any other it reports false, undecided.
func equivalentASCII(a, b []byte) (equivalent, decided bool) {
	for _, text := range [][]byte{a, b} {
		for _, c := range text {
			if c >= 0x80 || c == '\\' {
				return false, false
			}
		}
	}
	if len(a) != len(b) {
		return false, true
	}
	for i := range a {
		if !asciiEquivalent(a[i], b[i]) {
			return false, true
		}
	}
	return true, true
}

// childValue is one value of a child property, as written.
type childValue struct {
	data     []byte
	dataType jsonparser.ValueType
}

// childValues returns the values of a child property, an array's elements or
// the single value; reading them is left to the comparison, which reads only
// what it must. A null item is left out, as navigation reads nothing there;
// one with an element beside it is compared where the element is.
func childValues(child jsonChild) ([]childValue, bool) {
	if child.dataType != jsonparser.Array {
		return []childValue{{child.data, readAs(child.data, child.dataType)}}, true
	}
	var values []childValue
	_, err := jsonparser.ArrayEach(child.data, func(value []byte, dataType jsonparser.ValueType, _ int, _ error) {
		dataType = readAs(value, dataType)
		if dataType == jsonparser.Null {
			return
		}
		values = append(values, childValue{value, dataType})
	})
	return values, err == nil
}

// valueEquivalent compara dos valores leídos del JSON; un valor que no se lee
// no equivale a nada. Un valor anidado se lee de una sola manera, pregunte el
// lado que pregunte: dos objetos se comparan como ObjectValue.Equivalent, como
// cantidades solo si los dos lo son; un objeto contra un valor que no lo es,
// como cantidad si lo es y si no no equivalen, así que un número nunca llega a
// Integer.Equal con un objeto (FP-25).
func valueEquivalent(left, right Value) bool {
	if left == nil || right == nil {
		return false
	}
	_, leftObject := left.(*ObjectValue)
	_, rightObject := right.(*ObjectValue)
	if leftObject && rightObject {
		// Dos objetos se comparan como ObjectValue.Equivalent: como cantidades
		// solo si los dos lo son, si no hijo por hijo
		return left.Equivalent(right)
	}
	if leftObject || rightObject {
		// Un objeto contra un valor que no lo es: solo equivalen si el objeto es
		// una cantidad
		left, right = nestedQuantity(left), nestedQuantity(right)
		_, leftObject = left.(*ObjectValue)
		_, rightObject = right.(*ObjectValue)
		if leftObject || rightObject {
			return false
		}
	}
	return left.Equivalent(right)
}

// nestedQuantity lee un objeto que es Quantity por su tipo como la Quantity
// que es, y devuelve cualquier otro valor tal cual.
func nestedQuantity(value Value) Value {
	if object, ok := value.(*ObjectValue); ok {
		if q, ok := object.typedQuantity(); ok {
			return q
		}
	}
	return value
}

// equalJSON compares two JSON objects as = does: "For complex types,
// equality requires all child properties to be equal, recursively." A child is
// found by its key, wherever the object writes it, as fhirpath.js and HL7's
// Java engine both find it; a child that repeats is compared in order, "Comparison
// is order dependent"; a number is compared as a decimal, "trailing zeroes
// after the decimal are ignored", so 1 and 1.0 are equal, as fhirpath.js has
// it; a string is compared as it reads, an escaped character as the character
// itself. The children navigation reads nothing from are left out, as ~
// leaves them: see parseJSONObject.
//
// Texts alike apart from their layout are equal unread, which is how most
// pairs that are equal compare, and a pair whose keys stand in one order and
// that differs in a value is unequal unread, which is how most pairs that
// differ compare: see orderedEqual. Only the rest, keys in another order among
// them, are read child by child.
func equalJSON(a, b []byte) bool {
	if shortcuts {
		if sameJSON(a, b) {
			return true
		}
		if equal, decided := orderedEqualFromDifference(a, b); decided {
			return equal
		}
	}
	left, ok := parseJSONObject(a)
	if !ok {
		return false
	}
	right, ok := parseJSONObject(b)
	return ok && equalObjects(&left, &right)
}

// equalObjects compares two parsed objects child by child, by name. A
// primitive and the element FHIR writes beside it, given and _given, are one
// child: each value is compared with the element at its own position, so
// that an extension on the second given is not one on the first. The names
// are those of both objects, each once: see everyName.
func equalObjects(left, right *jsonObject) bool {
	if left.hasElements() || right.hasElements() {
		return everyName(left, right, false)
	}
	if len(left.children) != len(right.children) {
		return false
	}
	for i, l := range left.children {
		r, found := right.find(l.key, i)
		if !found || !equalChildren(l, r) {
			return false
		}
	}
	return true
}

// elementOf reads a key as FHIR JSON does: _x is the element of the name x,
// for any x that is not empty, and never the value of a name _x. Every other
// key, "" and "_" among them, is the value of the name it spells. Every reader
// of equality takes its keys through this rule, so that two objects have the
// names they have however they are compared.
func elementOf(key []byte) (name []byte, isElement bool) {
	if len(key) > 1 && key[0] == '_' {
		return key[1:], true
	}
	return nil, false
}

// hasElements reports an object that writes an element beside a primitive.
func (o *jsonObject) hasElements() bool {
	for _, child := range o.children {
		if _, isElement := elementOf(child.key); isElement {
			return true
		}
	}
	return false
}

// valueOf finds the value of a name: the child under its own key, unless that
// key is an element's, as _a is, whose name is a.
func (o *jsonObject) valueOf(name []byte) (jsonChild, bool) {
	if _, isElement := elementOf(name); isElement {
		return jsonChild{}, false
	}
	return o.find(name, len(o.children))
}

// elementFor finds the element of a name, the child under "_" and the name.
// The empty name has none, for "_" is not its element.
func (o *jsonObject) elementFor(name []byte) (jsonChild, bool) {
	if len(name) == 0 {
		return jsonChild{}, false
	}
	var buf [64]byte
	return o.find(append(append(buf[:0], '_'), name...), len(o.children))
}

// namedChildren finds the value and the element of a name.
func (o *jsonObject) namedChildren(name []byte) (value jsonChild, valueFound bool, element jsonChild, elementFound bool) {
	value, valueFound = o.valueOf(name)
	element, elementFound = o.elementFor(name)
	return value, valueFound, element, elementFound
}

// holds reports an object that writes a name, as a value or as an element.
func (o *jsonObject) holds(name []byte) bool {
	_, valueFound, _, elementFound := o.namedChildren(name)
	return valueFound || elementFound
}

// equalNamed compares the child a name stands for on each side: its values,
// and the elements beside them where either side writes any. A name one side
// does not write has no items there.
func equalNamed(left, right *jsonObject, name []byte) bool {
	lv, lok, le, leok := left.namedChildren(name)
	rv, rok, re, reok := right.namedChildren(name)
	if !leok && !reok {
		return lok && rok && equalChildren(lv, rv)
	}
	l, r := nameItems(lv, lok, le, leok), nameItems(rv, rok, re, reok)
	if len(l) != len(r) {
		return false
	}
	for i := range l {
		if !equalOptional(l[i].value, r[i].value) || !equalOptional(l[i].element, r[i].element) {
			return false
		}
	}
	return true
}

// pairedItem is a primitive's value and the element beside it at one
// position, either nil where none is written.
type pairedItem struct {
	value, element *childValue
}

// positionalValues lists a child's values by position, nulls kept, a single
// value as one.
func positionalValues(child jsonChild, found bool) []childValue {
	switch {
	case !found:
		return nil
	case child.dataType != jsonparser.Array:
		return []childValue{{child.data, readAs(child.data, child.dataType)}}
	}
	var values []childValue
	//nolint:errcheck // An array that does not parse lists what it read
	jsonparser.ArrayEach(child.data, func(value []byte, dataType jsonparser.ValueType, _ int, _ error) {
		values = append(values, childValue{value, readAs(value, dataType)})
	})
	return values
}

// equalOptional compares two values either of which may be absent.
func equalOptional(left, right *childValue) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return equalValues(*left, *right)
}

// equalChildren compares a child's values on each side, in order.
func equalChildren(left, right jsonChild) bool {
	if writtenAlike(left.data, left.dataType, right.data, right.dataType) {
		return true
	}
	l, ok := childValues(left)
	if !ok {
		return false
	}
	r, ok := childValues(right)
	if !ok || len(l) != len(r) {
		return false
	}
	for i := range l {
		if !equalValues(l[i], r[i]) {
			return false
		}
	}
	return true
}

// equalValues compares two values of a child as = does.
func equalValues(left, right childValue) bool {
	if left.dataType != right.dataType {
		return false
	}
	switch left.dataType {
	case jsonparser.Object:
		return equalJSON(left.data, right.data)
	case jsonparser.Number:
		l, lerr := decodeDecimal(string(left.data))
		r, rerr := decodeDecimal(string(right.data))
		return lerr == nil && rerr == nil && CompareDecimals(l, r) == 0
	case jsonparser.String:
		if bytes.Equal(left.data, right.data) {
			return true
		}
		l, lerr := jsonparser.ParseString(left.data)
		r, rerr := jsonparser.ParseString(right.data)
		return lerr == nil && rerr == nil && l == r
	case jsonparser.Array:
		return sameArray(left.data, right.data)
	case jsonparser.Null:
		return true
	}
	return bytes.Equal(left.data, right.data)
}

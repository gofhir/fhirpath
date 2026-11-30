package types

import (
	"sync"
	"testing"
)

// ownKeysCases son objetos con y sin "value" propio, anidado, con escape, con
// moneda y mal formados: lo que ownKeys guarda tiene que ser lo que se lee.
var ownKeysCases = []string{
	`{"value":10,"currency":"USD"}`,
	`{"value":1,"unit":"g","system":"http://unitsofmeasure.org","code":"g"}`,
	`{"value":"10","currency":"USD"}`,
	`{"currency":"USD"}`,
	`{"resourceType":"Patient","identifier":[{"system":"urn:s","value":"123"}]}`,
	`{"resourceType":"Patient","extension":[{"url":"u","valueQuantity":{"value":3}}]}`,
	`{"id":"p-1"}`,
	"{\"\\u0076alue\":1,\"curre\\u006Ecy\":\"EUR\"}",
	`{"x"]"value":10,"currency":"USD"}`,
	`{"value":1e999999999999,"currency":null}`,
	`{"value":-0.0}`,
	`{"a":{"value":1},"currency":"USD"}`,
}

// readOwnKeysUncached es la respuesta sin caché: las dos etapas de siempre.
func readOwnKeysUncached(o *ObjectValue) (number, hasCurrency bool) {
	if !o.mayHaveValueKey() {
		return false, false
	}
	return o.readOwnKeys()
}

// Un objeto privado guarda lo que lee de sus claves propias y lo responde igual
// en la segunda lectura; role, que otros goroutines leen, no cambia.
func TestPrivateObjectKeepsItsOwnKeys(t *testing.T) {
	for _, s := range ownKeysCases {
		want, wantCurrency := readOwnKeysUncached(NewObjectValue([]byte(s)))
		for _, typeName := range []string{"", "string"} {
			o := NewObjectValueWithType([]byte(s), typeName)
			o.role |= roleRoot
			before := o.role
			o.MarkPrivate()
			for pass := 1; pass <= 2; pass++ {
				if n, c := o.ownKeys(); n != want || c != wantCurrency {
					t.Errorf("%s (%q) pass %d: ownKeys = %v, %v; want %v, %v", s, typeName, pass, n, c, want, wantCurrency)
				}
				if got := o.mayBeQuantityOrMoney(); got != want {
					t.Errorf("%s (%q) pass %d: mayBeQuantityOrMoney = %v; want %v", s, typeName, pass, got, want)
				}
			}
			if o.kept&keptOwnKeysRead == 0 {
				t.Errorf("%s (%q): a private object keeps what it read", s, typeName)
			}
			if o.role != before {
				t.Errorf("%s (%q): role %b became %b: other goroutines read it", s, typeName, before, o.role)
			}
			if (typeName != "") != o.Valueless() || o.role&roleRoot == 0 {
				t.Errorf("%s (%q): Valueless or root mark lost", s, typeName)
			}
		}
	}
}

// Un objeto que no es privado ni guarda caché solo se lee: ownKeys no escribe
// nada en él, y responde igual.
func TestSharedObjectWritesNoOwnKeys(t *testing.T) {
	for _, s := range ownKeysCases {
		o := NewObjectValue([]byte(s))
		want, wantCurrency := readOwnKeysUncached(o)
		for pass := 1; pass <= 2; pass++ {
			if n, c := o.ownKeys(); n != want || c != wantCurrency {
				t.Errorf("%s pass %d: ownKeys = %v, %v; want %v, %v", s, pass, n, c, want, wantCurrency)
			}
		}
		if o.role != 0 || o.kept != 0 {
			t.Errorf("%s: a shared object wrote role %b, kept %b", s, o.role, o.kept)
		}
	}
}

// Un objeto que guarda caché es privado también: guarda lo que lee.
func TestCachingObjectKeepsItsOwnKeys(t *testing.T) {
	o := NewObjectValue([]byte(`{"value":10,"currency":"USD"}`))
	o.caching = true
	if n, c := o.ownKeys(); !n || !c {
		t.Fatalf("ownKeys = %v, %v", n, c)
	}
	if o.kept&keptOwnKeysRead == 0 {
		t.Error("a caching object keeps what it read")
	}
}

// Varios goroutines leen un objeto compartido a la vez; con -race, una
// escritura en él aparece como carrera.
func TestSharedObjectOwnKeysConcurrentReads(t *testing.T) {
	o := NewObjectValue([]byte(`{"resourceType":"Patient","identifier":[{"value":"1"}],"value":2}`))
	other := NewObjectValue([]byte(`{"value":2,"unit":"g"}`))
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				_ = o.mayBeQuantityOrMoney()
				_ = o.Equal(other)
			}
		}()
	}
	wg.Wait()
}

// El contador de lecturas de campos y lo que ownKeys guarda comparten un byte:
// ninguno pisa al otro, en cualquier orden. ownKeys se llama en la lectura
// número at (0 antes de la primera) de tres campos distintos; después, lo
// guardado sigue ahí sin volver a leerlo, y el objeto quedó indexado.
func TestOwnKeysAndFieldReadsShareKept(t *testing.T) {
	data := []byte(`{"value":10,"currency":"USD","id":"m1","extension":[{"url":"u"}]}`)
	fields := []string{"id", "currency", "value"}
	for at := 0; at <= len(fields); at++ {
		o := NewObjectValue(data)
		o.MarkPrivate()
		for i, field := range fields {
			if i == at {
				o.ownKeys()
			}
			if len(o.GetCollection(field)) != 1 {
				t.Fatalf("GetCollection(%s) found nothing", field)
			}
		}
		if at == len(fields) {
			o.ownKeys()
		}
		if o.index == nil {
			t.Errorf("at %d: an object read three times is indexed", at)
		}
		if o.kept&(keptOwnKeysRead|keptOwnValueNumber|keptOwnCurrency) != keptOwnKeysRead|keptOwnValueNumber|keptOwnCurrency {
			t.Errorf("at %d: kept %b lost the own keys", at, o.kept)
		}
		if n, c := o.ownKeys(); !n || !c {
			t.Errorf("at %d: ownKeys = %v, %v", at, n, c)
		}
	}
	// Un objeto que no se puede indexar queda marcado, y ownKeys no lo desmarca
	o := NewObjectValue([]byte(`{"value":10,"currency":"USD"`))
	o.MarkPrivate()
	o.setReads(unindexed)
	o.ownKeys()
	if o.reads() != unindexed {
		t.Errorf("reads = %b; want unindexed", o.reads())
	}
}

// Un objeto privado cuyos campos se listan (eachKey) dos veces se indexa a la
// tercera, como en main: la cuenta llega a 2 sin confundirse con unindexed.
func TestEachKeyIndexesOnTheThirdListing(t *testing.T) {
	o := NewObjectValue([]byte(`{"value":10,"currency":"USD","id":"m1"}`))
	o.MarkPrivate()
	for listing := 1; listing <= 3; listing++ {
		o.eachKey(func([]byte) {})
		if indexed := o.index != nil; indexed != (listing == 3) {
			t.Errorf("listing %d: indexed = %v", listing, indexed)
		}
	}
}

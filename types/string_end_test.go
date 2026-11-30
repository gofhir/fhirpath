package types

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"
)

// stringEndAtByBytes es la lectura de referencia: byte a byte, una barra
// escapa el byte que sigue.
func stringEndAtByBytes(data []byte, i int) int {
	for j := i + 1; j < len(data); j++ {
		switch data[j] {
		case '"':
			return j
		case '\\':
			j++
		}
	}
	return -1
}

// stringEndAt responde como la lectura byte a byte: cadenas cortas y largas,
// con barras y comillas en cada posición de una palabra de 8 bytes, sin
// cerrar, con bytes no ASCII y con el byte 0x80 y sus vecinos, que un truco de
// bits podría confundir con una comilla o una barra.
func TestStringEndAtAgreesWithByteRead(t *testing.T) {
	alphabet := []byte{'a', '"', '\\', 'x', 0x80, 0xa2, 0xdc, 0x21, 0x23, 0x5b, 0x5d, 0x22 ^ 0x80, 0x5c ^ 0x80, 0xff, 0x00, 0x01}
	check := func(data []byte) {
		t.Helper()
		for i := range data {
			if data[i] != '"' {
				continue
			}
			if got, want := stringEndAt(data, i), stringEndAtByBytes(data, i); got != want {
				t.Fatalf("stringEndAt(%q, %d) = %d; want %d", data, i, got, want)
			}
		}
	}
	for _, s := range []string{`""`, `"a"`, `"\""`, `"\\"`, `"\\\"x"`, `"abc`, `"` + strings.Repeat("a", 40) + `"`,
		`"` + strings.Repeat(`\"`, 30) + `"`, `"` + strings.Repeat("é", 20) + `\\"`} {
		check([]byte(s))
	}
	r := rand.New(rand.NewPCG(27, 5))
	for range 20000 {
		n := 1 + r.IntN(70)
		data := make([]byte, n)
		data[0] = '"'
		for k := 1; k < n; k++ {
			if r.IntN(4) == 0 {
				data[k] = alphabet[r.IntN(len(alphabet))]
			} else {
				data[k] = byte('a' + r.IntN(26))
			}
		}
		check(data)
	}
}

// FuzzStringEndAt compara con la lectura byte a byte en cualquier entrada.
func FuzzStringEndAt(f *testing.F) {
	for _, s := range []string{`"a"`, `"\""`, `"` + strings.Repeat(`a\"`, 12) + `"`, "\"\x80\xa2\xdc\""} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for i := range data {
			if data[i] == '"' {
				if got, want := stringEndAt(data, i), stringEndAtByBytes(data, i); got != want {
					t.Fatalf("stringEndAt(%q, %d) = %d; want %d", data, i, got, want)
				}
			}
		}
	})
}

// mayHaveValueKeyFromQuote es la primera etapa como se escribía antes: busca
// la clave desde su comilla. La de ahora busca desde la v y tiene que hallar
// lo mismo.
func mayHaveValueKeyFromQuote(data []byte) bool {
	for from := 0; ; {
		i := bytes.Index(data[from:], []byte(`"value"`))
		if i < 0 {
			return hasValueLetterEscape(data)
		}
		j := from + i + len(`"value"`)
		for j < len(data) && (data[j] == ' ' || data[j] == '\t' || data[j] == '\n' || data[j] == '\r') {
			j++
		}
		if j < len(data) && data[j] == ':' {
			return true
		}
		from += i + 1
	}
}

func TestMayHaveValueKeyAgreesWithTheQuoteSearch(t *testing.T) {
	pieces := []string{`"value"`, `value"`, `"value`, `":`, ` :`, "\t:", `:`, `"`, `v`, `{`, `}`, `,`, `v`, `x`, `""value":`, `"va"lue":`}
	r := rand.New(rand.NewPCG(27, 6))
	for range 30000 {
		var b strings.Builder
		for range 1 + r.IntN(8) {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		data := []byte(b.String())
		if got, want := NewObjectValue(data).mayHaveValueKey(), mayHaveValueKeyFromQuote(data); got != want {
			t.Fatalf("mayHaveValueKey(%q) = %v; want %v", data, got, want)
		}
	}
}

func FuzzMayHaveValueKey(f *testing.F) {
	for _, s := range []string{`{"value":1}`, `{"a":"value":}`, `value":`, `{"x":{"value" :2}}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if got, want := NewObjectValue(data).mayHaveValueKey(), mayHaveValueKeyFromQuote(data); got != want {
			t.Fatalf("mayHaveValueKey(%q) = %v; want %v", data, got, want)
		}
	})
}

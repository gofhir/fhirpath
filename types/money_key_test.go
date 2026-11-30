package types

import (
	"bytes"
	"fmt"
	"testing"
)

// Money written as the same amount and currency, in as many ways as JSON
// allows, shares one key; a different amount or currency does not.
func TestMoneyKeyIsNoFinerThanMoneyEqual(t *testing.T) {
	same := []string{
		`{"value":10,"currency":"USD"}`,
		`{"value":10.0,"currency":"USD"}`,
		`{"id":"a","value":10.00,"currency":"USD"}`,
		`{"currency":"USD","value":1e1}`,
		`{"currency":"USD","value":10}`,
		`{"value":10,"currency":"USD"}`,
		`{"value":10,"currency":"USD","extension":[{"url":"u","valueString":"x"}]}`,
		`{ "value" : 10 , "currency" : "USD" }`,
		// la moneda escrita con un escape es la misma
		`{"value":10,"currency":"U\u0053D"}`,
		`{"value":10,"currency":"USD"}`,
	}
	different := []string{
		`{"value":11,"currency":"USD"}`,
		`{"value":10,"currency":"EUR"}`,
		`{"value":10,"currency":"US"}`,
	}
	var w keyWriter
	keyOf := func(s string) (string, bool) {
		ok := w.write(NewObjectValue([]byte(s)))
		return string(w.buf), ok
	}
	first, ok := keyOf(same[0])
	if !ok {
		t.Fatal("a Money has a key")
	}
	for _, s := range same {
		if key, ok := keyOf(s); !ok || key != first {
			t.Errorf("%s: key %q (keyed %v), want %q", s, key, ok, first)
		}
		if eq, isMoney := MoneyEqual(NewObjectValue([]byte(same[0])), NewObjectValue([]byte(s))); !isMoney || !eq {
			t.Errorf("%s: MoneyEqual %v %v", s, eq, isMoney)
		}
	}
	for _, s := range different {
		if key, ok := keyOf(s); !ok || key == first {
			t.Errorf("%s: key %q shares the key of 10 USD", s, key)
		}
	}
}

// Through the index, at and above indexFrom, Money found as the scan finds it.
func TestMoneySetOperationsThroughTheIndex(t *testing.T) {
	for _, from := range []int{1, 1 << 30} {
		for _, n := range []int{8, 40} {
			t.Run(fmt.Sprintf("indexFrom=%d/n=%d", from, n), func(t *testing.T) {
				withIndexFrom(t, from, func() {
					items := make(Collection, 0, n)
					for i := 0; i < n; i++ {
						items = append(items, NewObjectValue([]byte(fmt.Sprintf(`{"id":"m%d","value":%d,"currency":"USD"}`, i, i%4))))
					}
					items = append(items, NewObjectValue([]byte(`{"currency":"USD","value":2.0}`)))
					if got := items.Distinct().Count(); got != 4 {
						t.Errorf("Distinct keeps %d, want 4", got)
					}
					probe := Collection{NewObjectValue([]byte(`{"value":3.00,"currency":"USD","id":"p"}`))}
					if got := items.Intersect(probe).Count(); got != 1 {
						t.Errorf("Intersect keeps %d, want 1", got)
					}
					if got := items.Exclude(probe).Distinct().Count(); got != 3 {
						t.Errorf("Exclude leaves %d distinct, want 3", got)
					}
					if got := probe.Union(items).Count(); got != 4 {
						t.Errorf("Union keeps %d, want 4", got)
					}
				})
			})
		}
	}
}

// Plan 027, ronda 3 (R3a): la clave de un monto sin exponente se escribe desde
// su texto, y es la misma que la del decimal que ReadDecimal lee de él, con
// ceros de adelante, del final, signo, punto y más cifras que un int64.
func TestMoneyAmountTextKeyIsTheDecimalKey(t *testing.T) {
	wholes := []string{"0", "1", "10", "100", "7", "120", "123456789012345678", "1234567890123456789012345", "9000000000000000000000"}
	fractions := []string{"", "0", "00", "5", "50", "05", "0001", "123456789012345678901234567890", "000000000000000000000000000000001", "1000"}
	texts := make([]string, 0, 2*len(wholes)*len(fractions)+10)
	for _, sign := range []string{"", "-"} {
		for _, whole := range wholes {
			for _, fraction := range fractions {
				text := sign + whole
				if fraction != "" {
					text += "." + fraction
				}
				texts = append(texts, text)
				value, err := ReadDecimal(text)
				if err != nil {
					t.Fatalf("%s: %v", text, err)
				}
				var fromText, fromDecimal keyWriter
				fromText.decimalText([]byte(text))
				fromDecimal.decimal(value.Value())
				if !bytes.Equal(fromText.buf, fromDecimal.buf) {
					t.Errorf("%s: text key %q, decimal key %q", text, fromText.buf, fromDecimal.buf)
				}
			}
		}
	}
	// sameAmount responde lo que CompareDecimals sobre lo que lee ReadDecimal,
	// entre todos esos montos y otros con exponente
	texts = append(texts, "1e1", "10E0", "1.0e+1", "100e-1", "0e5", "-0.0E-3", "12e-1", "1.2", "5e-400", "1e999999999999")
	for _, a := range texts {
		for _, b := range texts {
			l, lerr := ReadDecimal(a)
			r, rerr := ReadDecimal(b)
			want := lerr == nil && rerr == nil && CompareDecimals(l.Value(), r.Value()) == 0
			if got := sameAmount([]byte(a), []byte(b)); got != want {
				t.Errorf("sameAmount(%s, %s) = %v, want %v", a, b, got, want)
			}
		}
	}
}

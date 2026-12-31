package types

import (
	"fmt"
	"testing"
)

// Un número JSON más allá de int64 es un Decimal, con su valor (#289).
// jsonparser v1.1.1 dejaba pasar algunos como otro entero.
func TestANumberPastInt64IsADecimal(t *testing.T) {
	for _, text := range []string{
		"9223372036854775808", "-9223372036854775809", "18446744073709551616", "20000000000000000000",
		"23000000000000000000", "-23000000000000000000", "50000000000000000000", "99999999999999999999",
	} {
		value, ok := NewObjectValue(fmt.Appendf(nil, `{"value":%s}`, text)).Get("value")
		if !ok {
			t.Errorf("%s has no value", text)
			continue
		}
		if _, isDecimal := value.(Decimal); !isDecimal || value.String() != text {
			t.Errorf("%s reads as %s %s", text, value.Type(), value)
		}
	}
	for _, text := range []string{"9223372036854775807", "-9223372036854775808"} {
		value, _ := NewObjectValue(fmt.Appendf(nil, `{"value":%s}`, text)).Get("value")
		if _, isInteger := value.(Integer); !isInteger || value.String() != text {
			t.Errorf("%s reads as %v", text, value)
		}
	}
}

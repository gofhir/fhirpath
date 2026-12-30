package types

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

// spanLiteral escribe el instante ms (milisegundos UTC desde la época) como se
// lee en el huso dado, en minutos al este de UTC.
func spanLiteral(ms int64, offset int, layout string) string {
	sign, abs := "+", offset
	if offset < 0 {
		sign, abs = "-", -offset
	}
	local := time.UnixMilli(ms + int64(offset)*60_000).UTC()
	return fmt.Sprintf("%s%s%02d:%02d", local.Format(layout), sign, abs/60, abs%60)
}

// Una hora sin huso escrito y con uno por defecto sigue la misma regla: 10 a
// +05:30 va de 04:30Z a 05:30Z.
func TestMixedPrecisionWithADefaultOffset(t *testing.T) {
	hour := placed(t, "2020-01-01T10", 5*time.Hour+30*time.Minute)
	for _, tt := range []struct{ finer, want string }{
		{"2020-01-01T04:29Z", ">"},
		{"2020-01-01T04:45Z", "unknown"},
		{"2020-01-01T05:29:59.999Z", "unknown"},
		{"2020-01-01T05:30Z", "<"},
	} {
		finer := mustDateTime(t, tt.finer)
		if got := compareOutcome(t, hour, finer); got != tt.want {
			t.Errorf("the hour against %s: got %s, want %s", tt.finer, got, tt.want)
		}
		if got, want := compareOutcome(t, finer, hour), mirror(tt.want); got != want {
			t.Errorf("%s against the hour: got %s, want %s", tt.finer, got, want)
		}
		if tt.want != "unknown" {
			continue
		}
		for _, pair := range [][2]DateTime{{hour, finer}, {finer, hour}} {
			if _, err := compareTemporalValues(pair[0], pair[1]); !errors.Is(err, ErrPrecisionMismatch) {
				t.Errorf("%s against %s: got %v, want ErrPrecisionMismatch", pair[0], pair[1], err)
			}
		}
	}
}

// El oráculo de esta propiedad es el intervalo [start, end) que nombra el valor
// menos preciso, en milisegundos UTC y calculado aquí, sin la conversión de
// producción: un valor más preciso antes de él, después o dentro da el signo o
// ninguna respuesta.
func TestMixedPrecisionAcrossOffsetsAgainstSpans(t *testing.T) {
	const (
		minute     = int64(60_000)
		hourLayout = "2006-01-02T15"
		minLayout  = "2006-01-02T15:04"
		secLayout  = "2006-01-02T15:04:05.000"
	)
	combos := []struct {
		name                     string
		coarseLayout, fineLayout string
		span, step               int64 // ancho del intervalo y paso del valor fino
	}{
		{"hour against minute", hourLayout, minLayout, 60 * minute, minute},
		{"hour against second", hourLayout, secLayout, 60 * minute, 1},
		{"minute against second", minLayout, secLayout, minute, 1},
	}
	const classes = 6

	rng := rand.New(rand.NewSource(47))
	// Alcanzados por combinación, clase y huso con parte de hora
	reached := map[[3]int]bool{}
	for c, combo := range combos {
		for coarseOffset := -14 * 60; coarseOffset <= 14*60; coarseOffset++ {
			// Una lectura local alineada a la precisión, entre 1970 y 2106
			local := rng.Int63n(1<<32/combo.span*1000) * combo.span
			start := local - int64(coarseOffset)*minute
			end := start + combo.span
			for class := 0; class < classes; class++ {
				fine := [classes]int64{
					start - combo.step, // toca por antes
					start,              // primero dentro
					start + rng.Int63n(combo.span/combo.step)*combo.step,
					end - combo.step, // último dentro
					end,              // toca por después
					0,                // fuera, lejos
				}[class]
				if class == classes-1 {
					far := (1 + rng.Int63n(3*24*60*minute/combo.step)) * combo.step
					if rng.Intn(2) == 0 {
						fine = start - far
					} else {
						fine = end - combo.step + far
					}
				}
				want := 0
				switch {
				case fine < start:
					want = 1
				case fine >= end:
					want = -1
				}

				fineOffset := rng.Intn(2*14*60+1) - 14*60
				partHour := 0
				if coarseOffset%60 != 0 || fineOffset%60 != 0 {
					partHour = 1
				}
				reached[[3]int{c, class, partHour}] = true

				coarseText := spanLiteral(start, coarseOffset, combo.coarseLayout)
				fineText := spanLiteral(fine, fineOffset, combo.fineLayout)
				coarse, finer := mustDateTime(t, coarseText), mustDateTime(t, fineText)
				for _, dir := range []struct {
					left, right DateTime
					want        int
				}{{coarse, finer, want}, {finer, coarse, -want}} {
					got, err := compareTemporalValues(dir.left, dir.right)
					if want == 0 {
						if !errors.Is(err, ErrPrecisionMismatch) {
							t.Fatalf("%s: %s against %s = %d, %v; want unknown", combo.name, dir.left, dir.right, got, err)
						}
					} else if err != nil || got != dir.want {
						t.Fatalf("%s: %s against %s = %d, %v; want %d", combo.name, dir.left, dir.right, got, err, dir.want)
					}
				}
			}
		}
	}
	// Con husos al azar, los pares sin parte de hora son raros; se exigen los que
	// la tienen en cada clase, que es donde la elección del huso importa.
	for c, combo := range combos {
		for class := 0; class < classes; class++ {
			if !reached[[3]int{c, class, 1}] {
				t.Errorf("%s: class %d never reached with a part-hour offset", combo.name, class)
			}
		}
	}
}

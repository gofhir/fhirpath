package pairing

import (
	"math/rand/v2"
	"testing"
)

// Plan 045 (T3, T5). El oráculo es independiente: prueba todas las
// permutaciones (hasta 7) o un Kuhn recursivo sobre la matriz completa (más
// grandes).

type graph [][]bool

func (g graph) edge(i, j int) bool { return g[i][j] }

// exhaustive dice si alguna permutación empareja cada ítem de la izquierda por
// una arista.
func exhaustive(g graph) bool {
	used := make([]bool, len(g))
	var match func(i int) bool
	match = func(i int) bool {
		if i == len(g) {
			return true
		}
		for j := range g {
			if !used[j] && g[i][j] {
				used[j] = true
				if match(i + 1) {
					return true
				}
				used[j] = false
			}
		}
		return false
	}
	return match(0)
}

// kuhn es la búsqueda de caminos aumentantes de libro, sobre la matriz entera.
func kuhn(g graph) bool {
	owner := make([]int, len(g))
	for j := range owner {
		owner[j] = -1
	}
	for i := range g {
		seen := make([]bool, len(g))
		var try func(u int) bool
		try = func(u int) bool {
			for j := range g {
				if !g[u][j] || seen[j] {
					continue
				}
				seen[j] = true
				if owner[j] < 0 || try(owner[j]) {
					owner[j] = u
					return true
				}
			}
			return false
		}
		if !try(i) {
			return false
		}
	}
	return true
}

// counted es una corrida del emparejador que cuenta lo que pregunta: la pasada
// voraz y las búsquedas por separado.
type counted struct {
	m              *matcher
	got            bool
	greedy, search [][]int
	greedyN        int
	searchN        int
}

func run(g graph, limit int, alike func(i, j int) bool) counted {
	n := len(g)
	c := counted{greedy: square(n), search: square(n)}
	c.m = &matcher{
		rowLimit: limit,
		alike:    alike,
		greedy: func(i, j int) bool {
			c.greedy[i][j]++
			c.greedyN++
			return g[i][j]
		},
		search: func(i, j int) bool {
			c.search[i][j]++
			c.searchN++
			return g[i][j]
		},
		left:  make([]int, n),
		right: make([]int, n),
	}
	c.got = c.m.run()
	return c
}

func square(n int) [][]int {
	s := make([][]int, n)
	for i := range s {
		s[i] = make([]int, n)
	}
	return s
}

// check compara una corrida con el oráculo y con las cotas de D5. alike dice los
// pares "escritos igual"; las aristas son las suyas y las de g.
func check(t *testing.T, g graph, want bool, limit int, alike func(i, j int) bool) {
	t.Helper()
	n := len(g)
	c := run(g, limit, alike)
	if c.got != want {
		t.Fatalf("limit %d, alike %v, graph %v: got %v, want %v", limit, alike != nil, g, c.got, want)
	}
	if c.greedyN > n*(n+1)/2 {
		t.Fatalf("graph %v: the greedy pass asked %d times", g, c.greedyN)
	}
	if n > limit {
		if c.m.rows != nil {
			t.Fatalf("limit %d, n %d: rows allocated above the limit", limit, n)
		}
		return
	}
	for i := range n {
		for j := range n {
			if c.search[i][j] > 1 || c.greedy[i][j] > 1 {
				t.Fatalf("graph %v: (%d, %d) asked %d times by the greedy pass, %d by the searches",
					g, i, j, c.greedy[i][j], c.search[i][j])
			}
		}
	}
}

// someAlike es un conjunto al azar de aristas de donde partir: los pares
// "escritos igual".
func someAlike(r *rand.Rand, g graph) func(i, j int) bool {
	a := make(graph, len(g))
	for i := range a {
		a[i] = make([]bool, len(g))
		for j := range a[i] {
			a[i][j] = g[i][j] && r.IntN(2) == 0
		}
	}
	return a.edge
}

func randomGraph(r *rand.Rand, n int, density float64) graph {
	g := make(graph, n)
	for i := range g {
		g[i] = make([]bool, n)
		for j := range g[i] {
			g[i][j] = r.Float64() < density
		}
	}
	return g
}

func TestEveryGraphUpToFourByFour(t *testing.T) {
	r := rand.New(rand.NewPCG(45, 1))
	for n := range 5 {
		for bits := range 1 << (n * n) {
			g := make(graph, n)
			for i := range g {
				g[i] = make([]bool, n)
				for j := range g[i] {
					g[i][j] = bits&(1<<(i*n+j)) != 0
				}
			}
			want := exhaustive(g)
			check(t, g, want, maxRows, nil)
			check(t, g, want, maxRows, someAlike(r, g))
			check(t, g, want, 2, nil)
			check(t, g, want, 2, someAlike(r, g))
		}
	}
}

// Relaciones dirigidas al azar, ni simétricas ni transitivas.
func TestRandomGraphsUpToSevenBySeven(t *testing.T) {
	r := rand.New(rand.NewPCG(45, 2))
	for range 30_000 {
		g := randomGraph(r, 5+r.IntN(3), 0.15+0.5*r.Float64())
		want := exhaustive(g)
		check(t, g, want, maxRows, nil)
		check(t, g, want, maxRows, someAlike(r, g))
		check(t, g, want, 5, someAlike(r, g))
	}
}

// Más allá de una palabra de bits.
func TestRandomGraphsPastAWordOfBits(t *testing.T) {
	r := rand.New(rand.NewPCG(45, 3))
	answers := map[bool]int{}
	for range 600 {
		n := 62 + r.IntN(80)
		g := randomGraph(r, n, (1+5*r.Float64())/float64(n))
		// Con una permutación escondida en el grafo hay emparejamiento
		if r.IntN(2) == 0 {
			for i, j := range r.Perm(n) {
				g[i][j] = true
			}
		}
		want := kuhn(g)
		answers[want]++
		check(t, g, want, maxRows, nil)
		check(t, g, want, maxRows, someAlike(r, g))
		check(t, g, want, 61, nil)
	}
	if answers[true] < 100 || answers[false] < 100 {
		t.Fatalf("too few of one answer: %v", answers)
	}
}

// T5: cien ítems de la izquierda comparten noventa y nueve de la derecha, y uno
// de la derecha queda fuera de alcance. La búsqueda desde el último de la
// izquierda lo compara con los 99 usados, y cada uno de los otros 99 con el que
// queda sin visitar: 198, donde las filas completas comparan 10.000.
func TestASearchComparesOnlyWithItemsNotYetVisited(t *testing.T) {
	const n = 100
	g := make(graph, n)
	for i := range g {
		g[i] = make([]bool, n)
		for j := range n - 1 {
			g[i][j] = true
		}
	}
	c := run(g, maxRows, nil)
	if c.got {
		t.Fatal("got a pairing, the last right item has no partner")
	}
	if c.searchN > 199 {
		t.Fatalf("the search compared %d pairs, want at most 199", c.searchN)
	}
}

func TestRowsAreAllocatedOnlyByASearch(t *testing.T) {
	g := graph{{true, false}, {false, true}}
	if c := run(g, maxRows, nil); !c.got || c.m.rows != nil {
		t.Fatalf("got %v, rows %v: a greedy pairing needs none", c.got, c.m.rows)
	}
}

func TestPerfect(t *testing.T) {
	// 0 toma 0, que solo 1 puede usar: la búsqueda mueve 0 a 1
	g := graph{{true, true}, {true, false}}
	if !Perfect(2, nil, g.edge) {
		t.Fatal("got no pairing")
	}
	if !Perfect(0, nil, g.edge) {
		t.Fatal("two empty sides pair")
	}
}

// split reparte las aristas de g en dos relaciones disjuntas: ninguna está en
// las dos, así que el emparejamiento de la unión necesita ambas.
func split(r *rand.Rand, g graph) (alike, equivalent graph) {
	alike, equivalent = make(graph, len(g)), make(graph, len(g))
	for i := range g {
		alike[i], equivalent[i] = make([]bool, len(g)), make([]bool, len(g))
		for j := range g[i] {
			if r.IntN(2) == 0 {
				alike[i][j] = g[i][j]
			} else {
				equivalent[i][j] = g[i][j]
			}
		}
	}
	return alike, equivalent
}

// Una arista es alike o equivalent (D4), también en la búsqueda: con las dos
// relaciones disjuntas, la respuesta es la de su unión.
func TestAnEdgeIsAlikeOrEquivalent(t *testing.T) {
	r := rand.New(rand.NewPCG(45, 5))
	for range 30_000 {
		g := randomGraph(r, 2+r.IntN(6), 0.15+0.5*r.Float64())
		alike, equivalent := split(r, g)
		for _, limit := range []int{maxRows, 3} {
			if got, want := run(equivalent, limit, alike.edge).got, exhaustive(g); got != want {
				t.Fatalf("limit %d, alike %v, equivalent %v: got %v, want %v", limit, alike, equivalent, got, want)
			}
		}
	}
}

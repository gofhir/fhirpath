// Package pairing decides whether the items of two collections of one size can
// be paired one to one, each pair equivalent: a perfect matching of a bipartite
// graph whose edges are told by a comparison (plan 045).
//
// The comparison keeps its direction, the left item first: it need be neither
// symmetric nor transitive.
package pairing

import "math/bits"

// maxRows is the number of items up to which the searches remember what they
// compared, two bits a pair: 67 MB at the limit, 25 MB at 10,000 items. Above
// it they keep nothing but the pairing, and may compare a pair again.
const maxRows = 16_384

// Perfect reports whether each of n left items pairs with an equivalent right
// item of its own.
//
// alike, which may be nil, tells the pairs equivalent without reading them; it
// pairs first, and those pairs are undone where another pairing needs it. An
// edge is alike(i, j) or equivalent(i, j).
func Perfect(n int, alike, equivalent func(i, j int) bool) bool {
	var buf [16]int
	partners := buf[:]
	if 2*n > len(buf) {
		partners = make([]int, 2*n)
	}
	m := matcher{
		rowLimit: maxRows,
		alike:    alike,
		greedy:   equivalent,
		search:   equivalent,
		left:     partners[:n],
		right:    partners[n : 2*n],
	}
	return m.run()
}

// matcher is one pairing in the making.
type matcher struct {
	rowLimit int
	alike    func(i, j int) bool
	// greedy and search are the one comparison, apart so that a test counts
	// what each pass asks
	greedy, search func(i, j int) bool
	// left[i] is the right item paired with left item i, right[j] the left item
	// paired with j; -1 where there is none
	left, right []int

	// What the searches compared: for each left item, a row of bits telling
	// which right items it was compared with, followed by one telling which of
	// them are equivalent. nil until a search asks, and always above rowLimit
	rows [][]uint64
	// A search's storage, kept for the next
	visited       []uint64
	parent, queue []int
}

// run pairs each left item in turn: with the first free right item that is
// equivalent, the fast path, and otherwise along an augmenting path. A search
// that finds none ends it: it reached more left items than there are right
// items equivalent to any of them.
func (m *matcher) run() bool {
	for i := range m.left {
		m.left[i], m.right[i] = -1, -1
	}
	if m.alike != nil {
		m.pairAlike()
	}
	for i := range m.left {
		if m.left[i] < 0 && !m.take(i) && !m.augment(i) {
			return false
		}
	}
	return true
}

// pairAlike pairs the items alike, each with the first free one.
func (m *matcher) pairAlike() {
	left, right, alike := m.left, m.right, m.alike
	for i := range left {
		for j, partner := range right {
			if partner < 0 && alike(i, j) {
				left[i], right[j] = j, i
				break
			}
		}
	}
}

// take pairs a left item with the first free right item equivalent to it. A
// free item alike would have been taken by pairAlike.
func (m *matcher) take(i int) bool {
	for j := range m.right {
		if m.right[j] < 0 && m.greedy(i, j) {
			m.left[i], m.right[j] = j, i
			return true
		}
	}
	return false
}

// augment searches breadth first for a path from a free left item to a free
// right one, visiting each right item once, and moves the pairs along it. A
// left item is compared only with the right items not visited yet.
func (m *matcher) augment(root int) bool {
	n := len(m.left)
	words := (n + 63) / 64
	if m.visited == nil {
		places := make([]int, 2*n)
		m.visited, m.parent, m.queue = make([]uint64, words), places[:n], places[n:]
	}
	clear(m.visited)
	// The root and the partner of each right item visited: at most n, for a
	// visit that finds no partner ends the search
	m.queue[0] = root
	for head, tail := 0, 1; head < tail; head++ {
		u := m.queue[head]
		row := m.row(u, words)
		for w := range words {
			candidates := ^m.visited[w]
			if w == words-1 && n%64 != 0 {
				candidates &= 1<<(n%64) - 1
			}
			if row != nil {
				candidates &^= row[w] &^ row[words+w] // compared, not equivalent
			}
			for ; candidates != 0; candidates &= candidates - 1 {
				bit := candidates & -candidates
				j := w*64 + bits.TrailingZeros64(candidates)
				// The free items were compared with the root by take
				if u == root && m.right[j] < 0 {
					continue
				}
				known := len(row) != 0 && row[words+w]&bit != 0
				if !known && !m.compare(u, j, row, words) {
					continue
				}
				m.visited[w] |= bit
				m.parent[j] = u
				if m.right[j] < 0 {
					m.flip(j)
					return true
				}
				m.queue[tail] = m.right[j]
				tail++
			}
		}
	}
	return false
}

// compare tells whether there is an edge, and writes the answer down in the
// left item's row, where there is one.
func (m *matcher) compare(i, j int, row []uint64, words int) bool {
	edge := m.alike != nil && m.alike(i, j) || m.search(i, j)
	if row != nil {
		bit := uint64(1) << (j % 64)
		row[j/64] |= bit
		if edge {
			row[words+j/64] |= bit
		}
	}
	return edge
}

// row is what a left item was compared with, nil above the limit.
func (m *matcher) row(i, words int) []uint64 {
	n := len(m.left)
	if n > m.rowLimit {
		return nil
	}
	if m.rows == nil {
		m.rows = make([][]uint64, n)
	}
	if m.rows[i] == nil {
		m.rows[i] = make([]uint64, 2*words)
	}
	return m.rows[i]
}

// flip moves the pairs along the path that ends at the free right item j: each
// left item on it takes the right item it reached, back to the root, which had
// none.
func (m *matcher) flip(j int) {
	for j >= 0 {
		i := m.parent[j]
		next := m.left[i]
		m.left[i], m.right[j] = j, i
		j = next
	}
}

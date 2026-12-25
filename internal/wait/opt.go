package wait

import (
	"fmt"
	"io"
	"math/rand"
	"sort"
)

// Problem is the retiming problem of one service day: an offset in whole minutes for each bus
// route, within [-M, M], scored by the scheduled minutes waited over every eligible station
// connection (Eligible at the timetable as it stands; after a shift its wait is capped at Limit).
//
// A connection's wait depends only on how far its feeder's route moves against its departing
// route, so connections are summed by route pair into tables over that difference. Rescoring a
// route touches only its own pairs.
type Problem struct {
	Names []string // movable routes; index is the variable
	M     int      // largest offset, minutes
	Limit int32    // waits are capped here, seconds
	Pairs []Pair
	Fixed int64  // seconds waited on connections between routes that do not move
	Conns int64  // connections scored (weighted: the sum of their weights)
	Hold  []bool // routes held at zero (Restrict); nil: none
	// Periods: a variable per route and weekday period (route index * NPeriods + period), the
	// period of the trip's start. A connection's departing variable is that of the departure
	// promised at no shift; departures of a neighbouring period move with it in the tables (the
	// report shifts every line by its own trip's offset).
	Periods bool
	lo      []int // least offset of each variable: -M, or less room before a trip would start before 0:00
	base    map[string]int32
	by      [][]int32 // pairs touching each variable
	out     [][]edge  // x[a] - x[to] <= s
	in      [][]edge  // x[from] - x[a] <= s
}

// Pair sums the connections from route A onto route B; -1 is a route that does not move.
// Tab[d+2M] is the seconds waited when x[A] - x[B] = d minutes.
type Pair struct {
	A, B int32
	N    int64
	Tab  []int64
}

type edge struct {
	to int32
	s  int
}

// NewProblem builds the tables from one day and the vehicle constraints from that day's blocks.
// Routes in movable shift; every other route stays.
func NewProblem(d *DayData, routes *Names, b *Blocks, minLayover int32, M int, limit int32) *Problem {
	p := &Problem{M: M, Limit: limit}
	v := map[string]int32{}
	for _, t := range b.Trips {
		if _, ok := v[t.Route]; !ok {
			v[t.Route] = int32(len(p.Names))
			p.Names = append(p.Names, t.Route)
		}
	}
	sort.Strings(p.Names)
	for i, n := range p.Names {
		v[n] = int32(i)
	}
	p.base = v
	p.tables(d, routes)
	p.vehicles([]*Blocks{b}, v, minLayover)
	return p
}

// VehicleLimits is a Problem without tables: the routes and vehicle constraints of several days'
// blocks together (the tightest gap where they give the same pair of routes), for Range and Feasible.
func VehicleLimits(bs []*Blocks, minLayover int32, M int) *Problem {
	p := &Problem{M: M}
	v := map[string]int32{}
	for _, b := range bs {
		for _, t := range b.Trips {
			if _, ok := v[t.Route]; !ok {
				v[t.Route] = 0
				p.Names = append(p.Names, t.Route)
			}
		}
	}
	sort.Strings(p.Names)
	for i, n := range p.Names {
		v[n] = int32(i)
	}
	p.base = v
	p.vehicles(bs, v, minLayover)
	return p
}

// Index is route r's variable, -1 if it does not move.
func (p *Problem) Index(r string) int32 {
	if i, ok := p.base[r]; ok {
		return i
	}
	return -1
}

// NPeriods is the number of weekday periods (Period).
const NPeriods = 5

// NewPeriodProblem is NewProblem with an offset per route and period, and no vehicle limits:
// a ceiling experiment only. With jump >= 0, neighbouring periods of a route differ by at most jump minutes.
func NewPeriodProblem(d *DayData, routes *Names, b *Blocks, M int, limit int32, jump int) *Problem {
	p := &Problem{M: M, Limit: limit, Periods: true, base: map[string]int32{}}
	var rs []string
	for _, t := range b.Trips {
		if _, ok := p.base[t.Route]; !ok {
			p.base[t.Route] = 0
			rs = append(rs, t.Route)
		}
	}
	sort.Strings(rs)
	for i, r := range rs {
		p.base[r] = int32(i)
		for k := 0; k < NPeriods; k++ {
			p.Names = append(p.Names, fmt.Sprintf("%s@%d", r, k))
		}
	}
	p.tables(d, routes)
	n := len(p.Names)
	p.out, p.in = make([][]edge, n), make([][]edge, n)
	if jump >= 0 {
		for i := range rs {
			for k := 0; k+1 < NPeriods; k++ {
				a, c := int32(i*NPeriods+k), int32(i*NPeriods+k+1)
				p.out[a] = append(p.out[a], edge{c, jump})
				p.in[c] = append(p.in[c], edge{a, jump})
				p.out[c] = append(p.out[c], edge{a, jump})
				p.in[a] = append(p.in[a], edge{c, jump})
			}
		}
	}
	return p
}

// VarOf is the variable that moves a line, -1 if it does not move.
func (p *Problem) VarOf(d *DayData, routes *Names, line int32) int32 {
	b, ok := p.base[routes.Name(d.Lines[line].Route)]
	if !ok {
		return -1
	}
	if !p.Periods {
		return b
	}
	return b*NPeriods + int32(Period(d.TripStart(line)))
}

func (p *Problem) tables(d *DayData, routes *Names) {
	M, limit := p.M, p.Limit
	idx := map[[2]int32]int{}
	for i := range d.Conns {
		cn := &d.Conns[i]
		if !d.Eligible(cn, limit) {
			continue
		}
		wt := int64(1)
		if d.W != nil {
			if wt = d.W[i]; wt == 0 {
				continue
			}
		}
		a, c := p.VarOf(d, routes, cn.Feeder), p.VarOf(d, routes, d.Promised(cn))
		p.Conns += wt
		if a < 0 && c < 0 {
			p.Fixed += wt * int64(d.SchedWait(cn, 0, limit))
			continue
		}
		k, ok := idx[[2]int32{a, c}]
		if !ok {
			k = len(p.Pairs)
			idx[[2]int32{a, c}] = k
			p.Pairs = append(p.Pairs, Pair{A: a, B: c, Tab: make([]int64, 4*M+1)})
		}
		pr := &p.Pairs[k]
		pr.N++
		for dm := -2 * M; dm <= 2*M; dm++ {
			pr.Tab[dm+2*M] += wt * int64(d.SchedWait(cn, int32(dm*60), limit))
		}
	}
	p.index()
}

func (p *Problem) vehicles(bs []*Blocks, v map[string]int32, minLayover int32) {
	n := len(p.Names)
	p.out, p.in = make([][]edge, n), make([][]edge, n)
	best := map[[2]int32]int{}
	p.lo = make([]int, n)
	for i := range p.lo {
		p.lo[i] = -p.M
	}
	for _, b := range bs {
		for _, t := range b.Trips { // a timetable has no times before 0:00
			if t.Start != None {
				i := v[t.Route]
				p.lo[i] = max(p.lo[i], -int(t.Early/60))
			}
		}
		for _, h := range b.Handoffs {
			a, c := v[b.Trips[h.A].Route], v[b.Trips[h.B].Route]
			if a == c {
				continue
			}
			s := int((h.Gap - b.Need(h, minLayover)) / 60)
			if old, ok := best[[2]int32{a, c}]; !ok || s < old {
				best[[2]int32{a, c}] = s
			}
		}
	}
	keys := make([][2]int32, 0, len(best))
	for k := range best {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i][0] < keys[j][0] || keys[i][0] == keys[j][0] && keys[i][1] < keys[j][1]
	})
	for _, k := range keys {
		p.out[k[0]] = append(p.out[k[0]], edge{k[1], best[k]})
		p.in[k[1]] = append(p.in[k[1]], edge{k[0], best[k]})
	}
}

func (p *Problem) index() {
	p.by = make([][]int32, len(p.Names))
	for i, pr := range p.Pairs {
		if pr.A >= 0 {
			p.by[pr.A] = append(p.by[pr.A], int32(i))
		}
		if pr.B >= 0 && pr.B != pr.A {
			p.by[pr.B] = append(p.by[pr.B], int32(i))
		}
	}
}

// least is the furthest variable r may move earlier.
func (p *Problem) least(r int32) int {
	if p.lo == nil {
		return -p.M
	}
	return p.lo[r]
}

func at(x []int, a int32) int {
	if a < 0 {
		return 0
	}
	return x[a]
}

func (p *Problem) cost(pr *Pair, x []int) int64 {
	return pr.Tab[at(x, pr.A)-at(x, pr.B)+2*p.M]
}

// Score is the seconds waited over every connection at offsets x.
func (p *Problem) Score(x []int) int64 {
	s := p.Fixed
	for i := range p.Pairs {
		s += p.cost(&p.Pairs[i], x)
	}
	return s
}

// Feasible checks x against every vehicle constraint and the offset bound.
func (p *Problem) Feasible(x []int) bool {
	for a, es := range p.out {
		if x[a] < p.least(int32(a)) || x[a] > p.M {
			return false
		}
		for _, e := range es {
			if x[a]-x[e.to] > e.s {
				return false
			}
		}
	}
	return true
}

// Range is how far route r can move with every other route held where x has it.
func (p *Problem) Range(x []int, r int32) (lo, hi int) {
	lo, hi = p.least(r), p.M
	for _, e := range p.out[r] {
		hi = min(hi, x[e.to]+e.s)
	}
	for _, e := range p.in[r] {
		lo = max(lo, x[e.to]-e.s)
	}
	return
}

// Move sets route r to v and pushes every route the vehicle constraints force along, each by the
// least it must. It returns the routes that change and their new offsets, or false if some route
// would leave [-M, M] or start a trip before 0:00. With alone set, any forced push fails the move.
type change struct {
	r    int32
	v    int
	prev int
}

func (p *Problem) push(x []int, r int32, v int, alone bool, buf []change) ([]change, bool) {
	buf = buf[:0]
	if v < p.least(r) || v > p.M {
		return buf, false
	}
	buf = append(buf, change{r, v, x[r]})
	x[r] = v
	fail := false
	for i := 0; i < len(buf) && !fail; i++ {
		u := buf[i].r
		for _, e := range p.out[u] { // x[u] - x[to] <= s
			if x[u]-x[e.to] > e.s {
				nv := x[u] - e.s
				if alone || nv > p.M || p.held(e.to) {
					fail = true
					break
				}
				buf = append(buf, change{e.to, nv, x[e.to]})
				x[e.to] = nv
			}
		}
		for _, e := range p.in[u] { // x[from] - x[u] <= s
			if !fail && x[e.to]-x[u] > e.s {
				nv := x[u] + e.s
				if alone || nv < p.least(e.to) || p.held(e.to) {
					fail = true
					break
				}
				buf = append(buf, change{e.to, nv, x[e.to]})
				x[e.to] = nv
			}
		}
	}
	if fail {
		undo(x, buf)
		return buf[:0], false
	}
	return buf, true
}

// Push is the move of route r to v with every route the vehicle limits force along, each by the
// least it must: the routes that change and their new offsets, or false if one would leave
// [-M, M]. x is left as it was.
func (p *Problem) Push(x []int, r int32, v int) ([]int32, []int, bool) {
	ch, ok := p.push(x, r, v, false, nil)
	if !ok {
		return nil, nil, false
	}
	var rs []int32
	var vs []int
	seen := map[int32]bool{}
	for _, c := range ch {
		if !seen[c.r] {
			seen[c.r] = true
			rs, vs = append(rs, c.r), append(vs, x[c.r])
		}
	}
	undo(x, ch)
	return rs, vs, true
}

func (p *Problem) held(r int32) bool { return p.Hold != nil && p.Hold[r] }

func undo(x []int, ch []change) {
	for i := len(ch) - 1; i >= 0; i-- {
		x[ch[i].r] = ch[i].prev
	}
}

// delta is the change in score of a move already applied to x.
func (p *Problem) delta(x []int, ch []change, stamp []int, gen int) int64 {
	var d int64
	for _, c := range ch {
		for _, pi := range p.by[c.r] {
			if stamp[pi] == gen {
				continue
			}
			stamp[pi] = gen
			pr := &p.Pairs[pi]
			old := pr.Tab[p.prevAt(pr.A, x, ch)-p.prevAt(pr.B, x, ch)+2*p.M]
			d += p.cost(pr, x) - old
		}
	}
	return d
}

// prevAt is a's offset before the changes in ch.
func (p *Problem) prevAt(a int32, x []int, ch []change) int {
	if a < 0 {
		return 0
	}
	for _, c := range ch { // the first change of a route holds its value before the move
		if c.r == a {
			return c.prev
		}
	}
	return x[a]
}

// Descent moves one route at a time to its best offset, pushing routes the vehicles tie to it
// unless alone, and repeats until no move lowers the score. It returns the moves made.
func (p *Problem) Descent(x []int, alone bool) int {
	stamp := make([]int, len(p.Pairs))
	gen, moves := 0, 0
	var buf []change
	for {
		improved := false
		for r := int32(0); r < int32(len(p.Names)); r++ {
			if p.held(r) {
				continue
			}
			bestV, bestD := x[r], int64(0)
			for v := p.least(r); v <= p.M; v++ {
				if v == x[r] {
					continue
				}
				var ok bool
				if buf, ok = p.push(x, r, v, alone, buf); !ok {
					continue
				}
				gen++
				d := p.delta(x, buf, stamp, gen)
				undo(x, buf)
				if d < bestD {
					bestV, bestD = v, d
				}
			}
			if bestD < 0 {
				buf, _ = p.push(x, r, bestV, alone, buf)
				improved = true
				moves++
			}
		}
		if !improved {
			return moves
		}
	}
}

// Greedy applies, again and again, the single-route move (no other route moves) that lowers the
// score most, until none does.
func (p *Problem) Greedy(x []int) int {
	stamp := make([]int, len(p.Pairs))
	gen, moves := 0, 0
	var buf []change
	for {
		bestR, bestV, bestD := int32(-1), 0, int64(0)
		for r := int32(0); r < int32(len(p.Names)); r++ {
			if p.held(r) {
				continue
			}
			lo, hi := p.Range(x, r)
			for v := lo; v <= hi; v++ {
				if v == x[r] {
					continue
				}
				buf = append(buf[:0], change{r, v, x[r]})
				x[r] = v
				gen++
				d := p.delta(x, buf, stamp, gen)
				x[r] = buf[0].prev
				if d < bestD {
					bestR, bestV, bestD = r, v, d
				}
			}
		}
		if bestR < 0 {
			return moves
		}
		x[bestR] = bestV
		moves++
	}
}

// Random draws feasible offsets: from zero, sweeps times over the routes in random order, each
// set uniformly within the range the others leave it.
func (p *Problem) Random(rng *rand.Rand, sweeps int) []int {
	x := make([]int, len(p.Names))
	order := rng.Perm(len(p.Names))
	for s := 0; s < sweeps; s++ {
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		for _, r := range order {
			if p.held(int32(r)) {
				continue
			}
			lo, hi := p.Range(x, int32(r))
			x[r] = lo + rng.Intn(hi-lo+1)
		}
	}
	return x
}

// Restrict fixes at zero every route not in keep, folding their pairs into one-sided tables.
// Variables keep their indices so offsets can be compared.
func (p *Problem) Restrict(keep map[int32]bool) *Problem {
	q := *p
	q.out, q.in = make([][]edge, len(p.Names)), make([][]edge, len(p.Names))
	q.Pairs = nil
	q.Hold = make([]bool, len(p.Names))
	for i := range q.Hold {
		q.Hold[i] = !keep[int32(i)]
	}
	for _, pr := range p.Pairs {
		if pr.A >= 0 && !keep[pr.A] {
			pr.A = -1
		}
		if pr.B >= 0 && !keep[pr.B] {
			pr.B = -1
		}
		if pr.A < 0 && pr.B < 0 {
			q.Fixed += pr.Tab[2*p.M]
			continue
		}
		q.Pairs = append(q.Pairs, pr)
	}
	// a route left out sits at zero: its constraints become bounds, kept as edges to it
	for a := range p.out {
		for _, e := range p.out[a] {
			if keep[int32(a)] || keep[e.to] {
				q.out[a] = append(q.out[a], e)
				q.in[e.to] = append(q.in[e.to], edge{int32(a), e.s})
			}
		}
	}
	q.index()
	return &q
}

// Export writes the problem for an outside solver, as plain lines:
//
//	m M
//	var I NAME FREE     one per route, in index order; FREE false: held at zero
//	pair A B v0 v1 ...  seconds waited for x[A]-x[B] = -2M..2M; -1 is fixed at zero
//	le A B S            x[A] - x[B] <= S; A -1 is zero
//	fixed SECONDS
func (p *Problem) Export(w io.Writer) {
	fmt.Fprintf(w, "m %d\n", p.M)
	for i, n := range p.Names {
		fmt.Fprintf(w, "var %d %s %t\n", i, n, !p.held(int32(i)))
	}
	fmt.Fprintf(w, "fixed %d\n", p.Fixed)
	for _, pr := range p.Pairs {
		fmt.Fprintf(w, "pair %d %d", pr.A, pr.B)
		for _, v := range pr.Tab {
			fmt.Fprintf(w, " %d", v)
		}
		fmt.Fprintln(w)
	}
	for i := range p.Names {
		if v := p.least(int32(i)); v > -p.M {
			fmt.Fprintf(w, "le -1 %d %d\n", i, -v)
		}
	}
	for a, es := range p.out {
		for _, e := range es {
			fmt.Fprintf(w, "le %d %d %d\n", a, e.to, e.s)
		}
	}
}

package wait

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sort"
	"sync"
)

// Single-trip retiming, a ceiling experiment: every bus trip, as a whole, may move by whole
// minutes within ±MaxMove; its running times do not change. A trip is named across days by its
// route, direction, first stop and scheduled start (trip ids change between timetable versions).
//
// Each connection keeps a window of candidate departures around the ones it uses at no shift,
// wide enough that no set of moves within ±MaxMove can make it use one outside the window, so
// its wait under any moves is exact (TripModel.Cost; checked against ActualWait in CheckTrips).

// NoTime marks an unknown relative time.
const NoTime = math.MinInt32

type tcand struct {
	v         int32 // trip variable, -1 if the trip cannot move
	rel, walk int32 // departure minus the rider's ready time at this stop (s); the walk to it
	arel      int32 // scheduled candidates: actual departure minus actual ready time, NoTime if unknown
}

// TConn is one connection of one day in the trip model.
type TConn struct {
	Day       int16
	F         int32 // feeder trip variable, -1 if fixed
	S, A      []tcand
	SEnd      bool  // the scheduled window reaches the last departure of the day
	AEnd      bool  // the same for the actual window
	SchedOnly bool  // scheduled side only: for the last-connection rule and scheduled waits
	Stop      int32 // the feeder's stop
	Kind      int32 // index into TripModel.Kinds
}

// Kind is what a rider weight is given for: the feeder's stop, route and direction, the departing
// route and direction, and the period (Period) of the feeder's scheduled arrival.
type Kind struct {
	Stop, From, To         int32
	FromDir, ToDir, Period int8
}

// TripVars are the movable trips.
type TripVars struct {
	Index      map[string]int32
	Keys       []string
	Route      []string
	start      []int32
	Prev, Next []int32 // the neighbouring trips of the same route and direction by start, -1 at the ends
}

// TripModel holds the connections of a set of days.
type TripModel struct {
	V        *TripVars
	Days     []string
	Conns    []TConn
	Kinds    []Kind // every kind of connection seen
	kindOf   map[Kind]int32
	W        []float32 // per kind: the objective counts each connection this many times; nil: once
	Lean     bool      // Add leaves out connections without actual times that no move can cost their last departure
	MaxMove  int32     // minutes
	Limit    int32     // scheduled waits capped here, s
	Buffer   int32     // buffered objective: waits below this count as this, s (0: plain objective)
	Penalty  int32     // buffered objective: seconds per missed connection
	byVar    [][]int32
	cost     []int64
	strand   []bool
	noNext   []bool
	known    int64 // connections with actual times
	LongWait int32 // an actual wait longer than this counts as stranded, s; 0: never
	MaxHead  int32 // minutes the gap between neighbouring trips may change
	Majority float64
	// Move, if set, gives the variables that must move with v set to val and their values (v
	// first; vehicle limits), or false if the move is not allowed.
	Move func(x []int8, v int32, val int8) ([]int32, []int8, bool)
	// Guarded search (SetGroups): every group's connections with actual times may lose at most
	// Guard seconds each in total against no move; Weight, if set, scores each group's change
	// per connection times its weight instead of the plain total.
	// NetStrand: a move may strand some riders if it unstrands as many (and lose last connections
	// if it saves as many); otherwise no connection may become stranded or lose its last one.
	NetStrand bool
	Progress  func(sweep, moves int) // called after each sweep, if set
	Group     []int32                // per connection, -1: no group
	Guard     int64
	Weight    []float64
	gN        []int64
	gTot      []int64
}

// SetGroups puts each connection in a group (-1: none) for the guarded search.
func (m *TripModel) SetGroups(group []int32, ngroups int, guard int64) {
	m.Group, m.Guard = group, guard
	m.gN, m.gTot = make([]int64, ngroups), make([]int64, ngroups)
	for i, g := range group {
		if g >= 0 && !m.Conns[i].SchedOnly {
			m.gN[g]++
		}
	}
}

// TripKeys names each trip of a day's lines: route|direction|first stop|start, "" if it has none.
func (c *Calc) TripKeys(lines []Line, ntrips int, stops *Names) []string {
	keys := make([]string, ntrips)
	pos := make([]int32, ntrips)
	for i := range pos {
		pos[i] = 1 << 30
	}
	for _, l := range lines {
		if l.Trip >= 0 && l.Pos < pos[l.Trip] {
			pos[l.Trip] = l.Pos
			keys[l.Trip] = fmt.Sprintf("%s|%d|%s|%d", c.Routes.Name(l.Route), l.Dir, stops.Name(l.Stop), or(l.SD, l.SA))
		}
	}
	return keys
}

// Var returns the variable of a trip key, made on first sight when create is set; -1 for a trip
// that cannot move (not a bus, route_type 3) or, without create, is unknown.
func (tv *TripVars) Var(c *Calc, key string, create bool) int32 {
	if v, ok := tv.Index[key]; ok {
		return v
	}
	if key == "" || !create {
		return -1
	}
	parts := splitKey(key)
	if c.routeType[parts[0]] != "3" {
		tv.Index[key] = -1
		return -1
	}
	var start int32
	fmt.Sscan(parts[3], &start)
	v := int32(len(tv.Keys))
	tv.Index[key] = v
	tv.Keys = append(tv.Keys, key)
	tv.Route = append(tv.Route, parts[0])
	tv.start = append(tv.start, start)
	return v
}

// Link finds each trip's neighbours: the trips of the same route and direction just before and
// after it by start.
func (tv *TripVars) Link() {
	n := len(tv.Keys)
	idx := make([]int32, n)
	rdOf := func(v int32) string { p := splitKey(tv.Keys[v]); return p[0] + "|" + p[1] }
	for i := range idx {
		idx[i] = int32(i)
	}
	sort.Slice(idx, func(i, j int) bool {
		a, b := idx[i], idx[j]
		ra, rb := rdOf(a), rdOf(b)
		return ra < rb || ra == rb && (tv.start[a] < tv.start[b] || tv.start[a] == tv.start[b] && tv.Keys[a] < tv.Keys[b])
	})
	tv.Prev, tv.Next = make([]int32, n), make([]int32, n)
	for i, v := range idx {
		tv.Prev[v], tv.Next[v] = -1, -1
		if i > 0 && rdOf(idx[i-1]) == rdOf(v) {
			tv.Prev[v] = idx[i-1]
		}
		if i+1 < n && rdOf(idx[i+1]) == rdOf(v) {
			tv.Next[v] = idx[i+1]
		}
	}
}

func splitKey(s string) []string {
	out := make([]string, 0, 4)
	for len(out) < 3 {
		i := 0
		for i < len(s) && s[i] != '|' {
			i++
		}
		out = append(out, s[:i])
		if i < len(s) {
			s = s[i+1:]
		} else {
			s = ""
		}
	}
	return append(out, s)
}

// TripScope chooses the connections of the model.
type TripScope struct {
	Station, Hub, Street bool
	RareOnly             bool // onto routes every Frequent or less often (the gap at the promised departure)
}

func (s TripScope) wants(cn *Conn) bool {
	switch {
	case cn.Hub:
		return s.Hub
	case cn.Street:
		return s.Street
	}
	return s.Station
}

// Add puts one day's connections into the model. varOf gives each line's trip variable (-1: fixed).
// With schedOnly, eligible connections without actual times are kept for the scheduled side.
func (m *TripModel) Add(c *Calc, d *DayData, varOf func(line int32) int32, sc TripScope, schedOnly bool) {
	di := int16(len(m.Days))
	m.Days = append(m.Days, d.Date)
	S := m.MaxMove * 60
	for i := range d.Conns {
		cn := &d.Conns[i]
		if !sc.wants(cn) || !d.Eligible(cn, m.Limit) {
			continue
		}
		if sc.RareOnly && !d.rare(cn, c.S.Frequent) {
			continue
		}
		o := d.ActualWait(cn, d.Sched, d.Act, 0, 0, m.Limit, c.S.Lookback)
		if !o.Known && !schedOnly {
			continue
		}
		f := d.Lines[cn.Feeder]
		t := TConn{Day: di, F: varOf(cn.Feeder), SchedOnly: !o.Known, Stop: f.Stop}
		sa := or(f.SA, f.SD)
		aa := or(f.AA, f.AD)
		k := Kind{Stop: f.Stop, From: f.Route, To: cn.To.route, FromDir: f.Dir, ToDir: cn.To.dir, Period: int8(Period(sa))}
		ki, ok := m.kindOf[k]
		if !ok {
			if m.kindOf == nil {
				m.kindOf = map[Kind]int32{}
			}
			ki = int32(len(m.Kinds))
			m.kindOf[k] = ki
			m.Kinds = append(m.Kinds, k)
		}
		t.Kind = ki
		t.S, t.SEnd = window(d.Sched, cn, sa, S, func(line, walk int32) (int32, int32) {
			l := d.Lines[line]
			if !Observed(l.Q) || !o.Known {
				return varOf(line), NoTime
			}
			at := or(l.AD, l.AA)
			if at == None {
				return varOf(line), NoTime
			}
			return varOf(line), at - (aa + walk)
		})
		if m.Lean && t.SchedOnly && !t.SEnd {
			continue
		}
		if o.Known {
			t.A, t.AEnd = window(d.Act, cn, aa, S, func(line, walk int32) (int32, int32) { return varOf(line), NoTime })
			m.known++
		}
		m.Conns = append(m.Conns, t)
	}
}

// rare: the promised departure follows the one before it by Frequent or more, or is the first.
func (d *DayData) rare(cn *Conn, frequent int32) bool {
	f := d.Lines[cn.Feeder]
	var best dep
	gap := int32(-1)
	found := false
	for _, ln := range cn.Links {
		dd := d.Sched[rds{cn.To, ln.to}]
		if i := first(dd, or(f.SA, f.SD)+ln.walk); i >= 0 && (!found || dd[i].t < best.t) {
			best, found, gap = dd[i], true, -1
			if i > 0 {
				gap = dd[i].t - dd[i-1].t
			}
		}
	}
	return gap < 0 || gap >= frequent
}

// window lists the departures a rider ready at base+walk could use when every trip moves by at
// most S seconds: from 2S before ready, through the first departure 2S or more after ready on any
// link (always catchable), and 4S beyond it. end is true when no such departure exists.
func window(lists map[rds][]dep, cn *Conn, base, S int32, info func(line, walk int32) (int32, int32)) ([]tcand, bool) {
	g := int32(math.MaxInt32)
	for _, ln := range cn.Links {
		dd := lists[rds{cn.To, ln.to}]
		if i := first(dd, base+ln.walk+2*S); i >= 0 {
			g = min(g, dd[i].t-(base+ln.walk))
		}
	}
	end := g == math.MaxInt32
	var out []tcand
	for _, ln := range cn.Links {
		ready := base + ln.walk
		dd := lists[rds{cn.To, ln.to}]
		for i := first(dd, ready-2*S); i >= 0 && i < len(dd); i++ {
			rel := dd[i].t - ready
			if !end && rel > g+4*S {
				break
			}
			v, arel := info(dd[i].line, ln.walk)
			out = append(out, tcand{v: v, rel: rel, walk: ln.walk, arel: arel})
		}
	}
	return append(make([]tcand, 0, len(out)), out...), end
}

func sh(x []int8, v int32) int32 {
	if v < 0 {
		return 0
	}
	return int32(x[v]) * 60
}

// Outcome of one model connection under moves x (minutes per variable).
type tout struct {
	sched          int32 // scheduled wait, capped at Limit
	wait           int32 // actual wait, -1 stranded
	noNext, missed bool
	missKnown      bool
}

func (m *TripModel) eval(t *TConn, x []int8) tout {
	xf := sh(x, t.F)
	o := tout{sched: m.Limit, wait: -1}
	bestAbs, prom := int32(math.MaxInt32), -1
	for i, c := range t.S {
		r := c.rel + sh(x, c.v) - xf
		if r >= 0 && r+c.walk < bestAbs { // the earliest departure the rider can make, as the calculator takes it
			bestAbs, prom = r+c.walk, i
		}
	}
	if prom < 0 {
		o.noNext = true
	} else {
		o.sched = min(m.Limit, t.S[prom].rel+sh(x, t.S[prom].v)-xf)
	}
	if t.SchedOnly {
		return o
	}
	bestAbs = math.MaxInt32
	for _, c := range t.A {
		r := c.rel + sh(x, c.v) - xf
		if r >= 0 && r+c.walk < bestAbs {
			bestAbs, o.wait = r+c.walk, r
		}
	}
	if m.LongWait > 0 && o.wait > m.LongWait {
		o.wait = -1
	}
	if prom >= 0 && t.S[prom].arel != NoTime {
		o.missKnown = true
		o.missed = t.S[prom].arel+sh(x, t.S[prom].v)-xf < 0
	}
	o.missed = o.missed || o.wait < 0
	return o
}

// cost is what the objective adds for a connection.
func (m *TripModel) costOf(o tout, sched bool) int64 {
	if sched {
		return 0
	}
	w := o.wait
	if w < 0 {
		w = StrandedWait
	}
	if m.Buffer > 0 {
		w = max(w, m.Buffer)
		if o.missed {
			w += m.Penalty
		}
	}
	return int64(w)
}

// matters reports whether any move can change what the search looks at in a connection: its cost,
// or whether it is stranded or loses its last departure (only where a window reaches the day's end).
func (m *TripModel) matters(t *TConn) bool {
	if t.SEnd || !t.SchedOnly && t.AEnd {
		return true
	}
	if m.LongWait > 0 && !t.SchedOnly {
		for _, c := range t.A {
			if c.rel > m.LongWait-2*m.MaxMove*60 {
				return true
			}
		}
	}
	return !t.SchedOnly && (m.Group != nil || m.W == nil || m.W[t.Kind] != 0)
}

// Index builds the variable-to-connection lists and the costs at x. Connections no move can
// matter to are left out of the lists.
func (m *TripModel) Index(x []int8) {
	m.byVar = make([][]int32, len(m.V.Keys))
	m.cost = make([]int64, len(m.Conns))
	m.strand = make([]bool, len(m.Conns))
	m.noNext = make([]bool, len(m.Conns))
	var seen []int32
	for i := range m.Conns {
		t := &m.Conns[i]
		if !m.matters(t) {
			continue
		}
		seen = seen[:0]
		note := func(v int32) {
			if v < 0 {
				return
			}
			for _, s := range seen {
				if s == v {
					return
				}
			}
			seen = append(seen, v)
			m.byVar[v] = append(m.byVar[v], int32(i))
		}
		note(t.F)
		for _, c := range t.S {
			note(c.v)
		}
		for _, c := range t.A {
			note(c.v)
		}
		o := m.eval(t, x)
		m.cost[i], m.strand[i], m.noNext[i] = m.costOf(o, t.SchedOnly), !t.SchedOnly && o.wait < 0, o.noNext
	}
}

// Descent moves one trip at a time to its best value: the objective must fall in total and on at
// least Majority of the days, no more riders stranded and no last connection lost on those days,
// and each neighbouring gap of the route and direction within MaxHead of the timetable's. With
// groups, no group may end more than Guard seconds a connection worse than with no moves.
// Returns the moves accepted. order fixes the sweep order.
func (m *TripModel) Descent(x []int8, sweeps int, order []int32) int {
	nd := len(m.Days)
	need := int(math.Ceil(m.Majority * float64(nd)))
	accepted := 0
	workers := runtime.GOMAXPROCS(0)
	for sw := 0; sw < sweeps; sw++ {
		changed := 0
		for _, v := range order {
			if len(m.byVar[v]) == 0 {
				continue
			}
			lo, hi := -m.MaxMove, m.MaxMove
			for _, nb := range []int32{m.V.Prev[v], m.V.Next[v]} {
				if nb >= 0 {
					lo, hi = max(lo, int32(x[nb])-m.MaxHead), min(hi, int32(x[nb])+m.MaxHead)
				}
			}
			cur := x[v]
			var vals []move
			for val := lo; val <= hi; val++ {
				if int8(val) == cur {
					continue
				}
				mv := move{[]int32{v}, []int8{int8(val)}}
				if m.Move != nil {
					vs, xs, ok := m.Move(x, v, int8(val))
					if !ok {
						continue
					}
					mv = move{vs, xs}
				}
				vals = append(vals, mv)
			}
			n := 0
			for _, u := range vals[:min(1, len(vals))] {
				for _, w := range u.vars {
					n += len(m.byVar[w])
				}
			}
			score := make([]float64, len(vals))
			okv := make([]bool, len(vals))
			try := func(i int, y []int8, t *trial) { score[i], okv[i] = m.try(y, vals[i], need, t) }
			if n*len(vals) < 200000 || workers == 1 {
				t := m.newTrial()
				for i := range vals {
					try(i, x, t)
				}
			} else {
				var wg sync.WaitGroup
				next := make(chan int)
				for w := 0; w < min(workers, len(vals)); w++ {
					wg.Add(1)
					go func() {
						defer wg.Done()
						y, t := append([]int8(nil), x...), m.newTrial()
						for i := range next {
							try(i, y, t)
						}
					}()
				}
				for i := range vals {
					next <- i
				}
				close(next)
				wg.Wait()
			}
			best, bestScore := -1, 0.0
			for i := range vals {
				if okv[i] && score[i] < bestScore {
					best, bestScore = i, score[i]
				}
			}
			if best >= 0 {
				mv := vals[best]
				for k, w := range mv.vars {
					x[w] = mv.vals[k]
				}
				t := m.newTrial()
				m.conns(mv, t, func(ci int32) {
					c := &m.Conns[ci]
					o := m.eval(c, x)
					cost := m.costOf(o, c.SchedOnly)
					if m.Group != nil && m.Group[ci] >= 0 {
						m.gTot[m.Group[ci]] += cost - m.cost[ci]
					}
					m.cost[ci], m.strand[ci], m.noNext[ci] = cost, !c.SchedOnly && o.wait < 0, o.noNext
				})
				changed++
			}
		}
		accepted += changed
		if m.Progress != nil {
			m.Progress(sw+1, changed)
		}
		if changed == 0 {
			break
		}
	}
	return accepted
}

// Tried is one move judged on its own from x: what it would do and which rules it breaks.
type Tried struct {
	V              int32
	Val            int8
	Vars           int     // variables it moves, itself included
	Allowed        bool    // by the vehicle limits; the rest is empty if not
	Change         float64 // of the objective, seconds times weight
	Better         int     // tune days with a lower objective
	Strand, NoNext int     // connections newly stranded, and newly without a last departure, net
	StrandRiders   float64 // the first in riders (weights)
}

// Single tries every value of every variable alone from x (Index(x) first).
func (m *TripModel) Single(x []int8) []Tried {
	var out []Tried
	for v := range x {
		if len(m.byVar[v]) == 0 {
			continue
		}
		for val := -m.MaxMove; val <= m.MaxMove; val++ {
			if int8(val) != x[v] {
				out = append(out, Tried{V: int32(v), Val: int8(val)})
			}
		}
	}
	var wg sync.WaitGroup
	next := make(chan int)
	var mu sync.Mutex // Move is not safe to call from several goroutines
	for w := 0; w < runtime.GOMAXPROCS(0); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			y, t := append([]int8(nil), x...), m.newTrial()
			for i := range next {
				r := &out[i]
				mv := move{[]int32{r.V}, []int8{r.Val}}
				if m.Move != nil {
					mu.Lock()
					vs, xs, ok := m.Move(x, r.V, r.Val)
					mu.Unlock()
					if !ok {
						continue
					}
					mv = move{vs, xs}
				}
				r.Allowed, r.Vars = true, len(mv.vars)
				for k, w := range mv.vars {
					y[w] = mv.vals[k]
				}
				clear(t.day)
				m.conns(mv, t, func(ci int32) {
					c := &m.Conns[ci]
					o := m.eval(c, y)
					w := 1.0
					if m.W != nil {
						w = float64(m.W[c.Kind])
					}
					if s := !c.SchedOnly && o.wait < 0; s != m.strand[ci] {
						d := map[bool]int{true: 1, false: -1}[s]
						r.Strand += d
						r.StrandRiders += w * float64(d)
					}
					if o.noNext != m.noNext[ci] {
						r.NoNext += map[bool]int{true: 1, false: -1}[o.noNext]
					}
					dd := w * float64(m.costOf(o, c.SchedOnly)-m.cost[ci])
					t.day[c.Day] += dd
					r.Change += dd
				})
				for _, d := range t.day {
					if d < 0 {
						r.Better++
					}
				}
				for _, w := range mv.vars {
					y[w] = x[w]
				}
			}
		}()
	}
	for i := range out {
		next <- i
	}
	close(next)
	wg.Wait()
	return out
}

// move sets variables to values together.
type move struct {
	vars []int32
	vals []int8
}

type trial struct {
	day     []float64
	gd      []int64
	touched []int32
	stamp   []int32 // generation each connection was last seen in, for moves of several variables
	gen     int32
}

func (m *TripModel) newTrial() *trial {
	return &trial{day: make([]float64, len(m.Days)), gd: make([]int64, len(m.gN))}
}

// conns calls f once for each connection a move touches.
func (m *TripModel) conns(mv move, t *trial, f func(ci int32)) {
	if len(mv.vars) == 1 {
		for _, ci := range m.byVar[mv.vars[0]] {
			f(ci)
		}
		return
	}
	if t.stamp == nil {
		t.stamp = make([]int32, len(m.Conns))
	}
	t.gen++
	for _, w := range mv.vars {
		for _, ci := range m.byVar[w] {
			if t.stamp[ci] != t.gen {
				t.stamp[ci] = t.gen
				f(ci)
			}
		}
	}
}

// try scores a move (x is left as it was): the change of the objective, and whether the move is allowed.
func (m *TripModel) try(x []int8, mv move, need int, t *trial) (float64, bool) {
	old := make([]int8, len(mv.vars))
	for k, w := range mv.vars {
		old[k], x[w] = x[w], mv.vals[k]
	}
	defer func() {
		for k := len(mv.vars) - 1; k >= 0; k-- {
			x[mv.vars[k]] = old[k]
		}
	}()
	clear(t.day)
	for _, g := range t.touched {
		t.gd[g] = 0
	}
	t.touched = t.touched[:0]
	var tot float64
	var strand, noNext int
	ok := true
	m.conns(mv, t, func(ci int32) {
		if !ok {
			return
		}
		c := &m.Conns[ci]
		o := m.eval(c, x)
		s := !c.SchedOnly && o.wait < 0
		if s != m.strand[ci] {
			strand += map[bool]int{true: 1, false: -1}[s]
		}
		if o.noNext != m.noNext[ci] {
			noNext += map[bool]int{true: 1, false: -1}[o.noNext]
		}
		if !m.NetStrand && (s && !m.strand[ci] || o.noNext && !m.noNext[ci]) {
			ok = false
			return
		}
		dd := m.costOf(o, c.SchedOnly) - m.cost[ci]
		if dd == 0 {
			return
		}
		w := 1.0
		if m.W != nil {
			w = float64(m.W[c.Kind])
		}
		if m.Group != nil {
			g := m.Group[ci]
			if g >= 0 {
				if t.gd[g] == 0 {
					t.touched = append(t.touched, g)
				}
				t.gd[g] += dd
			}
			if m.Weight != nil {
				if g < 0 {
					w = 0
				} else {
					w *= m.Weight[g]
				}
			}
		}
		t.day[c.Day] += w * float64(dd)
		tot += w * float64(dd)
	})
	if !ok || tot > -1e-6 || strand > 0 || noNext > 0 {
		return 0, false
	}
	for _, g := range t.touched {
		if m.gTot[g]+t.gd[g] > m.Guard*m.gN[g] {
			return 0, false
		}
	}
	better := 0
	for _, dd := range t.day {
		if dd < 0 {
			better++
		}
	}
	return tot, better >= need
}

// RandomMoves draws allowed moves: each trip uniform within ±MaxMove and MaxHead of the trip before.
func (m *TripModel) RandomMoves(rng *rand.Rand) []int8 {
	x := make([]int8, len(m.V.Keys))
	for v := range x {
		lo, hi := -m.MaxMove, m.MaxMove
		if p := m.V.Prev[v]; p >= 0 {
			lo, hi = max(lo, int32(x[p])-m.MaxHead), min(hi, int32(x[p])+m.MaxHead)
		}
		x[v] = int8(lo + rng.Int31n(hi-lo+1))
	}
	return x
}

// TripDay sums one day under moves.
type TripDay struct {
	N, Reached, Stranded, Missed, MissKnown int64 // actual side, the connections with actual times
	SumWait                                 int64 // seconds, riders reached
	SchedN, SchedSum, NoNext                int64 // scheduled side, every eligible connection kept
}

// Sum gives each day's totals under x.
func (m *TripModel) Sum(x []int8) []TripDay {
	out := make([]TripDay, len(m.Days))
	for i := range m.Conns {
		m.Conns[i].add(m, &out[m.Conns[i].Day], x)
	}
	return out
}

// SumBy gives each group's totals per day under x; group returns -1 to leave a connection out.
func (m *TripModel) SumBy(x []int8, group func(t *TConn) int32) map[int32][]TripDay {
	out := map[int32][]TripDay{}
	for i := range m.Conns {
		t := &m.Conns[i]
		g := group(t)
		if g < 0 {
			continue
		}
		if out[g] == nil {
			out[g] = make([]TripDay, len(m.Days))
		}
		t.add(m, &out[g][t.Day], x)
	}
	return out
}

// Riders are sums over connections with actual times, each counted by its weight.
type Riders struct{ N, Reached, Wait, Missed, MissKnown, Stranded float64 }

// SumRiders gives the rider totals under x for each set of weights (per kind).
func (m *TripModel) SumRiders(x []int8, ws [][]float32) []Riders {
	out := make([]Riders, len(ws))
	for i := range m.Conns {
		t := &m.Conns[i]
		if t.SchedOnly {
			continue
		}
		var o tout
		done := false
		for e, w := range ws {
			r := float64(w[t.Kind])
			if r == 0 {
				continue
			}
			if !done {
				o, done = m.eval(t, x), true
			}
			s := &out[e]
			s.N += r
			if o.wait < 0 {
				s.Stranded += r
			} else {
				s.Reached += r
				s.Wait += r * float64(o.wait)
			}
			if o.missKnown || o.wait < 0 {
				s.MissKnown += r
				if o.missed {
					s.Missed += r
				}
			}
		}
	}
	return out
}

func (t *TConn) add(m *TripModel, s *TripDay, x []int8) {
	o := m.eval(t, x)
	s.SchedN++
	if o.noNext {
		s.NoNext++
	} else {
		s.SchedSum += int64(o.sched)
	}
	if t.SchedOnly {
		return
	}
	s.N++
	if o.wait < 0 {
		s.Stranded++
	} else {
		s.Reached++
		s.SumWait += int64(o.wait)
	}
	if o.missKnown || o.wait < 0 {
		s.MissKnown++
		if o.missed {
			s.Missed++
		}
	}
}

// CheckTrips rescores a day's model connections with the calculator's own ActualWait on departure
// lists shifted trip by trip, and counts connections where the actual wait (or stranding) differs.
// Connections are matched in the order Add kept them.
func (m *TripModel) CheckTrips(c *Calc, d *DayData, varOf func(int32) int32, sc TripScope, x []int8, day int16) (checked, differ, unknown int64, example string) {
	shift := func(line int32) int32 { return sh(x, varOf(line)) }
	s, a := d.Shifted(shift, shift)
	k := 0
	for k < len(m.Conns) && m.Conns[k].Day != day {
		k++
	}
	for i := range d.Conns {
		cn := &d.Conns[i]
		if !sc.wants(cn) || !d.Eligible(cn, m.Limit) || sc.RareOnly && !d.rare(cn, c.S.Frequent) {
			continue
		}
		if o0 := d.ActualWait(cn, d.Sched, d.Act, 0, 0, m.Limit, c.S.Lookback); !o0.Known {
			if k < len(m.Conns) && m.Conns[k].Day == day && m.Conns[k].SchedOnly {
				k++
			}
			continue
		}
		t := &m.Conns[k]
		k++
		fs := shift(cn.Feeder)
		o := d.ActualWait(cn, s, a, fs, fs, m.Limit, c.S.Lookback)
		mo := m.eval(t, x)
		if !o.Known { // after the moves a departure the rider might catch first is missing: not comparable
			unknown++
			continue
		}
		checked++
		if m.LongWait > 0 && o.Actual > m.LongWait {
			o.Actual = -1
		}
		if o.Actual != mo.wait || o.NoNext != mo.noNext || !o.NoNext && min(o.Sched, m.Limit) != mo.sched {
			differ++
			if example == "" {
				example = fmt.Sprintf("conn %d: calculator actual %d sched %d nonext %v; model %d %d %v", i, o.Actual, o.Sched, o.NoNext, mo.wait, mo.sched, mo.noNext)
			}
		}
	}
	return
}

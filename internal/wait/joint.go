package wait

import (
	"math"
	"math/rand"
	"runtime"
	"slices"
	"sync"
)

// The joint ceiling: how much of the timing part of the wait split can be had at once. Every route
// and direction gets one offset per period of the day (by trip start), with no vehicle limits and no
// other rule: NOT A VALID TIMETABLE. It keeps only how often each route runs.

// TripGroup is what moves together: the trips of a route and direction that start in one period.
type TripGroup struct {
	Route  int32
	Dir    int8
	Period int8
}

type jcand struct{ g, at, walk int32 } // departure after the feeder's arrival, s, and the walk to it

type jconn struct {
	w      float32
	f      int32 // the feeder's group
	to     TripGroup
	kind   Kind
	toStop int32
	c      []jcand // by at
}

// Joint is the connections with riders of one set of days, scored on one side: scheduled or actual.
type Joint struct {
	Max    int32 // largest offset, minutes
	Whole  bool  // one offset for a whole route, both directions, all day, instead
	AllDay bool  // one offset for a route and direction, all day, instead
	Half   bool  // no offset over half the group's headway: that reaches every way two regular routes can meet, and leaves the length of the service day and the gaps between periods nearly alone
	cap    []int32
	Long   int32 // a wait over this, or no later departure, costs this, s
	Groups []TripGroup
	Fixed  []bool // groups that may not move
	of     map[TripGroup]int32
	conns  []jconn
	same   map[uint64][]int32 // connections by hash: a day that repeats one only adds to its riders
	W      float64            // riders
	by     [][]int32
}

// Of is the group a trip moves with.
func (j *Joint) Of(g TripGroup) TripGroup {
	if j.Whole {
		g.Dir, g.Period = 0, 0
	}
	if j.AllDay {
		g.Period = 0
	}
	return g
}

func (j *Joint) Group(g TripGroup) int32 {
	g = j.Of(g)
	if i, ok := j.of[g]; ok {
		return i
	}
	if j.of == nil {
		j.of = map[TripGroup]int32{}
	}
	i := int32(len(j.Groups))
	j.of[g] = i
	j.Groups = append(j.Groups, g)
	j.cap = append(j.cap, j.Max)
	return i
}

// caps sets the largest offset of the groups first seen on a day to half their median gap between
// departures, over all their stops.
func (j *Joint) caps(d *DayData, gs []int32, from int) {
	gaps := make([][]int32, len(j.Groups))
	for _, v := range d.Sched {
		last := map[int32]int32{}
		for _, x := range v {
			g := gs[x.line]
			if g < int32(from) {
				continue
			}
			if t, ok := last[g]; ok && x.t > t {
				gaps[g] = append(gaps[g], x.t-t)
			}
			last[g] = x.t
		}
	}
	for g := from; g < len(gaps); g++ {
		if n := len(gaps[g]); n > 0 {
			slices.Sort(gaps[g])
			j.cap[g] = min(j.Max, (gaps[g][n/2]+119)/120)
		}
	}
}

// LineGroups gives the group of each line of a day, -1 without a trip.
func (j *Joint) LineGroups(d *DayData) []int32 {
	gs := make([]int32, len(d.Lines))
	for i, l := range d.Lines {
		gs[i] = -1
		if l.Trip >= 0 {
			gs[i] = j.Group(TripGroup{l.Route, l.Dir, int8(Period(d.Start[l.Trip]))})
		}
	}
	return gs
}

func (d *DayData) kind(cn *Conn) Kind {
	f := d.Lines[cn.Feeder]
	return Kind{Stop: f.Stop, From: f.Route, To: cn.To.route, FromDir: f.Dir, ToDir: cn.To.dir, Period: int8(Period(or(f.SA, f.SD)))}
}

// Add adds a day's connections with riders, each counted times times its riders: every scheduled one,
// or with actual those with actual times.
func (j *Joint) Add(c *Calc, d *DayData, riders func(Kind) float64, times float64, actual bool) {
	had := len(j.Groups)
	gs := j.LineGroups(d)
	if j.Half {
		j.caps(d, gs, had)
	}
	n := runtime.GOMAXPROCS(0)
	parts := make([][]jconn, n)
	var wg sync.WaitGroup
	S := j.Max * 60
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w * len(d.Conns) / n; i < (w+1)*len(d.Conns)/n; i++ {
				cn := &d.Conns[i]
				k := d.kind(cn)
				r := riders(k)
				if r == 0 || !d.Eligible(cn, c.S.MaxWait) {
					continue
				}
				f := d.Lines[cn.Feeder]
				lists, base := d.Sched, or(f.SA, f.SD)
				if actual {
					if !d.ActualWait(cn, d.Sched, d.Act, 0, 0, c.S.MaxWait, c.S.Lookback).Known {
						continue
					}
					lists, base = d.Act, or(f.AA, f.AD)
				}
				win, _ := window(lists, cn, base, S, func(line, walk int32) (int32, int32) { return gs[line], NoTime })
				q := jconn{w: float32(r * times), f: gs[cn.Feeder], kind: k, toStop: d.Lines[d.Promised(cn)].Stop, c: make([]jcand, len(win))}
				for i, x := range win {
					q.c[i] = jcand{x.v, x.rel + x.walk, x.walk}
				}
				slices.SortFunc(q.c, func(a, b jcand) int { return int(a.at - b.at) })
				parts[w] = append(parts[w], q)
			}
		}()
	}
	wg.Wait()
	if j.same == nil {
		j.same = map[uint64][]int32{}
	}
	for _, p := range parts {
	next:
		for i := range p {
			j.W += float64(p[i].w)
			h := p[i].hash()
			for _, o := range j.same[h] {
				if q := &j.conns[o]; q.kind == p[i].kind && q.f == p[i].f && q.toStop == p[i].toStop && slices.Equal(q.c, p[i].c) {
					q.w += p[i].w
					continue next
				}
			}
			j.same[h] = append(j.same[h], int32(len(j.conns)))
			j.conns = append(j.conns, p[i])
		}
	}
}

func (q *jconn) hash() uint64 {
	h := uint64(14695981039346656037)
	add := func(v int32) { h = (h ^ uint64(uint32(v))) * 1099511628211 }
	add(q.f)
	add(q.kind.Stop)
	add(q.kind.To<<1 | int32(q.kind.ToDir))
	for _, c := range q.c {
		add(c.g)
		add(c.at)
		add(c.walk)
	}
	return h
}

// Allow keeps offsets to what the search may do: none for a group that is fixed, and none over a
// group's largest. It returns how many it changed.
func (j *Joint) Allow(x []int32) (n int) {
	for g := range x {
		c := j.cap[g]
		if j.Fixed != nil && j.Fixed[g] {
			c = 0
		}
		if v := max(-c, min(c, x[g])); v != x[g] {
			x[g] = v
			n++
		}
	}
	return
}

// N is the number of connections held.
func (j *Joint) N() int { return len(j.conns) }

// wait of a connection when group g runs x[g] minutes later: for the earliest departure the rider
// can make, as the calculator takes it.
func (j *Joint) wait(q *jconn, x []int32) int32 {
	xf := int32(0)
	if q.f >= 0 {
		xf = x[q.f] * 60
	}
	best, w := int32(math.MaxInt32), j.Long
	for _, c := range q.c {
		if best != math.MaxInt32 && c.at-j.Max*60 > best {
			break
		}
		t := c.at
		if c.g >= 0 {
			t += x[c.g] * 60
		}
		if t < best && t-c.walk-xf >= 0 {
			best, w = t, t-c.walk-xf
		}
	}
	return min(w, j.Long)
}

// Total is the riders' summed wait, s.
func (j *Joint) Total(x []int32) (t float64) {
	for i := range j.conns {
		t += float64(j.conns[i].w) * float64(j.wait(&j.conns[i], x))
	}
	return
}

func parallel(n int, f func(i int)) {
	next := make(chan int, 64)
	var wg sync.WaitGroup
	for w := 0; w < runtime.GOMAXPROCS(0); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				f(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		next <- i
	}
	close(next)
	wg.Wait()
}

// Apart is the rider wait saved, s, when the connections are split into sets by key and every set
// gets its own best offset within Max, all other sets untouched: the departing route runs later by
// the offset, or earlier where key says flip.
func (j *Joint) Apart(key func(Kind, int32) (k any, flip bool)) (saved float64, sets int) {
	type item struct {
		i    int32
		flip bool
	}
	m := map[any][]item{}
	var order []any
	for i := range j.conns {
		k, fl := key(j.conns[i].kind, j.conns[i].toStop)
		if m[k] == nil {
			order = append(order, k)
		}
		m[k] = append(m[k], item{int32(i), fl})
	}
	res := make([]float64, len(order))
	parallel(len(order), func(oi int) {
		var base, best float64
		for o := -j.Max; o <= j.Max; o++ {
			t := 0.0
			for _, it := range m[order[oi]] {
				q := &j.conns[it.i]
				off := o * 60
				if it.flip {
					off = -off
				}
				w, at := j.Long, int32(math.MaxInt32)
				for _, c := range q.c {
					if c.at-c.walk+off >= 0 && c.at < at {
						at, w = c.at, c.at-c.walk+off
					}
				}
				t += float64(q.w) * float64(min(w, j.Long))
			}
			if o == 0 {
				base = t
			}
			if o == -j.Max || t < best {
				best = t
			}
		}
		res[oi] = base - best
	})
	for _, r := range res {
		saved += r
	}
	return saved, len(order)
}

// trim drops the departures a connection can never use whatever the offsets within the caps: those
// that always leave too early, and those that always leave after one that can always be made.
func (j *Joint) trim() {
	capOf := func(g int32) int32 {
		if g < 0 || j.Fixed != nil && j.Fixed[g] {
			return 0
		}
		return j.cap[g] * 60
	}
	n := 0
	for i := range j.conns {
		q := &j.conns[i]
		cf, sure := capOf(q.f), int32(math.MaxInt32)
		for _, c := range q.c {
			if cg := capOf(c.g); c.at-c.walk-cg-cf >= 0 {
				sure = min(sure, c.at+cg)
			}
		}
		k := 0
		for _, c := range q.c {
			if cg := capOf(c.g); c.at-c.walk+cg+cf >= 0 && c.at-cg <= sure {
				q.c[k] = c
				k++
			}
		}
		q.c = q.c[:k]
		n += k
	}
	all := make([]jcand, 0, n) // side by side in memory
	for i := range j.conns {
		q := &j.conns[i]
		from := len(all)
		all = append(all, q.c...)
		q.c = all[from:len(all):len(all)]
	}
}

// index lists each group's connections. The windows are trimmed to the caps first: Apart, which
// slides further, comes before.
func (j *Joint) index() {
	if j.by != nil {
		return
	}
	j.trim()
	j.by = make([][]int32, len(j.Groups))
	for i := range j.conns {
		q := &j.conns[i]
		add := func(g int32) {
			if g >= 0 && (len(j.by[g]) == 0 || j.by[g][len(j.by[g])-1] != int32(i)) {
				j.by[g] = append(j.by[g], int32(i))
			}
		}
		add(q.f)
		for _, c := range q.c {
			add(c.g)
		}
	}
}

// bestOf is the best offset of one group with every other fixed, and what it saves, s.
func (j *Joint) bestOf(g int32, x []int32) (int32, float64) {
	cur := x[g]
	at := func(o int32) (t float64) {
		x[g] = o
		for _, i := range j.by[g] {
			t += float64(j.conns[i].w) * float64(j.wait(&j.conns[i], x))
		}
		return
	}
	base := at(cur)
	best, bo := base, cur
	for o := -j.cap[g]; o <= j.cap[g]; o++ {
		if t := at(o); t < best-1e-3 {
			best, bo = t, o
		}
	}
	x[g] = cur
	return bo, base - best
}

// Alone sums what each group's best offset saves with every other group where it is, s.
func (j *Joint) Alone() (saved float64, moved int) {
	j.index()
	res := make([]float64, len(j.Groups))
	parallel(len(j.Groups), func(g int) {
		if j.Fixed == nil || !j.Fixed[g] {
			_, res[g] = j.bestOf(int32(g), make([]int32, len(j.Groups)))
		}
	})
	for _, r := range res {
		saved += r
		if r > 0 {
			moved++
		}
	}
	return
}

// Search moves one group at a time to its best offset until nothing improves, from the offsets in
// from (nil: none) and from starts-1 random sets, and returns every end point with its total, the
// best first.
func (j *Joint) Search(starts int, seed int64, from []int32) (xs [][]int32, totals []float64) {
	j.index()
	xs, totals = make([][]int32, starts), make([]float64, starts)
	parallel(starts, func(s int) {
		rng := rand.New(rand.NewSource(seed + int64(s)))
		x := make([]int32, len(j.Groups))
		copy(x, from)
		if s > 0 {
			for g := range x {
				if j.Fixed == nil || !j.Fixed[g] {
					x[g] = rng.Int31n(2*j.cap[g]+1) - j.cap[g]
				}
			}
		}
		for {
			changed := 0
			for _, g := range rng.Perm(len(x)) {
				if len(j.by[g]) == 0 || j.Fixed != nil && j.Fixed[g] {
					continue
				}
				if o, saved := j.bestOf(int32(g), x); saved > 0 {
					x[g] = o
					changed++
				}
			}
			if changed == 0 {
				break
			}
		}
		xs[s], totals[s] = x, j.Total(x)
	})
	best := 0
	for s := range totals {
		if totals[s] < totals[best] {
			best = s
		}
	}
	xs[0], xs[best], totals[0], totals[best] = xs[best], xs[0], totals[best], totals[0]
	return
}

// JointDay is one day in riders under offsets: before and after, over the same connections.
type JointDay struct {
	N, Reached, Wait, Missed, Stranded [2]float64 // with actual times before and after
	Left                               float64    // riders left out: no longer known after the offsets
	LeftReached, LeftWait              [2]float64 // those riders, before, and after if the next departure the log does have is taken
	KnownSched                         [2]float64 // scheduled waits of the riders in N, to see whether they are like the rest
	SchedN                             float64
	Sched                              [2]float64 // every scheduled connection; none later costs LongWait
}

// ScoreJoint scores offsets on a day with the calculator's own ActualWait on departures shifted trip
// by trip.
func ScoreJoint(c *Calc, d *DayData, off func(TripGroup) int32, riders []func(Kind) float64, long int32) []JointDay {
	shift := func(line int32) int32 {
		l := d.Lines[line]
		if l.Trip < 0 {
			return 0
		}
		return off(TripGroup{l.Route, l.Dir, int8(Period(d.Start[l.Trip]))}) * 60
	}
	s1, a1 := d.Shifted(shift, shift)
	n := runtime.GOMAXPROCS(0)
	parts := make([][]JointDay, n)
	parallel(n, func(w int) {
		out := make([]JointDay, len(riders))
		r := make([]float64, len(riders))
		for i := w * len(d.Conns) / n; i < (w+1)*len(d.Conns)/n; i++ {
			cn := &d.Conns[i]
			k := d.kind(cn)
			ridden := false
			for e := range riders {
				r[e] = riders[e](k)
				ridden = ridden || r[e] > 0
			}
			if !ridden || !d.Eligible(cn, c.S.MaxWait) {
				continue
			}
			fs := shift(cn.Feeder)
			o := [2]Outcome{
				d.ActualWait(cn, d.Sched, d.Act, 0, 0, long, c.S.Lookback),
				d.ActualWait(cn, s1, a1, fs, fs, long, c.S.Lookback),
			}
			for e := range out {
				t := &out[e]
				t.SchedN += r[e]
				for b := range o {
					t.Sched[b] += r[e] * float64(o[b].Sched)
				}
				if !o[0].Known {
					continue
				}
				if !o[1].Known {
					t.Left += r[e]
					for b, w := range [2]int32{o[0].Actual, d.nextLogged(cn, a1, fs)} {
						if w >= 0 && w <= long {
							t.LeftReached[b] += r[e]
							t.LeftWait[b] += r[e] * float64(w)
						}
					}
					continue
				}
				for b := range o {
					t.KnownSched[b] += r[e] * float64(o[b].Sched)
				}
				for b := range o {
					t.N[b] += r[e]
					if o[b].Actual < 0 || o[b].Actual > long {
						t.Stranded[b] += r[e]
						t.Missed[b] += r[e]
						continue
					}
					t.Reached[b] += r[e]
					t.Wait[b] += r[e] * float64(o[b].Actual)
					pl := d.Lines[o[b].Prom]
					pa := or(pl.AD, pl.AA)
					if pl.Q != Missing && pa != None {
						if b == 1 {
							pa += shift(o[b].Prom)
						}
						if o[b].Missed(pa) {
							t.Missed[b] += r[e]
						}
					}
				}
			}
		}
		parts[w] = out
	})
	out := make([]JointDay, len(riders))
	for _, p := range parts {
		for e := range p {
			out[e].Add(p[e])
		}
	}
	return out
}

// nextLogged is the actual wait for the first departure the log has, whatever is missing before it.
func (d *DayData) nextLogged(cn *Conn, act map[rds][]dep, fa int32) int32 {
	f := d.Lines[cn.Feeder]
	best, w := int32(math.MaxInt32), int32(-1)
	for _, ln := range cn.Links {
		dd := act[rds{cn.To, ln.to}]
		ready := or(f.AA, f.AD) + fa + ln.walk
		if i := first(dd, ready); i >= 0 && dd[i].t < best {
			best, w = dd[i].t, dd[i].t-ready
		}
	}
	return w
}

// Add adds another day.
func (a *JointDay) Add(b JointDay) {
	for i := 0; i < 2; i++ {
		a.N[i] += b.N[i]
		a.Reached[i] += b.Reached[i]
		a.Wait[i] += b.Wait[i]
		a.Missed[i] += b.Missed[i]
		a.Stranded[i] += b.Stranded[i]
		a.Sched[i] += b.Sched[i]
		a.LeftReached[i] += b.LeftReached[i]
		a.LeftWait[i] += b.LeftWait[i]
		a.KnownSched[i] += b.KnownSched[i]
	}
	a.Left += b.Left
	a.SchedN += b.SchedN
}

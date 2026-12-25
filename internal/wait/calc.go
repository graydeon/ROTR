package wait

import "sort"

// HistMax is the longest wait kept to the second in the histograms; longer ones share the last bucket.
const HistMax = 4 * 3600

// Group sums the connections of one tier and quality, frequent or not.
type Group struct {
	N                     int64 // connections with a scheduled and an actual wait
	SumSched, SumActual   int64 // seconds
	HistSched, HistActual []int64
	Stranded              int64 // no departure after ready time that service day
	MissedKnown, Missed   int64 // the promised departure's actual time is known; it left before the rider was ready
}

// Check sums scheduled waits against half the gap they fall in, per departing route.
type Check struct {
	N, SumWait, SumGap int64
}

// Totals are everything the report needs, all integers so the order of addition never shows.
type Totals struct {
	Days, Feeders           int64
	Kinds                   [5]int64           // lines read, by quality
	G                       [Tiers][2][2]Group // tier, quality (0 measured or predicted, 1 touches estimated), frequent (0) or every 15 min or more (1)
	Sched                   [Tiers]Group       // every scheduled connection, observed or not; only N and SumSched
	SchedRare               [Tiers]int64       // of those, onto a route every 15 min or less often (as the "rare" rows)
	Cut, Unobserved, NoNext [Tiers]int64
	Unknown                 [Tiers]int64            // a departure the rider might have caught is missing from the log
	Gap                     [Tiers]map[int32]*Check // by departing route
	Stations                map[int32]*Group        // station tier, measured only, by station
	Shifts                  []*Shift                // experiments to run alongside, if any
}

func (t *Totals) init() {
	for i := range t.G {
		for j := range t.G[i] {
			for k := range t.G[i][j] {
				t.G[i][j][k].HistSched = make([]int64, HistMax+1)
				t.G[i][j][k].HistActual = make([]int64, HistMax+1)
			}
		}
	}
	t.Gap = [Tiers]map[int32]*Check{{}, {}, {}}
	t.Stations = map[int32]*Group{}
}

func hist(h []int64, w int32) {
	h[min(int(w), HistMax)]++
}

// first returns the index of the first departure at or after t, or -1.
func first(d []dep, t int32) int {
	i := sort.Search(len(d), func(i int) bool { return d[i].t >= t })
	if i == len(d) {
		return -1
	}
	return i
}

type cand struct {
	rd
	tier  int
	links []link // stops of the station (or the one street stop) where this route leaves
}

// Day adds one service day of lines, from every log, to the totals.
func (c *Calc) Day(lines []Line, ntrips int) {
	c.Days++
	for _, l := range lines {
		c.Kinds[l.Q]++
	}
	firstPos := make([]int32, ntrips)
	lastPos := make([]int32, ntrips)
	for i := range firstPos {
		firstPos[i], lastPos[i] = 1<<30, -1
	}
	for _, l := range lines {
		if l.Trip >= 0 {
			firstPos[l.Trip] = min(firstPos[l.Trip], l.Pos)
			lastPos[l.Trip] = max(lastPos[l.Trip], l.Pos)
		}
	}
	street := c.streets(lines, ntrips)

	sched, act, at := departures(lines, lastPos)

	var cands []cand
	for _, f := range lines {
		if f.Trip < 0 || f.Pos == firstPos[f.Trip] {
			continue
		}
		sa := or(f.SA, f.SD)
		if sa == None {
			continue
		}
		c.Feeders++
		cands = cands[:0]
		find := func(k rd) int {
			for i := range cands {
				if cands[i].rd == k {
					return i
				}
			}
			return -1
		}
		for _, ln := range c.links[f.Stop] {
			for _, k := range at[ln.to] {
				if k.route == f.Route {
					continue
				}
				i := find(k)
				if i < 0 {
					cands = append(cands, cand{rd: k, tier: Station})
					i = len(cands) - 1
				}
				cands[i].links = append(cands[i].links, ln)
			}
		}
		for _, ln := range c.hubs[f.Stop] {
			for _, k := range at[ln.to] {
				if k.route == f.Route {
					continue
				}
				i := find(k)
				if i < 0 {
					cands = append(cands, cand{rd: k, tier: Hub})
					i = len(cands) - 1
				}
				if cands[i].tier == Hub {
					cands[i].links = append(cands[i].links, ln)
				}
			}
		}
		for _, sl := range street[rds{rd{f.Route, f.Dir}, f.Stop}] {
			if i := find(sl.rd); i < 0 {
				cands = append(cands, cand{rd: sl.rd, tier: Street, links: []link{{sl.to, sl.walk}}})
			} else if cands[i].tier == Street {
				cands[i].links = append(cands[i].links, link{sl.to, sl.walk})
			}
		}
		for _, cd := range cands {
			c.connect(f, sa, cd, sched, act, lines)
		}
	}
	for _, x := range c.Shifts {
		x.day(c, lines, firstPos, sched, at)
	}
}

func or(a, b int32) int32 {
	if a != None {
		return a
	}
	return b
}

// connect measures one feeder arrival against one departing route.
func (c *Calc) connect(f Line, sa int32, cd cand, sched, act map[rds][]dep, lines []Line) {
	tier := cd.tier
	// scheduled: the earliest departure the rider can make from any of the route's stops here
	var p dep
	pi, pWalk, pReady := -1, int32(0), int32(0)
	var pList []dep
	for _, ln := range cd.links {
		d := sched[rds{cd.rd, ln.to}]
		ready := sa + ln.walk
		if i := first(d, ready); i >= 0 && (pi < 0 || d[i].t < p.t) {
			p, pi, pWalk, pReady, pList = d[i], i, ln.walk, ready, d
		}
	}
	if pi < 0 {
		for _, ln := range cd.links {
			if len(sched[rds{cd.rd, ln.to}]) > 0 { // the route is scheduled here, just not later that day
				c.NoNext[tier]++
				break
			}
		}
		return
	}
	ws := p.t - pReady
	if ws > c.S.MaxWait {
		c.Cut[tier]++
		return
	}
	gap := int32(-1)
	if pi > 0 {
		gap = p.t - pList[pi-1].t
	}
	c.Sched[tier].N++
	c.Sched[tier].SumSched += int64(ws)
	if gap >= 0 && gap <= c.S.MaxWait { // longer gaps are cut at MaxWait, which would bias the check
		g := c.Gap[tier][cd.route]
		if g == nil {
			g = &Check{}
			c.Gap[tier][cd.route] = g
		}
		g.N++
		g.SumWait += int64(ws)
		g.SumGap += int64(gap)
	}
	rare := 0
	if gap < 0 || gap >= c.S.Frequent {
		rare = 1
	}
	c.SchedRare[tier] += int64(rare)

	aa := or(f.AA, f.AD)
	if f.Q == Missing || aa == None {
		c.Unobserved[tier]++
		return
	}
	var cbest dep
	ci, cReady := -1, int32(0)
	for _, ln := range cd.links {
		d := act[rds{cd.rd, ln.to}]
		ready := aa + ln.walk
		if i := first(d, ready); i >= 0 && (ci < 0 || d[i].t < cbest.t) {
			cbest, ci, cReady = d[i], i, ready
		}
	}
	q := 0
	if f.Q == Estimated || lines[p.line].Q == Estimated || ci >= 0 && lines[cbest.line].Q == Estimated {
		q = 1
	}
	g := &c.G[tier][q][rare]
	var st *Group
	if tier == Station && q == 0 {
		s := c.station[f.Stop]
		if st = c.Stations[s]; st == nil {
			st = &Group{}
			c.Stations[s] = st
		}
	}
	// The rider catches the first vehicle at or after ready time. That is only known if no
	// departure that could come first is missing: every scheduled departure of the route here
	// from Lookback before the promised one up to the vehicle caught must be observed.
	until := int32(1<<31 - 1)
	if ci >= 0 {
		until = max(cbest.t, p.t)
	}
	for _, ln := range cd.links {
		d := sched[rds{cd.rd, ln.to}]
		i := first(d, p.t-c.S.Lookback)
		for ; i >= 0 && i < len(d) && d[i].t <= until; i++ {
			if lines[d[i].line].Q == Missing {
				c.Unknown[tier]++
				return
			}
		}
	}
	if ci < 0 {
		g.Stranded++
		g.MissedKnown++
		g.Missed++
		if st != nil {
			st.Stranded++
		}
		return
	}
	wa := cbest.t - cReady
	g.N++
	g.SumSched += int64(ws)
	g.SumActual += int64(wa)
	hist(g.HistSched, ws)
	hist(g.HistActual, wa)
	// missed: the promised vehicle left before the rider was ready for it
	pl := lines[p.line]
	missed := int64(-1)
	if pt := or(pl.AD, pl.AA); pl.Q != Missing && pt != None {
		missed = 0
		if pt < aa+pWalk {
			missed = 1
		}
		g.MissedKnown++
		g.Missed += missed
	}
	if st != nil {
		st.N++
		st.SumSched += int64(ws)
		st.SumActual += int64(wa)
		if missed >= 0 {
			st.MissedKnown++
			st.Missed += missed
		}
	}
}

// departures lists, for every route, direction and stop, the scheduled departures (timetable
// trips) and the actual ones (every line that is not missing), sorted, and which routes leave each stop.
func departures(lines []Line, lastPos []int32) (sched, act map[rds][]dep, at map[int32][]rd) {
	// Departures: scheduled from timetable trips, actual from every line that is not missing.
	// A vehicle at the last stop of its trip is not leaving, nor is one with no timetable trip at the
	// last stop recorded of it, if timetable trips of its route and direction end there. If none do, the
	// record stopped and the vehicle went on. A recorded time is a departure, else an arrival (Boston
	// bus history records one time per stop).
	ends := map[rds]bool{}
	for _, l := range lines {
		if l.Trip >= 0 && l.Pos == lastPos[l.Trip] {
			ends[rds{rd{l.Route, l.Dir}, l.Stop}] = true
		}
	}
	sched, act, at = map[rds][]dep{}, map[rds][]dep{}, map[int32][]rd{}
	seen := map[rds]bool{}
	note := func(k rds) {
		if !seen[k] {
			seen[k] = true
			at[k.stop] = append(at[k.stop], k.rd)
		}
	}
	for i, l := range lines {
		k := rds{rd{l.Route, l.Dir}, l.Stop}
		if l.Trip >= 0 && l.Pos == lastPos[l.Trip] || l.Last && ends[k] {
			continue
		}
		if l.Trip >= 0 {
			if t := or(l.SD, l.SA); t != None {
				sched[k] = append(sched[k], dep{t, int32(i)})
				note(k)
			}
		}
		if l.Q != Missing {
			if t := or(l.AD, l.AA); t != None {
				act[k] = append(act[k], dep{t, int32(i)})
				note(k)
			}
		}
	}
	for _, m := range []map[rds][]dep{sched, act} {
		for _, d := range m {
			sort.Slice(d, func(i, j int) bool { return d[i].t < d[j].t || d[i].t == d[j].t && d[i].line < d[j].line })
		}
	}
	for s := range at {
		v := at[s]
		sort.Slice(v, func(i, j int) bool { return v[i].route < v[j].route || v[i].route == v[j].route && v[i].dir < v[j].dir })
	}

	return
}

// streets is the day's street links: each route and direction's longest trip is its stop pattern.
func (c *Calc) streets(lines []Line, ntrips int) map[rds][]slink {
	count := make([]int32, ntrips)
	longest := map[rd]int32{} // trip with the most stops, per route and direction
	for _, l := range lines {
		if l.Trip >= 0 {
			count[l.Trip]++
		}
	}
	for _, l := range lines {
		if l.Trip >= 0 {
			k := rd{l.Route, l.Dir}
			if b, ok := longest[k]; !ok || count[l.Trip] > count[b] {
				longest[k] = l.Trip
			}
		}
	}
	of := map[int32]rd{}
	for k, t := range longest {
		of[t] = k
	}
	stops := map[rd][]Line{}
	for _, l := range lines {
		if k, ok := of[l.Trip]; ok && l.Trip >= 0 {
			stops[k] = append(stops[k], l)
		}
	}
	patterns := map[rd][]int32{}
	for k, ls := range stops {
		sort.Slice(ls, func(i, j int) bool { return ls[i].Pos < ls[j].Pos })
		for _, l := range ls {
			patterns[k] = append(patterns[k], l.Stop)
		}
	}
	return c.streetLinks(patterns)
}

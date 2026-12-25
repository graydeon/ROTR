// Package wait measures how long riders wait at transfers, from the timetable and the event logs.
//
// A connection is a scheduled arrival of one route at a stop, paired with each other route
// (and direction) that leaves from a linked stop. Ready time = arrival + walk + slack. The wait
// is the next departure at or after ready time, minus ready time: from scheduled times, and
// again from actual times. Every connection counts the same.
package wait

import (
	"math"
	"sort"
)

// Settings are the plain knobs of the calculation.
type Settings struct {
	WalkSpeed float64 // metres per second, for stop pairs without min_transfer_time
	WalkMin   int32   // seconds, the least walk between two stops
	Slack     int32   // seconds added to every walk
	Radius    float64 // metres, for street transfers
	MaxWait   int32   // seconds: a scheduled wait longer than this is not a connection
	Frequent  int32   // seconds: a scheduled gap at or above this is "every 15 minutes or more"
	Lookback  int32   // seconds: scheduled departures this long before the promised one must be observed too
}

var Default = Settings{WalkSpeed: 1.2, WalkMin: 60, Slack: 30, Radius: 250, MaxWait: 3600, Frequent: 900, Lookback: 1800}

// Tiers of transfer.
const (
	Station = iota // stops under one parent station, or listed in transfers.txt
	Street         // stops of different routes within Radius, reduced by the corridor rule
	Hub            // hub stops within HubRadius, in a timetable that marks no stations (see hubs)
	Tiers
)

type link struct {
	to   int32
	walk int32 // seconds from arrival to ready: walk plus slack, or the timetable's min_transfer_time
}

type rd struct {
	route int32
	dir   int8
}

type rds struct {
	rd
	stop int32
}

type slink struct {
	rd
	to   int32
	walk int32
}

type dep struct{ t, line int32 }

// Calc accumulates waits over service days.
type Calc struct {
	S              Settings
	Routes, StopNs *Names
	TripNames      *Names  // trip ids of the day Days is handing out
	stops          []*Stop // by interned stop id; nil when not in stops.txt
	station        []int32 // stop id -> id of its station (itself when it has no parent)
	links          map[int32][]link
	hubs           map[int32][]link // hub tier: other hub stops within HubRadius, and the stop itself
	HubStops       int              // stops the hub rule marked
	HubFeeds       []string         // timetables it was applied to (those marking no stations)
	near           map[int32][]link // street neighbours within Radius, walk filled in
	minTime        map[[2]int32]int32
	minWalk        map[[2]int32]int32
	routeType      map[string]string
	Totals
}

// NewCalc builds the station links from the timetable.
func NewCalc(tt *Timetable, s Settings) *Calc {
	c := &Calc{S: s, Routes: NewNames(), StopNs: NewNames(), links: map[int32][]link{}, hubs: map[int32][]link{}, near: map[int32][]link{}, minTime: map[[2]int32]int32{}, minWalk: map[[2]int32]int32{}, routeType: tt.RouteType}
	c.Totals.init()
	for _, id := range tt.Order {
		c.StopNs.ID([]byte(id))
		c.stops = append(c.stops, tt.Stops[id])
	}
	for _, id := range tt.Order {
		c.station = append(c.station, c.stationOf(id))
	}
	byStation := map[string][]int32{}
	for i, id := range tt.Order {
		if s := tt.Stops[id]; s.Parent != "" {
			byStation[s.Parent] = append(byStation[s.Parent], int32(i))
		}
	}
	rows := c.stopPairs(tt.Transfers, byStation)
	never := map[[2]int32]bool{}
	for _, r := range rows {
		switch {
		case r.Type == 3:
			never[r.pair] = true
		case r.Type <= 2:
			if r.MinTime >= 0 {
				c.minTime[r.pair] = int32(r.MinTime)
			}
			if r.MinWalk >= 0 {
				c.minWalk[r.pair] = int32(r.MinWalk)
			}
		}
	}
	pair := map[[2]int32]bool{}
	add := func(a, b int32) {
		if never[[2]int32{a, b}] || pair[[2]int32{a, b}] {
			return
		}
		pair[[2]int32{a, b}] = true
		c.links[a] = append(c.links[a], link{b, c.walk(a, b)})
	}
	for _, id := range tt.Order { // in file order, so links are built the same way every run
		s := tt.Stops[id]
		if s.Parent == "" {
			continue
		}
		a, _ := c.StopNs.Lookup(id)
		for _, b := range byStation[s.Parent] {
			add(a, b)
		}
	}
	for _, r := range rows {
		if r.Type <= 2 {
			add(r.pair[0], r.pair[1])
		}
	}
	c.neighbours(never)
	for _, id := range tt.Order { // in file order, so links are built the same way every run
		if !tt.Hubs[id] {
			continue
		}
		a, _ := c.StopNs.Lookup(id)
		if !c.isStationLink(a, a) && !never[[2]int32{a, a}] {
			c.hubs[a] = append(c.hubs[a], link{a, c.walk(a, a)})
		}
		for _, n := range c.near[a] {
			if n.to != a && tt.Hubs[c.StopNs.Name(n.to)] && c.dist(a, n.to) <= HubRadius && !c.isStationLink(a, n.to) {
				c.hubs[a] = append(c.hubs[a], n)
			}
		}
	}
	c.HubStops, c.HubFeeds = len(tt.Hubs), tt.HubFeeds
	return c
}

// pairRow is a transfers.txt row for one pair of stops.
type pairRow struct {
	Transfer
	pair [2]int32
	wide int // how many of its ends name a station
}

// stopPairs turns transfers.txt into rows between stops, in file order. A row that names a station
// holds for every stop of the station (New York names stations at both ends of every row), except
// for a pair of stops that a row naming fewer stations gives.
func (c *Calc) stopPairs(ts []Transfer, byStation map[string][]int32) []pairRow {
	ends := func(id string) ([]int32, int) {
		if kids := byStation[id]; len(kids) > 0 {
			return kids, 1
		}
		if v, ok := c.StopNs.Lookup(id); ok {
			return []int32{v}, 0
		}
		return nil, 0
	}
	var all, out []pairRow
	least := map[[2]int32]int{}
	for _, t := range ts {
		as, wa := ends(t.From)
		bs, wb := ends(t.To)
		for _, a := range as {
			for _, b := range bs {
				r := pairRow{t, [2]int32{a, b}, wa + wb}
				if w, ok := least[r.pair]; !ok || r.wide < w {
					least[r.pair] = r.wide
				}
				all = append(all, r)
			}
		}
	}
	for _, r := range all {
		if r.wide == least[r.pair] {
			out = append(out, r)
		}
	}
	return out
}

func (c *Calc) stationOf(id string) int32 {
	s := c.stopByID(id)
	if s != nil && s.Parent != "" {
		if p, ok := c.StopNs.Lookup(s.Parent); ok {
			return p
		}
	}
	v, _ := c.StopNs.Lookup(id)
	return v
}

func (c *Calc) stopByID(id string) *Stop {
	if v, ok := c.StopNs.Lookup(id); ok && int(v) < len(c.stops) {
		return c.stops[v]
	}
	return nil
}

func (c *Calc) stop(id int32) *Stop {
	if int(id) < len(c.stops) {
		return c.stops[id]
	}
	return nil
}

// Metres between two stops, or +Inf without positions.
func (c *Calc) dist(a, b int32) float64 {
	sa, sb := c.stop(a), c.stop(b)
	if sa == nil || sb == nil || !sa.HasPos || !sb.HasPos {
		return math.Inf(1)
	}
	const r = 6371000
	la := (sa.Lat + sb.Lat) / 2 * math.Pi / 180
	dx := (sb.Lon - sa.Lon) * math.Pi / 180 * math.Cos(la)
	dy := (sb.Lat - sa.Lat) * math.Pi / 180
	return r * math.Sqrt(dx*dx+dy*dy)
}

// walk is the time from arrival to ready. MBTA's min_transfer_time is min_walk_time plus its own
// suggested buffer, so slack is added only to a walk: min_walk_time + slack when the timetable gives
// it, else min_transfer_time alone, else the distance at WalkSpeed (at least WalkMin) + slack.
func (c *Calc) walk(a, b int32) int32 {
	if v, ok := c.minWalk[[2]int32{a, b}]; ok {
		return v + c.S.Slack
	}
	if v, ok := c.minTime[[2]int32{a, b}]; ok {
		return v
	}
	d := c.dist(a, b)
	if math.IsInf(d, 1) {
		return c.S.WalkMin + c.S.Slack
	}
	return max(c.S.WalkMin, int32(math.Round(d/c.S.WalkSpeed))) + c.S.Slack
}

// neighbours finds, for every boarding stop with a position, the stops within Radius (itself included),
// without the pairs the timetable says cannot be transferred between.
func (c *Calc) neighbours(never map[[2]int32]bool) {
	cell := func(s *Stop) [2]int { return [2]int{int(math.Floor(s.Lat * 400)), int(math.Floor(s.Lon * 300))} } // about 280 m by 250 m
	grid := map[[2]int][]int32{}
	for i, s := range c.stops {
		if s != nil && s.HasPos {
			grid[cell(s)] = append(grid[cell(s)], int32(i))
		}
	}
	for i, s := range c.stops {
		if s == nil || !s.HasPos {
			continue
		}
		g := cell(s)
		// cells to look at each way: 1 at the default radius, more for a larger one or, east and west, far north
		ny := int(c.S.Radius/(111195.0/400)) + 1
		nx := int(c.S.Radius/(111195.0/300*0.99*max(0.01, math.Cos(s.Lat*math.Pi/180)))) + 1
		for dy := -ny; dy <= ny; dy++ {
			for dx := -nx; dx <= nx; dx++ {
				for _, j := range grid[[2]int{g[0] + dy, g[1] + dx}] {
					if !never[[2]int32{int32(i), j}] && c.dist(int32(i), j) <= c.S.Radius {
						c.near[int32(i)] = append(c.near[int32(i)], link{j, c.walk(int32(i), j)})
					}
				}
			}
		}
		sort.Slice(c.near[int32(i)], func(a, b int) bool { return c.near[int32(i)][a].to < c.near[int32(i)][b].to })
	}
}

func (c *Calc) isStationLink(a, b int32) bool {
	for _, l := range c.links[a] {
		if l.to == b {
			return true
		}
	}
	return false
}

// isTierLink is true for a pair of stops the station or the hub tier already links.
func (c *Calc) isTierLink(a, b int32) bool {
	if c.isStationLink(a, b) {
		return true
	}
	for _, l := range c.hubs[a] {
		if l.to == b {
			return true
		}
	}
	return false
}

// streetLinks applies the corridor rule to the day's longest stop pattern of every route and direction.
// For each pair of patterns (A arriving, B leaving), the stops of A with a stop of B within Radius
// form runs along A. A run of three or more stops keeps its first and last stop; a run of one or
// two keeps its closest pair. Pairs that are station or hub links are left to those tiers.
func (c *Calc) streetLinks(patterns map[rd][]int32) map[rds][]slink {
	keys := make([]rd, 0, len(patterns))
	for k := range patterns {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].route < keys[j].route || keys[i].route == keys[j].route && keys[i].dir < keys[j].dir
	})
	on := map[int32][]rd{} // stop -> patterns through it
	for _, k := range keys {
		for _, s := range patterns[k] {
			on[s] = append(on[s], k)
		}
	}
	out := map[rds][]slink{}
	type hit struct {
		to   int32
		d    float64
		walk int32
	}
	for _, a := range keys {
		pa := patterns[a]
		best := map[rd][]hit{} // per B: nearest B stop for each index of A, or to = -1
		for i, s := range pa {
			for _, n := range c.near[s] {
				for _, b := range on[n.to] {
					if b.route == a.route {
						continue
					}
					h := best[b]
					if h == nil {
						h = make([]hit, len(pa))
						for k := range h {
							h[k].to = -1
						}
						best[b] = h
					}
					if d := c.dist(s, n.to); h[i].to < 0 || d < h[i].d || d == h[i].d && n.to < h[i].to {
						h[i] = hit{n.to, d, n.walk}
					}
				}
			}
		}
		for b, h := range best {
			keep := func(i int) {
				if !c.isTierLink(pa[i], h[i].to) {
					k := rds{a, pa[i]}
					out[k] = append(out[k], slink{b, h[i].to, h[i].walk})
				}
			}
			for i := 0; i < len(h); {
				if h[i].to < 0 {
					i++
					continue
				}
				j := i
				for j < len(h) && h[j].to >= 0 {
					j++
				}
				if j-i >= 3 {
					keep(i)
					keep(j - 1)
				} else {
					k := i
					for x := i + 1; x < j; x++ {
						if h[x].d < h[k].d {
							k = x
						}
					}
					keep(k)
				}
				i = j
			}
		}
	}
	for k := range out { // map order must not leak into results
		sort.Slice(out[k], func(i, j int) bool {
			x, y := out[k][i], out[k][j]
			return x.route < y.route || x.route == y.route && (x.dir < y.dir || x.dir == y.dir && x.to < y.to)
		})
	}
	return out
}

// HubGroups joins hub stops linked by the hub rule into hubs: for each interned stop id, the id of
// its hub (the lowest stop id in it), or -1 for a stop that is not a hub stop.
func (c *Calc) HubGroups() []int32 {
	g := make([]int32, c.StopNs.Len())
	for i := range g {
		g[i] = -1
	}
	var find func(a int32) int32
	find = func(a int32) int32 {
		for g[a] != a {
			g[a] = g[g[a]]
			a = g[a]
		}
		return a
	}
	for a, ls := range c.hubs {
		if g[a] < 0 {
			g[a] = a
		}
		for _, l := range ls {
			if g[l.to] < 0 {
				g[l.to] = l.to
			}
			ra, rb := find(a), find(l.to)
			if ra != rb {
				g[max(ra, rb)] = min(ra, rb)
			}
		}
	}
	for i := range g {
		if g[i] >= 0 {
			g[i] = find(int32(i))
		}
	}
	return g
}

// StopName is a stop's name from stops.txt, or its id.
func (c *Calc) StopName(id int32) string {
	if s := c.stop(id); s != nil && s.Name != "" {
		return s.Name
	}
	return c.StopNs.Name(id)
}

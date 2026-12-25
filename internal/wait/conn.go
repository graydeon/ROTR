package wait

import "sort"

// Conn is one station connection of a service day: a timetable trip arriving at a stop, onto one
// other route and direction leaving from a stop of the same station (or one transfers.txt links).
// It counts whenever the departing route is scheduled there that day at all, so a shift cannot
// push a connection out of the set.
type Conn struct {
	Feeder  int32  // line index of the arrival
	To      rd     // departing route and direction
	Station int32  // station of the arrival stop
	Links   []link // stops of the departing route here, with the time from arrival to ready
	Street  bool   // a street transfer (to a stop within the street radius), not a station one
	Hub     bool   // a hub transfer (see hubs)
}

// DayData is one service day prepared for the optimizer.
type DayData struct {
	Date       string
	Lines      []Line
	Sched, Act map[rds][]dep
	Conns      []Conn
	W          []int64 // weight of each connection (Weigh); nil: every connection the same
	Start      []int32 // scheduled start of each trip of the day
}

// Prepare lists the station connections of one day of lines, and with street also its street
// connections, and with hub its hub connections, found as the calculator finds them.
func (c *Calc) Prepare(date string, lines []Line, ntrips int, street, hub bool) *DayData {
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
	sched, act, at := departures(lines, lastPos)
	d := &DayData{Date: date, Lines: lines, Sched: sched, Act: act, Start: make([]int32, ntrips)}
	var streets map[rds][]slink
	if street {
		streets = c.streets(lines, ntrips)
	}
	for _, l := range lines {
		if l.Trip >= 0 && l.Pos == firstPos[l.Trip] {
			d.Start[l.Trip] = or(l.SD, l.SA)
		}
	}
	for i, f := range lines {
		if f.Trip < 0 || f.Pos == firstPos[f.Trip] || or(f.SA, f.SD) == None {
			continue
		}
		start := len(d.Conns)
		for _, ln := range c.links[f.Stop] {
			for _, k := range at[ln.to] {
				if k.route == f.Route || len(sched[rds{k, ln.to}]) == 0 {
					continue
				}
				j := start
				for j < len(d.Conns) && d.Conns[j].To != k {
					j++
				}
				if j == len(d.Conns) {
					d.Conns = append(d.Conns, Conn{Feeder: int32(i), To: k, Station: c.station[f.Stop]})
				}
				d.Conns[j].Links = append(d.Conns[j].Links, ln)
			}
		}
		for _, ln := range c.hubs[f.Stop] {
			if !hub {
				break
			}
			for _, k := range at[ln.to] {
				if k.route == f.Route || len(sched[rds{k, ln.to}]) == 0 {
					continue
				}
				j := start
				for j < len(d.Conns) && d.Conns[j].To != k {
					j++
				}
				if j == len(d.Conns) {
					d.Conns = append(d.Conns, Conn{Feeder: int32(i), To: k, Station: c.station[f.Stop], Hub: true})
				} else if !d.Conns[j].Hub {
					continue // a station connection to this route wins
				}
				d.Conns[j].Links = append(d.Conns[j].Links, ln)
			}
		}
		for _, sl := range streets[rds{rd{f.Route, f.Dir}, f.Stop}] {
			if len(sched[rds{sl.rd, sl.to}]) == 0 {
				continue
			}
			j := start
			for j < len(d.Conns) && d.Conns[j].To != sl.rd {
				j++
			}
			if j == len(d.Conns) {
				d.Conns = append(d.Conns, Conn{Feeder: int32(i), To: sl.rd, Station: c.station[f.Stop], Street: true})
			} else if !d.Conns[j].Street {
				continue // a station or hub connection to this route wins, as in the calculator
			}
			d.Conns[j].Links = append(d.Conns[j].Links, link{sl.to, sl.walk})
		}
	}
	return d
}

// SchedWait is the scheduled wait of a connection when the feeder's route runs delta seconds later
// than the departing route, capped at limit (also when nothing leaves later that day).
// Delta is in seconds; the result is the wait for the earliest departure the rider can make.
func (d *DayData) SchedWait(cn *Conn, delta, limit int32) int32 {
	f := d.Lines[cn.Feeder]
	sa := or(f.SA, f.SD)
	// the earliest departure the rider can make, as the calculator takes it
	best, dt := limit, int32(-1)
	for _, ln := range cn.Links {
		dd := d.Sched[rds{cn.To, ln.to}]
		ready := sa + ln.walk + delta
		if i := first(dd, ready); i >= 0 && (dt < 0 || dd[i].t < dt) {
			dt, best = dd[i].t, min(limit, dd[i].t-ready)
		}
	}
	return best
}

// TripStart is the scheduled start of a line's trip, or the line's own time if it has no trip.
func (d *DayData) TripStart(line int32) int32 {
	l := d.Lines[line]
	if l.Trip >= 0 {
		return d.Start[l.Trip]
	}
	return or(l.SD, l.SA)
}

// Promised is the line of the earliest scheduled departure a connection's rider can make, -1 if none.
func (d *DayData) Promised(cn *Conn) int32 {
	f := d.Lines[cn.Feeder]
	var p dep
	pi := int32(-1)
	for _, ln := range cn.Links {
		dd := d.Sched[rds{cn.To, ln.to}]
		if i := first(dd, or(f.SA, f.SD)+ln.walk); i >= 0 && (pi < 0 || dd[i].t < p.t) {
			p, pi = dd[i], dd[i].line
		}
	}
	return pi
}

// Eligible reports whether a connection counts: something leaves after ready time that day,
// within limit, at the timetable as it stands.
func (d *DayData) Eligible(cn *Conn, limit int32) bool {
	return d.SchedWait(cn, 0, limit+1) <= limit
}

// Shifted returns copies of the departure lists with every line moved by off(line) seconds,
// scheduled times by sched(line) and actual times by act(line), re-sorted.
func (d *DayData) Shifted(sched, act func(int32) int32) (s, a map[rds][]dep) {
	mv := func(m map[rds][]dep, by func(int32) int32) map[rds][]dep {
		out := make(map[rds][]dep, len(m))
		for k, v := range m {
			w := make([]dep, len(v))
			for i, x := range v {
				w[i] = dep{x.t + by(x.line), x.line}
			}
			sort.Slice(w, func(i, j int) bool { return w[i].t < w[j].t || w[i].t == w[j].t && w[i].line < w[j].line })
			out[k] = w
		}
		return out
	}
	return mv(d.Sched, sched), mv(d.Act, act)
}

// Outcome of one connection on actual times.
type Outcome struct {
	Sched, Actual int32 // seconds; Actual is -1 when stranded
	NoNext        bool  // nothing scheduled leaves after ready time that day
	Known         bool  // measured: feeder, promised vehicle and vehicle caught measured, no departure that might come first missing
	Prom          int32 // line of the promised departure, -1 if none
	Ready         int32 // actual ready time at the stop of the vehicle caught (or of the promised one if stranded)
	Walk          int32 // walk and margin to the vehicle caught (or to the promised one if stranded), s
}

// ActualWait measures a connection on departure lists from Shifted, with the feeder moved by
// fs (scheduled) and fa (actual) seconds. Scheduled waits are capped at limit like SchedWait.
// Known follows the calculator's rules for a measured connection.
func (d *DayData) ActualWait(cn *Conn, sched, act map[rds][]dep, fs, fa, limit, lookback int32) Outcome {
	f := d.Lines[cn.Feeder]
	o := Outcome{Sched: limit, Actual: -1, Prom: -1}
	sa := or(f.SA, f.SD) + fs
	var p dep
	pi, pw := -1, int32(0)
	for _, ln := range cn.Links {
		dd := sched[rds{cn.To, ln.to}]
		ready := sa + ln.walk
		if i := first(dd, ready); i >= 0 && (pi < 0 || dd[i].t < p.t) {
			p, pi, pw = dd[i], i, ln.walk
			o.Sched = min(limit, dd[i].t-ready)
		}
	}
	o.NoNext = pi < 0
	if pi >= 0 {
		o.Prom = p.line
	}
	aa := or(f.AA, f.AD)
	if pi < 0 || !Observed(f.Q) || aa == None {
		return o
	}
	aa += fa
	o.Ready, o.Walk = aa+pw, pw
	var cb dep
	ci, cReady := -1, int32(0)
	for _, ln := range cn.Links {
		dd := act[rds{cn.To, ln.to}]
		ready := aa + ln.walk
		if i := first(dd, ready); i >= 0 && (ci < 0 || dd[i].t < cb.t) {
			cb, ci, cReady = dd[i], i, ready
			o.Walk = ln.walk
		}
	}
	if !Observed(d.Lines[p.line].Q) || ci >= 0 && !Observed(d.Lines[cb.line].Q) {
		return o
	}
	until := int32(1<<31 - 1)
	if ci >= 0 {
		until = max(cb.t, p.t)
	}
	for _, ln := range cn.Links {
		dd := sched[rds{cn.To, ln.to}]
		for i := first(dd, p.t-lookback); i >= 0 && i < len(dd) && dd[i].t <= until; i++ {
			if d.Lines[dd[i].line].Q == Missing {
				return o
			}
		}
	}
	o.Known = true
	if ci >= 0 {
		o.Actual = cb.t - cReady
	}
	return o
}

// Missed reports whether the rider was ready after the promised vehicle actually left (as the
// calculator counts it; a stranded rider has missed too). promisedAct is that vehicle's actual
// departure as it runs after any shift. Only meaningful when o.Known.
func (o Outcome) Missed(promisedAct int32) bool {
	return o.Actual < 0 || promisedAct != None && promisedAct < o.Ready
}

// Route is the departing route's interned id.
func (k rd) Route() int32 { return k.route }

// Stop is the timetable's stop by id, or nil.
func (c *Calc) Stop(id string) *Stop { return c.stopByID(id) }

package wait

import (
	"math"
	"runtime"
	"slices"
	"sync"
)

// The wait split: where the minutes of a transfer come from. For every kind of connection (Kind)
// the scheduled wait is measured with the departing route's list slid by every whole offset within
// about half its headway, everything else fixed. The least of those is what the two headways leave;
// the rest of the scheduled wait is what timing could win for that kind alone. NOT TIMETABLES: every
// kind gets its own best offset, as if no other connection existed.

// SplitOpts are the choices of a split.
type SplitOpts struct {
	Limit    int32 // a scheduled wait longer than this is not a connection, s
	LongWait int32 // an actual wait longer than this is stranded, and what a rider with no later departure is charged, s
	Step     int32 // offsets are multiples of this, s
	Range    int32 // largest offset, s; 0: half the departing headway, rounded up to a step
	InPeriod bool  // slide only the departures of the kind's own period of the day, the others stay
}

// KindSplit is one kind of connection over all days added.
type KindSplit struct {
	Kind
	Tier           int
	ToStop         int32 // stop most riders leave from (first day seen)
	HeadA, HeadB   int32 // median gap between feeder arrivals, and between departures, s; 0: none
	Even           bool  // both routes run at even gaps here, the same every day
	GapA, GapB     int32 // even kinds: the two even gaps, s
	Phase          int32 // even kinds: the first feeder's scheduled wait (departure - ready, mod GapB), s
	days           int
	NTrips         int     // feeder arrivals of the first day
	cost, costK    []int64 // scheduled wait at each offset, s: every connection; those with actual times
	r              int32   // offsets are -r..r steps
	N, Floor       int64   // every eligible connection; walk and margin to the promised departure, s
	NK, FloorK, WA int64   // with actual times and a vehicle caught within LongWait; walk to it; actual wait
	Stranded       int64   // with actual times, nothing caught
	NL, FloorL, WL int64   // caught after more than LongWait
	costL          []int64
	Best           int32 // best offset of the departing route, s
}

func atOffset(cost []int64, r, step, off int32) int64 { return cost[off/step+r] }

// Sched, SchedBest: summed scheduled wait as it stands and at the kind's best offset, every connection.
func (k *KindSplit) Sched() int64                { return k.cost[k.r] }
func (k *KindSplit) SchedBest(step int32) int64  { return atOffset(k.cost, k.r, step, k.Best) }
func (k *KindSplit) SchedK() int64               { return k.costK[k.r] }
func (k *KindSplit) SchedKBest(step int32) int64 { return atOffset(k.costK, k.r, step, k.Best) }
func (k *KindSplit) SchedL() int64               { return k.costL[k.r] }
func (k *KindSplit) SchedLBest(step int32) int64 { return atOffset(k.costL, k.r, step, k.Best) }

// Split adds up days of connections by kind.
type Split struct {
	O     SplitOpts
	Kinds []*KindSplit
	of    map[Kind]int32
	Days  int
}

// medianGap is the median gap of sorted times, over gaps with an end in the period; 0 if none.
func medianGap(ts []int32, period int8) int32 {
	var g []int32
	for i := 1; i < len(ts); i++ {
		if ts[i] > ts[i-1] && (int8(Period(ts[i])) == period || int8(Period(ts[i-1])) == period) {
			g = append(g, ts[i]-ts[i-1])
		}
	}
	if len(g) == 0 {
		return 0
	}
	slices.Sort(g)
	return g[len(g)/2]
}

func evenGap(ts []int32) int32 {
	if len(ts) < 2 {
		return 0
	}
	g := ts[1] - ts[0]
	for i := 2; i < len(ts); i++ {
		if ts[i]-ts[i-1] != g {
			return 0
		}
	}
	return g
}

// slid is one link's departures: those that slide and those that stay.
type slid struct {
	walk      int32
	move, fix []dep
}

// Add adds a day.
func (sp *Split) Add(c *Calc, d *DayData) {
	if sp.of == nil {
		sp.of = map[Kind]int32{}
	}
	sp.Days++
	o := sp.O
	// scheduled arrivals per route, direction and stop, for the feeders' headways
	arr := map[rds][]int32{}
	for i := range d.Conns {
		f := d.Lines[d.Conns[i].Feeder]
		if i > 0 && d.Conns[i].Feeder == d.Conns[i-1].Feeder {
			continue
		}
		k := rds{rd{f.Route, f.Dir}, f.Stop}
		arr[k] = append(arr[k], or(f.SA, f.SD))
	}
	for _, v := range arr {
		slices.Sort(v)
	}
	type todo struct{ conn, prom int32 }
	byKind := map[int32][]todo{}
	for i := range d.Conns {
		cn := &d.Conns[i]
		if !d.Eligible(cn, o.Limit) {
			continue
		}
		f := d.Lines[cn.Feeder]
		k := Kind{Stop: f.Stop, From: f.Route, To: cn.To.route, FromDir: f.Dir, ToDir: cn.To.dir, Period: int8(Period(or(f.SA, f.SD)))}
		ki, ok := sp.of[k]
		if !ok {
			ki = int32(len(sp.Kinds))
			sp.of[k] = ki
			t := Station
			if cn.Hub {
				t = Hub
			} else if cn.Street {
				t = Street
			}
			sp.Kinds = append(sp.Kinds, &KindSplit{Kind: k, Tier: t})
		}
		byKind[ki] = append(byKind[ki], todo{int32(i), d.Promised(cn)})
	}
	ids := make(chan int32, 256)
	var wg sync.WaitGroup
	for w := 0; w < runtime.GOMAXPROCS(0); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var ls []slid
			for ki := range ids {
				k, ts := sp.Kinds[ki], byKind[ki]
				if k.days == 0 {
					n := map[int32]int{}
					for _, t := range ts {
						s := d.Lines[t.prom].Stop
						n[s]++
						if n[s] > n[k.ToStop] || n[s] == n[k.ToStop] && s < k.ToStop {
							k.ToStop = s
						}
					}
				}
				sp.headways(d, k, arr[rds{rd{k.From, k.FromDir}, k.Stop}], ts[0].conn)
				for _, t := range ts {
					cn := &d.Conns[t.conn]
					f := d.Lines[cn.Feeder]
					sa := or(f.SA, f.SD)
					ls = ls[:0]
					var walk int32
					for _, ln := range cn.Links {
						s := slid{walk: ln.walk, move: d.Sched[rds{cn.To, ln.to}]}
						if o.InPeriod {
							var in, out []dep
							for _, x := range s.move {
								if int8(Period(x.t)) == k.Period {
									in = append(in, x)
								} else {
									out = append(out, x)
								}
							}
							s.move, s.fix = in, out
						}
						ls = append(ls, s)
						if ln.to == d.Lines[t.prom].Stop {
							walk = ln.walk
						}
					}
					k.N++
					k.Floor += int64(walk)
					oc := d.ActualWait(cn, d.Sched, d.Act, 0, 0, o.Limit, c.S.Lookback)
					into := [2][]int64{k.cost, nil}
					if oc.Known {
						caught := oc.Actual
						switch {
						case caught < 0:
							k.Stranded++
						case caught > o.LongWait:
							k.NL++
							k.WL += int64(caught)
							k.FloorL += int64(oc.Walk)
							into[1] = k.costL
						default:
							k.NK++
							k.WA += int64(caught)
							k.FloorK += int64(oc.Walk)
							into[1] = k.costK
						}
					}
					for j := -k.r; j <= k.r; j++ {
						w := int64(slidWait(ls, sa, j*o.Step, o.LongWait))
						into[0][j+k.r] += w
						if into[1] != nil {
							into[1][j+k.r] += w
						}
					}
				}
				k.days++
			}
		}()
	}
	for ki := range byKind {
		ids <- ki
	}
	close(ids)
	wg.Wait()
}

// slidWait is the scheduled wait for the earliest departure a rider arriving at sa can make when the
// sliding departures run off seconds later; none within limit counts as limit.
func slidWait(ls []slid, sa, off, limit int32) int32 {
	best, w := int32(math.MaxInt32), limit
	for _, l := range ls {
		if i := first(l.move, sa+l.walk-off); i >= 0 && l.move[i].t+off < best {
			best = l.move[i].t + off
			w = best - sa - l.walk
		}
		if i := first(l.fix, sa+l.walk); i >= 0 && l.fix[i].t < best {
			best = l.fix[i].t
			w = best - sa - l.walk
		}
	}
	return min(w, limit)
}

// headways fills in a kind's headways on its first day and checks on every day whether both routes
// run at even gaps, for the check on paper.
func (sp *Split) headways(d *DayData, k *KindSplit, arr []int32, conn int32) {
	to := rds{rd{k.To, k.ToDir}, k.ToStop}
	var deps []int32
	for _, x := range d.Sched[to] {
		deps = append(deps, x.t)
	}
	if k.days == 0 {
		k.HeadA, k.HeadB = medianGap(arr, k.Period), medianGap(deps, k.Period)
		r := sp.O.Range
		if r == 0 {
			h := k.HeadB
			if h == 0 || h > 7200 {
				h = 7200
			}
			r = (h + 1) / 2
		}
		k.r = (r + sp.O.Step - 1) / sp.O.Step
		k.cost, k.costK, k.costL = make([]int64, 2*k.r+1), make([]int64, 2*k.r+1), make([]int64, 2*k.r+1)
	}
	// even: the feeders of the period, and every departure they could use at any offset tried
	var in []int32
	for _, t := range arr {
		if int8(Period(t)) == k.Period {
			in = append(in, t)
		}
	}
	even, phase, hb := false, int32(0), int32(0)
	ha := evenGap(in)
	cn := &d.Conns[conn]
	walk := int32(-1)
	for _, ln := range cn.Links {
		if ln.to == k.ToStop {
			walk = ln.walk
		}
	}
	if ha > 0 && len(cn.Links) == 1 && walk >= 0 {
		span := k.r * sp.O.Step
		a, b := first(d.Sched[to], in[0]+walk-span), first(d.Sched[to], in[len(in)-1]+walk+span)
		if a >= 0 && b >= 0 {
			// the route must already be running at the earliest time asked for, and the offsets cover a whole gap
			if hb = evenGap(deps[a : b+1]); hb > 0 && deps[a]-(in[0]+walk-span) <= hb && 2*span+sp.O.Step >= hb {
				even, phase = true, (((deps[a]-in[0]-walk)%hb)+hb)%hb
			}
		}
	}
	if k.days == 0 {
		k.Even, k.Phase, k.GapA, k.GapB, k.NTrips = even, phase, ha, hb, len(in)
	} else if k.Even && (!even || phase != k.Phase || ha != k.GapA || hb != k.GapB || len(in) != k.NTrips) {
		k.Even = false
	}
}

// Done picks each kind's best offset: the least scheduled wait over every connection of the kind on
// all days, the smallest offset if several tie.
func (sp *Split) Done() {
	for _, k := range sp.Kinds {
		b := int32(0)
		for j := int32(1); j <= k.r; j++ {
			for _, x := range []int32{j, -j} {
				if k.cost[x+k.r] < k.cost[b+k.r] {
					b = x
				}
			}
		}
		k.Best = b * sp.O.Step
	}
}

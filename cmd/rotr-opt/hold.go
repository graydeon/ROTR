package main

import (
	"bufio"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/graydeon/rotr/internal/wait"
)

// hold: the holding ceiling. A bus about to leave waits for a late feeder whose rider the
// timetable promised that departure, if the rider is ready within H of when the bus would leave
// (perfect knowledge of arrivals: a ceiling). Every connection is rescored by the calculator.
func hold(args []string) {
	fs := flag.NewFlagSet("hold", flag.ExitOnError)
	var feeds list
	fs.Var(&feeds, "gtfs", "timetable for stops and transfers (repeat for each in force)")
	days := fs.String("days", "", "comma-separated service dates to score")
	tiers := fs.String("tiers", "hub", "transfers protected: any of station, hub, street")
	rare := fs.Bool("rare", false, "protect only connections onto routes every 15 min or less often")
	hs := fs.String("H", "60,120,180", "longest holds to try, seconds, comma-separated")
	byHub := fs.String("by-hub", "", "write per hub and day the hub connections in scope (with -rules: with or without a rule) before and after, one file per H: this prefix + H")
	show := fs.Int("show", 10, "print this many holds of the first day for checking by hand")
	rulesPath := fs.String("rules", "", "hold only for these rules (stop, from route, to route, period, max hold s; a header line); -H is then ignored and only the rules' connections are protected")
	predPath := fs.String("pred", "", "a bus knows only the feeder's prediction as it stood when the bus would leave (file from bench/predictions.py); without it, arrivals are known exactly (ceiling)")
	pairStats := fs.String("pair-stats", "", "write per stop, from route, to route and period the holds it set and what its own riders gained, one file per H: this prefix + H")
	fs.BoolVar(&wait.UsePositions, "positions", false, "count positioned lines (from vehicle positions) as observed; reports then say MIXED")
	fs.Parse(args)
	if len(feeds) == 0 || *days == "" || fs.NArg() == 0 {
		fs.Usage()
		os.Exit(2)
	}
	tt, err := wait.ReadTimetables(feeds)
	check(err)
	c := wait.NewCalc(tt, wait.Default)
	want := map[string]bool{}
	for _, d := range strings.Split(*days, ",") {
		want[d] = true
	}
	var H []int32
	for _, h := range strings.Split(*hs, ",") {
		v, err := strconv.Atoi(h)
		check(err)
		H = append(H, int32(v))
	}
	var rules map[string]int32
	if *rulesPath != "" {
		rules = readRules(*rulesPath)
		H = []int32{0}
	}
	var preds map[string]map[string][]predAt
	if *predPath != "" {
		preds = readPreds(*predPath)
	}
	tier := map[string]bool{}
	for _, t := range strings.Split(*tiers, ",") {
		tier[t] = true
	}
	protected := func(d *wait.DayData, cn *wait.Conn) bool {
		t := "station"
		if cn.Hub {
			t = "hub"
		} else if cn.Street {
			t = "street"
		}
		return tier[t] && (!*rare || d.Rare(cn, c.S.Frequent))
	}
	// pair: stop of the feeder, its route, the departing route, period of the departing trip's start
	pairOf := func(d *wait.DayData, feeder, prom int32) string {
		f, b := d.Lines[feeder], d.Lines[prom]
		return fmt.Sprintf("%s\t%s\t%s\t%d", c.StopNs.Name(f.Stop), c.Routes.Name(f.Route), c.Routes.Name(b.Route), wait.Period(d.TripStart(prom)))
	}
	type pstat struct {
		days                         map[string]bool
		holds, sec, n, gain, firedOn int64
	}
	stats := make([]map[string]*pstat, len(H))
	for i := range stats {
		stats[i] = map[string]*pstat{}
	}
	stat := func(hi int, k string) *pstat {
		p := stats[hi][k]
		if p == nil {
			p = &pstat{days: map[string]bool{}}
			stats[hi][k] = p
		}
		return p
	}
	const limit = 3600
	g := c.HubGroups()
	var dates []string
	type res struct {
		scope, all, other, inScope                [2]wait.TripDay // before, after; other: every connection not protected; inScope: in -tiers and -rare, protected by a rule or not
		hub                                       [2]map[int32]wait.TripDay
		holds, trips, over60, sec, changed, iters int64
	}
	out := make([][]res, len(H)) // per H, per day
	shown := 0
	check(wait.Days(c, fs.Args(), want, func(date string, lines []wait.Line, n int) {
		for _, l := range lines {
			c.Kinds[l.Q]++
		}
		dates = append(dates, date)
		d := c.Prepare(date, lines, n, true, true)
		var reqs []wait.HoldReq
		var reqKey []string
		type kept struct {
			i     int32
			prot  bool
			o     wait.Outcome
			miss  bool
			known bool
			group int32
			key   string
			in    bool
		}
		var ks []kept
		for i := range d.Conns {
			cn := &d.Conns[i]
			if !d.Eligible(cn, limit) {
				continue
			}
			p := protected(d, cn)
			in := p
			key := ""
			if p {
				prom, walk := d.PromisedWalk(cn)
				if prom >= 0 {
					key = pairOf(d, cn.Feeder, prom)
				}
				h, ok := rules[key]
				if rules != nil && !ok {
					p = false
				} else if prom >= 0 {
					reqs = append(reqs, wait.HoldReq{Feeder: cn.Feeder, Dep: prom, Walk: walk, H: h})
					reqKey = append(reqKey, key)
				}
			}
			o := d.ActualWait(cn, d.Sched, d.Act, 0, 0, limit, c.S.Lookback)
			if !o.Known {
				continue
			}
			grp := int32(-1)
			if in && cn.Hub {
				grp = g[d.Lines[cn.Feeder].Stop]
			}
			ks = append(ks, kept{int32(i), p, o, o.Missed(actDep(d, o.Prom, nil)), actDep(d, o.Prom, nil) != wait.None, grp, key, in})
		}
		canHold := func(l int32) bool { return c.IsBus(lines[l].Route) && wait.Observed(lines[l].Q) }
		zero := func(int32) int32 { return 0 }
		var pred wait.Predictor
		if preds != nil {
			pd := preds[date]
			pred = func(f, t int32) (int32, bool) {
				l := lines[f]
				ps := pd[fmt.Sprintf("%s|%d|%s|%d", c.Routes.Name(l.Route), l.Dir, c.StopNs.Name(l.Stop), l.SA)]
				i := sort.Search(len(ps), func(i int) bool { return ps[i].ts > t }) - 1
				if i < 0 {
					return 0, false
				}
				return ps[i].p, true
			}
		}
		for hi, h := range H {
			dep, arr, bind, it := wait.Holds(lines, reqs, h, canHold, pred)
			_, act := d.Shifted(zero, func(l int32) int32 { return dep[l] })
			var r res
			r.hub = [2]map[int32]wait.TripDay{{}, {}}
			r.iters = int64(it)
			held := map[int32]bool{}
			for l := range lines {
				if x := dep[l] - arr[l]; x > 0 {
					r.holds++
					r.sec += int64(x)
					if x > 60 {
						r.over60++
					}
					held[lines[l].Trip] = true
					if b := bind[l]; b >= 0 {
						ps := stat(hi, reqKey[b])
						ps.holds++
						ps.sec += int64(x)
						ps.days[date] = true
					}
					if hi == len(H)-1 && shown < *show {
						shown++
						printHold(c, d, int32(l), x, reqs, arr)
					}
				}
			}
			r.trips = int64(len(held))
			for _, k := range ks {
				cn := &d.Conns[k.i]
				o := d.ActualWait(cn, d.Sched, act, 0, arr[cn.Feeder], limit, c.S.Lookback)
				if !o.Known {
					continue
				}
				miss, known := o.Missed(actDep(d, o.Prom, dep)), actDep(d, o.Prom, nil) != wait.None
				if o.Actual != k.o.Actual {
					r.changed++
				}
				if k.key != "" {
					ps := stat(hi, k.key)
					ps.n++
					ps.gain += int64(cost(k.o) - cost(o))
				}
				for side, x := range []struct {
					o           wait.Outcome
					miss, known bool
				}{{k.o, k.miss, k.known}, {o, miss, known}} {
					tally(&r.all[side], x.o, x.miss, x.known)
					if k.prot {
						tally(&r.scope[side], x.o, x.miss, x.known)
					} else {
						tally(&r.other[side], x.o, x.miss, x.known)
					}
					if k.in {
						tally(&r.inScope[side], x.o, x.miss, x.known)
					}
					if k.group >= 0 {
						t := r.hub[side][k.group]
						tally(&t, x.o, x.miss, x.known)
						r.hub[side][k.group] = t
					}
				}
			}
			out[hi] = append(out[hi], r)
		}
	}))
	if preds != nil {
		fmt.Printf("HOLDING RULE ON PREDICTIONS: a bus knows only the feeder's prediction as the live feed stood when the bus would leave; it holds if the rider is predicted ready within the rule's limit, then waits until the rider is actually ready or the limit has passed; ")
	} else {
		fmt.Printf("HOLDING CEILING (perfect knowledge of arrivals); ")
	}
	fmt.Printf("(a first-order estimate: a held bus is not slowed further by the riders it picks up; the cost to riders already on board is not counted, there is no ridership data)\n")
	fmt.Printf("RULE: a bus about to leave waits for a late feeder whose rider the timetable promised that departure, if the rider is ready (arrival + walk + %d s) within H of when the bus would leave; the hold passes to every later stop of the trip; holds cascade; rail never holds\n", c.S.Slack)
	fmt.Printf("PROTECTED: %s transfers%s; RESCORED: every connection of every tier, both directions\n", *tiers, map[bool]string{true: ", onto routes every 15 min or less often only", false: ""}[*rare])
	fmt.Printf("%s; \"actual\" below means %s; days %s\n\n", c.Sources(), c.Observed(), strings.Join(dates, ","))
	for hi, h := range H {
		var sc, al, ot, is [2]wait.TripDay
		var holds, trips, over, sec, changed, unsettled int64
		hubs := [2]map[int32][]wait.TripDay{{}, {}}
		var per []float64
		for di, r := range out[hi] {
			for s := 0; s < 2; s++ {
				sc[s] = addDay(sc[s], r.scope[s])
				al[s] = addDay(al[s], r.all[s])
				ot[s] = addDay(ot[s], r.other[s])
				is[s] = addDay(is[s], r.inScope[s])
				for grp, t := range r.hub[s] {
					if hubs[s][grp] == nil {
						hubs[s][grp] = make([]wait.TripDay, len(dates))
					}
					hubs[s][grp][di] = t
				}
			}
			holds, trips, over, sec, changed = holds+r.holds, trips+r.trips, over+r.over60, sec+r.sec, changed+r.changed
			if r.iters < 0 {
				unsettled++
			}
			per = append(per, avg(r.scope[1].SumWait, r.scope[1].Reached)-avg(r.scope[0].SumWait, r.scope[0].Reached))
		}
		nd := float64(len(dates))
		better := 0
		for _, p := range per {
			if p < 0 {
				better++
			}
		}
		if rules != nil {
			fmt.Printf("RULES: %d from %s\n", len(rules), *rulesPath)
		} else {
			fmt.Printf("H = %d s\n", h)
		}
		line := func(name string, t [2]wait.TripDay) {
			fmt.Printf("  %-32s %d conn.: wait %.4f -> %.4f min (%+.4f); missed %.3f%% -> %.3f%%; stranded %d -> %d\n", name, t[0].N,
				avg(t[0].SumWait, t[0].Reached), avg(t[1].SumWait, t[1].Reached), avg(t[1].SumWait, t[1].Reached)-avg(t[0].SumWait, t[0].Reached),
				100*float64(t[0].Missed)/float64(max(1, t[0].MissKnown)), 100*float64(t[1].Missed)/float64(max(1, t[1].MissKnown)), t[0].Stranded, t[1].Stranded)
		}
		line("protected connections", sc)
		if rules != nil {
			line("in scope, with or without a rule", is)
		}
		line("every connection, all tiers", al)
		line("every connection not protected", ot)
		fmt.Printf("  protected, days better %d of %d\n", better, len(per))
		fmt.Printf("  COST: %.0f holds a day on %.0f trips a day; %.0f vehicle-minutes of hold a day; %.1f%% of holds over 60 s; mean hold %.0f s; %d connections' actual wait changed; %d days did not settle\n",
			float64(holds)/nd, float64(trips)/nd, float64(sec)/60/nd, 100*float64(over)/float64(max(1, holds)), float64(sec)/float64(max(1, holds)), changed, unsettled)
		fmt.Printf("  SUMMARY\tH %d\tprotected n %d\t%.4f\t%.4f\t%+.4f\tmissed %.3f\t%.3f\tstranded %d\t%d\tall %+.4f\tmissed %.3f\t%.3f\tstranded %d\t%d\tholds/day %.0f\ttrips/day %.0f\tveh-min/day %.0f\tover60 %.1f%%\tdays better %d/%d\tscope n %d\t%+.4f\tmissed %.3f\t%.3f\tstranded %d\t%d\tother %+.4f\n\n",
			h, sc[0].N, avg(sc[0].SumWait, sc[0].Reached), avg(sc[1].SumWait, sc[1].Reached), avg(sc[1].SumWait, sc[1].Reached)-avg(sc[0].SumWait, sc[0].Reached),
			100*float64(sc[0].Missed)/float64(max(1, sc[0].MissKnown)), 100*float64(sc[1].Missed)/float64(max(1, sc[1].MissKnown)), sc[0].Stranded, sc[1].Stranded,
			avg(al[1].SumWait, al[1].Reached)-avg(al[0].SumWait, al[0].Reached),
			100*float64(al[0].Missed)/float64(max(1, al[0].MissKnown)), 100*float64(al[1].Missed)/float64(max(1, al[1].MissKnown)), al[0].Stranded, al[1].Stranded,
			float64(holds)/nd, float64(trips)/nd, float64(sec)/60/nd, 100*float64(over)/float64(max(1, holds)), better, len(per),
			is[0].N, avg(is[1].SumWait, is[1].Reached)-avg(is[0].SumWait, is[0].Reached),
			100*float64(is[0].Missed)/float64(max(1, is[0].MissKnown)), 100*float64(is[1].Missed)/float64(max(1, is[1].MissKnown)), is[0].Stranded, is[1].Stranded,
			avg(ot[1].SumWait, ot[1].Reached)-avg(ot[0].SumWait, ot[0].Reached))
		if *byHub != "" {
			writeHubRows(fmt.Sprintf("%s%d", *byHub, h), c, dates, hubs[0], hubs[1])
		}
		if *pairStats != "" {
			f, err := os.Create(fmt.Sprintf("%s%d", *pairStats, h))
			check(err)
			w := bufio.NewWriter(f)
			fmt.Fprintln(w, "stop\tfrom_route\tto_route\tperiod\tdays_fired\tholds\thold_s\tconnections\tgain_s")
			for k, p := range stats[hi] {
				fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%d\t%d\n", k, len(p.days), p.holds, p.sec, p.n, p.gain)
			}
			check(w.Flush())
			check(f.Close())
		}
	}
}

// actDep is a line's actual departure, moved by dep if given; None if unknown or no line.
func actDep(d *wait.DayData, line int32, dep []int32) int32 {
	if line < 0 {
		return wait.None
	}
	l := d.Lines[line]
	t := l.AD
	if t == wait.None {
		t = l.AA
	}
	if t == wait.None || !wait.Observed(l.Q) {
		return wait.None
	}
	if dep != nil {
		t += dep[line]
	}
	return t
}

func tally(t *wait.TripDay, o wait.Outcome, miss, known bool) {
	t.N++
	t.SchedN++
	if o.Actual < 0 {
		t.Stranded++
	} else {
		t.Reached++
		t.SumWait += int64(o.Actual)
	}
	if known || o.Actual < 0 {
		t.MissKnown++
		if miss {
			t.Missed++
		}
	}
}

func addDay(a, b wait.TripDay) wait.TripDay { return tot([]wait.TripDay{a, b}) }

// printHold prints one hold with the riders that asked for it, for checking against the log.
func printHold(c *wait.Calc, d *wait.DayData, l int32, x int32, reqs []wait.HoldReq, arr []int32) {
	b := d.Lines[l]
	fmt.Printf("HOLD %s route %s trip-start %d stop %s: actual departure %s held %d s (carried in %d s)\n", d.Date, c.Routes.Name(b.Route), d.TripStart(l),
		c.StopNs.Name(b.Stop), clock(actDep(d, l, nil)), x, arr[l])
	for _, r := range reqs {
		if r.Dep == l {
			f := d.Lines[r.Feeder]
			fmt.Printf("    for route %s trip-start %d stop %s: actual arrival %s (+%d s carried), walk+slack %d s\n", c.Routes.Name(f.Route), d.TripStart(r.Feeder),
				c.StopNs.Name(f.Stop), clock(f.AA), arr[r.Feeder], r.Walk)
		}
	}
}

func clock(t int32) string {
	if t == wait.None {
		return "none"
	}
	return fmt.Sprintf("%02d:%02d:%02d", t/3600, t/60%60, t%60)
}

// cost of an outcome for the pair statistics: the actual wait, stranded = 180 min.
func cost(o wait.Outcome) int32 {
	if o.Actual < 0 {
		return wait.StrandedWait
	}
	return o.Actual
}

// readRules reads stop, from route, to route, period, max hold (s) per line after a header.
func readRules(path string) map[string]int32 {
	b, err := os.ReadFile(path)
	check(err)
	out := map[string]int32{}
	for i, ln := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.Split(ln, "\t")
		if i == 0 || len(f) < 5 {
			continue
		}
		h, err := strconv.Atoi(f[4])
		check(err)
		out[strings.Join(f[:4], "\t")] = int32(h)
	}
	return out
}

type predAt struct{ ts, p int32 }

// readPreds reads date, route, direction, stop, scheduled arrival, feed time, predicted arrival
// (times in seconds of the service day), lines of one stop visit in feed-time order.
func readPreds(path string) map[string]map[string][]predAt {
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		z, err := gzip.NewReader(f)
		check(err)
		r = z
	}
	sc := bufio.NewScanner(r)
	out := map[string]map[string][]predAt{}
	for sc.Scan() {
		x := strings.Split(sc.Text(), "\t")
		if len(x) != 7 || x[0] == "date" {
			continue
		}
		ts, err1 := strconv.Atoi(x[5])
		p, err2 := strconv.Atoi(x[6])
		if err1 != nil || err2 != nil {
			continue
		}
		if out[x[0]] == nil {
			out[x[0]] = map[string][]predAt{}
		}
		k := x[1] + "|" + x[2] + "|" + x[3] + "|" + x[4]
		out[x[0]][k] = append(out[x[0]][k], predAt{int32(ts), int32(p)})
	}
	check(sc.Err())
	return out
}

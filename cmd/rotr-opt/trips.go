package main

import (
	"bufio"
	"compress/gzip"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/graydeon/rotr/internal/wait"
)

// trips: the single-trip ceiling experiment. Every bus trip may move as a whole by whole minutes,
// no vehicle limits: NOT A VALID TIMETABLE.
func trips(args []string) {
	fs := flag.NewFlagSet("trips", flag.ExitOnError)
	var feeds list
	fs.Var(&feeds, "gtfs", "timetable for stops and transfers (repeat for each in force)")
	tune := fs.String("tune", "", "comma-separated service dates (YYYY-MM-DD) to choose moves on")
	test := fs.String("test", "", "comma-separated service dates to score on only")
	tiers := fs.String("tiers", "hub,street", "transfer tiers scored: any of station, hub, street")
	rare := fs.Bool("rare", false, "only connections onto routes every 15 min or less often")
	objective := fs.String("objective", "plain", "plain (average actual wait) or buffer (no reward below -buffer, plus -miss-penalty per missed connection)")
	buffer := fs.Int("buffer", 3, "with -objective buffer: minutes beyond the walk below which a wait earns nothing")
	penalty := fs.Int("miss-penalty", 5, "with -objective buffer: minutes per missed connection")
	move := fs.Int("max-move", 3, "largest move of a trip, minutes")
	head := fs.Int("headway", 2, "largest change of the gap between neighbouring trips of a route and direction, minutes")
	majority := fs.Float64("majority", 2.0/3, "a move must lower the objective on at least this share of tune days")
	sweeps := fs.Int("sweeps", 10, "most passes over the trips")
	control := fs.String("control", "", "random: score random allowed moves instead of searching; shuffle: search on tune days whose delays are swapped between trips of a route and direction; zeromean: search on tune days with each route, direction and period's mean delay over the tune days removed; zeromean-stop: the same per stop; schedule: search on tune days where every observed vehicle ran exactly to the timetable")
	load := fs.String("load", "", "score these moves (trip key, minutes) instead of searching")
	loadRoutes := fs.String("load-routes", "", "score these route offsets (route, minutes; a header line) instead of searching: every trip of the route moves")
	byHub := fs.String("by-hub", "", "write test-day totals per hub and day here, hub connections only, before and after the moves")
	byHubTune := fs.String("by-hub-tune", "", "the same for the tune days")
	unit := fs.String("unit", "trip", "what moves: trip (each bus trip) or route (one offset for every trip of a route; -max-move is the largest offset)")
	var blockDays list
	fs.Var(&blockDays, "blocks", "with -unit route: FEED:YYYYMMDD whose vehicle blocks the offsets must fit, strict stop rule (repeat; the tightest gap wins)")
	lay := fs.Int("layover", 3, "with -blocks: minimum layover, minutes")
	guard := fs.Float64("hub-guard", -1, "guarded hub search: no hub may get worse on the tune days by more than this many minutes per connection with actual times (stranded = 180 min); -1: off")
	floor := fs.Float64("hub-floor", 20, "with -hub-guard: hubs with fewer connections with actual times a tune day are guarded together as one group")
	shuffleHubs := fs.Bool("shuffle-hubs", false, "with -hub-guard: control, hub labels shuffled between hub stops for the search (reports use the real hubs)")
	draws := fs.Int("draws", 20, "with -control random: draws")
	seed := fs.Int64("seed", 1, "random seed")
	out := fs.String("moves", "", "write the moves here (trip key, minutes)")
	ridersPath := fs.String("riders", "", "ESTIMATED riders per connection (bench/connriders.py): results are also given per estimated rider, for every estimate in the file")
	longWait := fs.Int("long-wait", 0, "an actual wait longer than this many minutes counts as stranded (a missed last bus of the morning is not an 18-hour wait); 0: every wait counts as it is")
	riderWeight := fs.String("rider-weight", "", "with -riders: the search counts each connection by this estimate (a column of the file); without it, every connection the same")
	singles := fs.String("singles", "", "write every move tried alone from no moves here, with what it would change on the tune days and the rules it breaks, and run nothing else")
	byKind := fs.String("by-kind", "", "with -riders: write totals per kind of connection and day here (gzip), tune and test days, before and after the moves")
	fs.BoolVar(&wait.UsePositions, "positions", false, "count positioned lines (from vehicle positions) as observed; reports then say MIXED")
	fs.Parse(args)
	if len(feeds) == 0 || *tune == "" || *test == "" || fs.NArg() == 0 {
		fs.Usage()
		os.Exit(2)
	}
	s := wait.Default
	tt, err := wait.ReadTimetables(feeds)
	check(err)
	c := wait.NewCalc(tt, s)
	var sc wait.TripScope
	for _, t := range strings.Split(*tiers, ",") {
		switch t {
		case "station":
			sc.Station = true
		case "hub":
			sc.Hub = true
		case "street":
			sc.Street = true
		default:
			check(fmt.Errorf("-tiers: %q", t))
		}
	}
	sc.RareOnly = *rare
	tuneDays, testDays := strings.Split(*tune, ","), strings.Split(*test, ",")
	newModel := func() *wait.TripModel {
		m := &wait.TripModel{MaxMove: int32(*move), MaxHead: int32(*head), Limit: 3600, Majority: *majority, LongWait: int32(*longWait * 60)}
		switch *objective {
		case "plain":
		case "buffer":
			m.Buffer, m.Penalty = int32(*buffer*60)-s.Slack, int32(*penalty*60)
		default:
			check(fmt.Errorf("-objective: plain or buffer"))
		}
		return m
	}
	want := func(ds []string) map[string]bool {
		w := map[string]bool{}
		for _, d := range ds {
			w[d] = true
		}
		return w
	}
	rng := rand.New(rand.NewSource(*seed))
	if *unit != "trip" && *unit != "route" {
		check(fmt.Errorf("-unit: trip or route"))
	}
	if len(blockDays) > 0 && *unit != "route" {
		check(fmt.Errorf("-blocks needs -unit route"))
	}
	unitKeys := func(keys []string) []string {
		if *unit == "route" {
			for i, k := range keys {
				if k != "" {
					keys[i] = strings.SplitN(k, "|", 2)[0] + "|0||0"
				}
			}
		}
		return keys
	}
	tv := &wait.TripVars{Index: map[string]int32{}}
	stopNames := c.StopNs
	loaded := *load != "" || *loadRoutes != ""
	var lmoves map[string]int8 // trip key or route -> minutes
	if loaded {
		lmoves = readMoves(*load + *loadRoutes)
	}
	var means map[dkey]*dsum
	byStop := *control == "zeromean-stop"
	if *control == "zeromean" || byStop {
		means = map[dkey]*dsum{}
		check(wait.Days(c, fs.Args(), want(tuneDays), func(date string, lines []wait.Line, n int) { addDelays(means, lines, n, byStop) }))
	}
	day := func(m *wait.TripModel, create, shuffle bool) func(string, []wait.Line, int) {
		return func(date string, lines []wait.Line, n int) {
			for _, l := range lines {
				c.Kinds[l.Q]++
			}
			if shuffle {
				shuffleDelays(lines, rng)
			}
			if means != nil {
				zeroMean(means, lines, n, byStop)
			}
			if *control == "schedule" && create {
				for i := range lines {
					if l := &lines[i]; wait.Observed(l.Q) {
						l.AA, l.AD = l.SA, l.SD
					}
				}
			}
			keys := unitKeys(c.TripKeys(lines, n, stopNames))
			vars := make([]int32, n)
			for i, k := range keys {
				vars[i] = tv.Var(c, k, create)
			}
			d := c.Prepare(date, lines, n, sc.Street, sc.Hub)
			m.Add(c, d, func(line int32) int32 {
				if t := d.Lines[line].Trip; t >= 0 {
					return vars[t]
				}
				return -1
			}, sc, true)
		}
	}
	mt := newModel()
	mt.Lean = *ridersPath != "" // memory
	check(wait.Days(c, fs.Args(), want(tuneDays), day(mt, true, *control == "shuffle")))
	if len(mt.Days) != len(tuneDays) {
		check(fmt.Errorf("tune days found: %d of %d", len(mt.Days), len(tuneDays)))
	}
	var vl *wait.Problem
	var pidx, vidx []int32 // route variable -> vehicle-limit route, and back
	if len(blockDays) > 0 {
		var bs []*wait.Blocks
		for _, fd := range blockDays {
			i := strings.LastIndex(fd, ":")
			if i < 0 {
				check(fmt.Errorf("-blocks: FEED:YYYYMMDD, got %q", fd))
			}
			b, err := wait.ReadBlocks(fd[:i], fd[i+1:])
			check(err)
			bs = append(bs, b)
		}
		vl = wait.VehicleLimits(bs, int32(*lay*60), *move)
		vidx = make([]int32, len(vl.Names))
		for i, r := range vl.Names { // every route a push can reach needs a variable
			vidx[i] = tv.Var(c, r+"|0||0", true)
		}
	}
	tv.Link()
	mt.V = tv
	x := make([]int8, len(tv.Keys))
	// grow gives variables made since x was sized their loaded move.
	grow := func() {
		for v := len(x); v < len(tv.Keys); v++ {
			x = append(x, 0)
		}
		if loaded {
			for v, k := range tv.Keys {
				if mv, ok := lmoves[k]; ok {
					x[v] = mv
				} else if mv, ok := lmoves["route:"+tv.Route[v]]; ok {
					x[v] = mv
				}
			}
		}
	}
	grow()

	if *unit == "route" {
		valid := "NOT A VALID TIMETABLE: no vehicle limits"
		if len(blockDays) > 0 {
			valid = "vehicle limits below"
		}
		fmt.Printf("ONE OFFSET PER ROUTE (%s). Every trip of a bus route moves by the same whole minutes within +-%d; one route at a time, no route pushed along", valid, *move)
	} else {
		fmt.Printf("SINGLE-TRIP CEILING (NOT A VALID TIMETABLE: no vehicle limits). Each bus trip moves as a whole by whole minutes within +-%d; neighbouring trips of a route and direction keep their gap within %d min", *move, *head)
	}
	fmt.Printf("; a move must lower the objective in total and on at least %.0f%% of tune days, strand no more riders and lose no last connection of the day\n", 100**majority)
	fmt.Printf("SCOPE: %s transfers%s; ready = arrival + walk + %d s\n", *tiers, map[bool]string{true: ", onto routes every 15 min or less often only", false: ""}[*rare], s.Slack)
	if mt.Buffer > 0 {
		fmt.Printf("OBJECTIVE: actual wait on the tune days, no reward below %d s (%d min beyond the walk), + %d min per missed connection; stranded = 180 min\n", mt.Buffer, *buffer, *penalty)
	} else {
		fmt.Printf("OBJECTIVE: average actual wait on the tune days; stranded = 180 min\n")
	}
	if *longWait > 0 {
		fmt.Printf("LONG WAITS: an actual wait over %d min counts as stranded, before and after\n", *longWait)
	}
	fmt.Printf("%s; \"actual\" below means %s\n", c.Sources(), c.Observed())
	if *control == "shuffle" {
		fmt.Printf("CONTROL: tune-day delays swapped at random between trips of the same route and direction, each day\n")
	}
	if means != nil {
		fmt.Printf("CONTROL: tune-day delays with the mean delay over the tune days removed per route, direction, period (by trip start: before 9:00, 9:00-13:30, 13:30-16:00, 16:00-18:30, after)%s; %s\n",
			map[bool]string{true: " and stop", false: ""}[byStop], meanSummary(means))
	}
	if *control == "schedule" {
		fmt.Printf("CONTROL: tune days with every observed vehicle on time (actual = scheduled)\n")
	}
	if loaded {
		fmt.Printf("LOADED: moves from %s%s, no search\n", *load, *loadRoutes)
	}
	fmt.Printf("trips that may move: %d (bus trips seen on the tune days); tune connections %d (%d with actual times)\n", len(tv.Keys), len(mt.Conns), countKnown(mt))

	if vl != nil {
		pidx = make([]int32, len(tv.Keys))
		for v := range pidx {
			pidx[v] = vl.Index(tv.Route[v])
		}
		mt.NetStrand = true
		mt.Move = func(x []int8, v int32, val int8) ([]int32, []int8, bool) {
			if pidx[v] < 0 {
				return nil, nil, false
			}
			rs, vs, ok := vl.Push(offsets(vl, pidx, x), pidx[v], int(val))
			if !ok {
				return nil, nil, false
			}
			vars, vals := make([]int32, len(rs)), make([]int8, len(rs))
			for k, r := range rs {
				if vidx[r] < 0 {
					return nil, nil, false
				}
				vars[k], vals[k] = vidx[r], int8(vs[k])
			}
			return vars, vals, true
		}
		fmt.Printf("VEHICLES: one offset per route must fit the vehicle blocks of %s (minimum layover %d min; a vehicle driving to another stop keeps its whole gap, the stop id must match; a route's move pushes the routes its vehicles tie to it, each by the least it must; a move may strand riders on the tune days only if it unstrands as many): a valid timetable\n", strings.Join(blockDays, ", "), *lay)
	}
	var riders map[string][]float64
	var ests []string
	if *ridersPath != "" {
		riders, ests = readRiders(*ridersPath)
		fmt.Printf("RIDERS: ESTIMATES from %s, never measured; tune connections with no actual times are left out of the tune days' scheduled figures\n", *ridersPath)
	}
	if *riderWeight != "" {
		e := slices.Index(ests, *riderWeight)
		if e < 0 {
			check(fmt.Errorf("-rider-weight: %q is not in %v", *riderWeight, ests))
		}
		mt.W = kindWeights(c, mt, riders, len(ests))[e]
		fmt.Printf("OBJECTIVE WEIGHTS: each connection counts by its estimated riders (%s)\n", *riderWeight)
	}
	if *guard >= 0 {
		hubGuard(c, mt, *floor, *guard, *shuffleHubs, rng)
	}
	mt.Index(x)
	if *singles != "" {
		f, err := os.Create(*singles)
		check(err)
		nd := float64(len(mt.Days))
		fmt.Fprintln(f, "key\tminutes\tvehicles_allow\tmoves_with_it\tobjective_change_min_day\ttune_days_better\tstranded_net\tstranded_net_weighted\tlast_departures_lost_net")
		for _, r := range mt.Single(x) {
			fmt.Fprintf(f, "%s\t%d\t%v\t%d\t%.2f\t%d\t%d\t%.3f\t%d\n", tv.Keys[r.V], r.Val, r.Allowed, r.Vars, r.Change/60/nd, r.Better, r.Strand, r.StrandRiders, r.NoNext)
		}
		check(f.Close())
		return
	}
	if *control != "random" && !loaded {
		order := make([]int32, len(tv.Keys))
		for i := range order {
			order[i] = int32(i)
		}
		start := time.Now()
		mt.Progress = func(sw, n int) {
			fmt.Fprintf(os.Stderr, "sweep %d: %d moves, %s\n", sw, n, time.Since(start).Round(time.Second))
		}
		n := mt.Descent(x, *sweeps, order)
		fmt.Printf("search: %d moves accepted\n", n)
		if vl != nil && !vl.Feasible(offsets(vl, pidx, x)) {
			check(fmt.Errorf("search left the vehicle limits"))
		}
	}

	ms := newModel()
	ms.V = tv
	var checked, differ, unknown int64
	var example string
	check(wait.Days(c, fs.Args(), want(testDays), func(date string, lines []wait.Line, n int) {
		keys := unitKeys(c.TripKeys(lines, n, stopNames))
		vars := make([]int32, n)
		for i, k := range keys {
			vars[i] = tv.Var(c, k, loaded)
		}
		grow()
		d := c.Prepare(date, lines, n, sc.Street, sc.Hub)
		varOf := func(line int32) int32 {
			if t := d.Lines[line].Trip; t >= 0 {
				return vars[t]
			}
			return -1
		}
		ms.Add(c, d, varOf, sc, true)
		if *control != "random" {
			a, b, u, e := ms.CheckTrips(c, d, varOf, sc, x, int16(len(ms.Days)-1))
			checked, differ, unknown = checked+a, differ+b, unknown+u
			if example == "" {
				example = e
			}
		}
	}))
	fmt.Printf("test connections %d (%d with actual times)\n\n", len(ms.Conns), countKnown(ms))
	x0 := make([]int8, len(tv.Keys))

	if *control == "random" {
		var tu, te []float64
		wt, ws := kindWeights(c, mt, riders, len(ests)), kindWeights(c, ms, riders, len(ests))
		for i := 0; i < *draws; i++ {
			var r []int8
			if vl != nil {
				r = make([]int8, len(tv.Keys))
				px := vl.Random(rng, 3)
				for v := range r {
					if pidx[v] >= 0 {
						r[v] = int8(px[pidx[v]])
					}
				}
			} else {
				r = mt.RandomMoves(rng)
			}
			riderLines(fmt.Sprintf("DRAW%d-TUNE", i), mt, x0, r, wt, ests)
			riderLines(fmt.Sprintf("DRAW%d-TEST", i), ms, x0, r, ws, ests)
			tu = append(tu, change(mt.Sum(x0), mt.Sum(r)))
			te = append(te, change(ms.Sum(x0), ms.Sum(r)))
		}
		sort.Float64s(tu)
		sort.Float64s(te)
		fmt.Printf("RANDOM ALLOWED MOVES x%d, actual wait change per connection reached (min): tune best %+.4f median %+.4f worst %+.4f; test best %+.4f median %+.4f worst %+.4f\n",
			*draws, tu[0], tu[len(tu)/2], tu[len(tu)-1], te[0], te[len(te)/2], te[len(te)-1])
		return
	}
	fmt.Printf("CHECK on the test days: %d connections rescored by the calculator on departures shifted trip by trip, %d differ from the model (%d no longer measured after the moves, left out)", checked, differ, unknown)
	if example != "" {
		fmt.Printf("; first: %s", example)
	}
	fmt.Println()
	moved, hist := 0, map[int8]int{}
	for _, v := range x {
		if v != 0 {
			moved++
			hist[v]++
		}
	}
	fmt.Printf("MOVES: %d of %d trips; by minutes:", moved, len(x))
	for v := int8(-*move); v <= int8(*move); v++ {
		if v != 0 {
			fmt.Printf(" %+d:%d", v, hist[v])
		}
	}
	fmt.Println()
	fmt.Println()
	summary("TUNE DAYS", mt, x0, x)
	summary("TEST DAYS (not seen by the search)", ms, x0, x)
	if riders != nil {
		wt, ws := kindWeights(c, mt, riders, len(ests)), kindWeights(c, ms, riders, len(ests))
		riderLines("TUNE", mt, x0, x, wt, ests)
		riderLines("TEST", ms, x0, x, ws, ests)
		if *byKind != "" {
			writeKinds(*byKind, c, []kindSet{{"tune", mt, wt}, {"test", ms, ws}}, x0, x)
		}
	}
	if *byHub != "" {
		writeHubs(*byHub, c, ms, x0, x)
	}
	if *byHubTune != "" {
		writeHubs(*byHubTune, c, mt, x0, x)
	}
	if *out != "" {
		f, err := os.Create(*out)
		check(err)
		for v, k := range tv.Keys {
			if x[v] != 0 {
				fmt.Fprintf(f, "%s\t%d\n", k, x[v])
			}
		}
		check(f.Close())
	}
}

func countKnown(m *wait.TripModel) (n int) {
	for i := range m.Conns {
		if !m.Conns[i].SchedOnly {
			n++
		}
	}
	return
}

func tot(ds []wait.TripDay) (t wait.TripDay) {
	for _, d := range ds {
		t.N, t.Reached, t.Stranded, t.Missed, t.MissKnown = t.N+d.N, t.Reached+d.Reached, t.Stranded+d.Stranded, t.Missed+d.Missed, t.MissKnown+d.MissKnown
		t.SumWait, t.SchedN, t.SchedSum, t.NoNext = t.SumWait+d.SumWait, t.SchedN+d.SchedN, t.SchedSum+d.SchedSum, t.NoNext+d.NoNext
	}
	return
}

func avg(sum, n int64) float64 {
	if n == 0 {
		return 0
	}
	return float64(sum) / float64(n) / 60
}

// change in minutes per connection reached, over all days.
func change(a, b []wait.TripDay) float64 {
	x, y := tot(a), tot(b)
	return avg(y.SumWait, y.Reached) - avg(x.SumWait, x.Reached)
}

func summary(name string, m *wait.TripModel, x0, x []int8) {
	a, b := m.Sum(x0), m.Sum(x)
	ta, tb := tot(a), tot(b)
	fmt.Printf("%s %s\n", name, strings.Join(m.Days, ","))
	fmt.Printf("  actual wait, connections with actual times (%d; %d scheduled kept): %.4f -> %.4f min (%+.4f) over riders reached (%d -> %d)\n",
		ta.N, ta.SchedN, avg(ta.SumWait, ta.Reached), avg(tb.SumWait, tb.Reached), avg(tb.SumWait, tb.Reached)-avg(ta.SumWait, ta.Reached), ta.Reached, tb.Reached)
	fmt.Printf("  missed the promised vehicle (stranded included): %.3f%% -> %.3f%%; stranded %d -> %d\n",
		100*float64(ta.Missed)/float64(max(1, ta.MissKnown)), 100*float64(tb.Missed)/float64(max(1, tb.MissKnown)), ta.Stranded, tb.Stranded)
	fmt.Printf("  scheduled wait, every eligible connection kept (%d): %.4f -> %.4f min (%+.3f%%); no later departure that day %d -> %d\n",
		ta.SchedN, avg(ta.SchedSum, ta.SchedN-ta.NoNext), avg(tb.SchedSum, tb.SchedN-tb.NoNext),
		100*(avg(tb.SchedSum, tb.SchedN-tb.NoNext)/avg(ta.SchedSum, ta.SchedN-ta.NoNext)-1), ta.NoNext, tb.NoNext)
	var per []float64
	better := 0
	fmt.Printf("  by day (actual change, min per connection reached):")
	for i := range a {
		d := avg(b[i].SumWait, b[i].Reached) - avg(a[i].SumWait, a[i].Reached)
		per = append(per, d)
		if d < 0 {
			better++
		}
		fmt.Printf(" %s %+.4f;", m.Days[i][5:], d)
	}
	fmt.Println()
	sort.Float64s(per)
	fmt.Printf("  days better %d of %d; spread min %+.4f median %+.4f max %+.4f\n", better, len(per), per[0], per[len(per)/2], per[len(per)-1])
	fmt.Printf("  SUMMARY\t%s\tn %d\tactual %.4f\t%.4f\t%+.4f\tmissed %.3f\t%.3f\tstranded %d\t%d\tdays better %d/%d\tmin %+.4f\tmed %+.4f\tmax %+.4f\n\n",
		strings.Fields(name)[0], ta.N, avg(ta.SumWait, ta.Reached), avg(tb.SumWait, tb.Reached), avg(tb.SumWait, tb.Reached)-avg(ta.SumWait, ta.Reached),
		100*float64(ta.Missed)/float64(max(1, ta.MissKnown)), 100*float64(tb.Missed)/float64(max(1, tb.MissKnown)), ta.Stranded, tb.Stranded, better, len(per), per[0], per[len(per)/2], per[len(per)-1])
}

// shuffleDelays swaps, at random, the delays of whole trips between trips of the same route and
// direction on one day: each trip takes another's delay at each stop position (missing where the
// other has no time there). The control keeps each route's delays and destroys which trip had them.
func shuffleDelays(lines []wait.Line, rng *rand.Rand) {
	type key struct {
		route int32
		dir   int8
	}
	byTrip := map[int32][]int{}
	for i, l := range lines {
		if l.Trip >= 0 {
			byTrip[l.Trip] = append(byTrip[l.Trip], i)
		}
	}
	groups := map[key][]int32{}
	for t, ls := range byTrip {
		l := lines[ls[0]]
		groups[key{l.Route, l.Dir}] = append(groups[key{l.Route, l.Dir}], t)
	}
	type delay struct {
		q      int8
		da, dd int32
		ok     bool
	}
	keys := make([]key, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].route < keys[j].route || keys[i].route == keys[j].route && keys[i].dir < keys[j].dir
	})
	for _, k := range keys {
		ts := groups[k]
		sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
		prof := make([]map[int32]delay, len(ts))
		for i, t := range ts {
			prof[i] = map[int32]delay{}
			for _, li := range byTrip[t] {
				l := lines[li]
				s, a := or(l.SA, l.SD), or(l.AA, l.AD)
				if l.Q != wait.Missing && s != wait.None && a != wait.None {
					prof[i][l.Pos] = delay{l.Q, or(l.AA, l.AD) - or(l.SA, l.SD), or(l.AD, l.AA) - or(l.SD, l.SA), true}
				}
			}
		}
		perm := rng.Perm(len(ts))
		for i, t := range ts {
			donor := prof[perm[i]]
			for _, li := range byTrip[t] {
				l := &lines[li]
				if dl, ok := donor[l.Pos]; ok {
					l.Q, l.AA, l.AD = dl.q, or(l.SA, l.SD)+dl.da, or(l.SD, l.SA)+dl.dd
				} else {
					l.Q, l.AA, l.AD = wait.Missing, wait.None, wait.None
				}
			}
		}
	}
}

// readMoves reads lines of trip key (or route) and minutes; a route line is keyed "route:" + route.
// A first line whose minutes do not parse is a header.
func readMoves(path string) map[string]int8 {
	b, err := os.ReadFile(path)
	check(err)
	out := map[string]int8{}
	for i, ln := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.Split(ln, "\t")
		var v int
		if _, err := fmt.Sscan(f[len(f)-1], &v); err != nil || len(f) != 2 {
			if i == 0 {
				continue
			}
			check(fmt.Errorf("%s line %d: %q", path, i+1, ln))
		}
		k := f[0]
		if !strings.Contains(k, "|") {
			k = "route:" + k
		}
		out[k] = int8(v)
	}
	return out
}

// The zero-mean control: each line's delay minus the mean delay of its group over the tune days.
// Group: route, direction, period of the trip's scheduled start (wait.Period), and with byStop the stop.
type dkey struct {
	route, stop int32
	dir, period int8
}

type dsum struct {
	a, d   float64 // sums of arrival and departure delays, s
	na, nd int64
}

func delayKeys(lines []wait.Line, ntrips int, byStop bool) []dkey {
	start := make([]int32, ntrips)
	pos := make([]int32, ntrips)
	for i := range pos {
		pos[i] = 1 << 30
	}
	for _, l := range lines {
		if l.Trip >= 0 && l.Pos < pos[l.Trip] {
			pos[l.Trip], start[l.Trip] = l.Pos, or(l.SD, l.SA)
		}
	}
	keys := make([]dkey, len(lines))
	for i, l := range lines {
		if l.Trip < 0 {
			keys[i].route = -1
			continue
		}
		k := dkey{route: l.Route, stop: -1, dir: l.Dir, period: int8(wait.Period(start[l.Trip]))}
		if byStop {
			k.stop = l.Stop
		}
		keys[i] = k
	}
	return keys
}

func addDelays(sums map[dkey]*dsum, lines []wait.Line, ntrips int, byStop bool) {
	for i, k := range delayKeys(lines, ntrips, byStop) {
		l := lines[i]
		if k.route < 0 || !wait.Observed(l.Q) {
			continue
		}
		s := sums[k]
		if s == nil {
			s = &dsum{}
			sums[k] = s
		}
		if sa := or(l.SA, l.SD); l.AA != wait.None && sa != wait.None {
			s.a += float64(l.AA - sa)
			s.na++
		}
		if sd := or(l.SD, l.SA); l.AD != wait.None && sd != wait.None {
			s.d += float64(l.AD - sd)
			s.nd++
		}
	}
}

func zeroMean(sums map[dkey]*dsum, lines []wait.Line, ntrips int, byStop bool) {
	for i, k := range delayKeys(lines, ntrips, byStop) {
		l := &lines[i]
		s := sums[k]
		if k.route < 0 || s == nil || !wait.Observed(l.Q) {
			continue
		}
		if l.AA != wait.None && s.na > 0 {
			l.AA -= int32(math.Round(s.a / float64(s.na)))
		}
		if l.AD != wait.None && s.nd > 0 {
			l.AD -= int32(math.Round(s.d / float64(s.nd)))
		}
	}
}

// meanSummary describes the means removed, weighted by lines.
func meanSummary(sums map[dkey]*dsum) string {
	var ms []float64
	var n, abs float64
	for _, s := range sums {
		if s.nd > 0 {
			m := s.d / float64(s.nd)
			ms = append(ms, m)
			n += float64(s.nd)
			abs += math.Abs(m) * float64(s.nd)
		}
	}
	sort.Float64s(ms)
	if len(ms) == 0 {
		return "no groups"
	}
	return fmt.Sprintf("%d groups; departure-delay mean removed: median group %+.0f s, p10 %+.0f, p90 %+.0f, mean absolute over lines %.0f s",
		len(ms), ms[len(ms)/2], ms[len(ms)/10], ms[len(ms)*9/10], abs/n)
}

// writeHubs writes, per hub and test day, the totals of the hub connections before and after.
func writeHubs(path string, c *wait.Calc, m *wait.TripModel, x0, x []int8) {
	g := c.HubGroups()
	group := func(t *wait.TConn) int32 {
		if int(t.Stop) < len(g) {
			return g[t.Stop]
		}
		return -1
	}
	writeHubRows(path, c, m.Days, m.SumBy(x0, group), m.SumBy(x, group))
}

// writeHubRows writes per hub and day the totals before (a) and after (b).
func writeHubRows(path string, c *wait.Calc, days []string, a, b map[int32][]wait.TripDay) {
	g := c.HubGroups()
	stops := map[int32]int{}
	for _, h := range g {
		if h >= 0 {
			stops[h]++
		}
	}
	hubs := make([]int32, 0, len(a))
	for h := range a {
		hubs = append(hubs, h)
	}
	sort.Slice(hubs, func(i, j int) bool { return hubs[i] < hubs[j] })
	f, err := os.Create(path)
	check(err)
	w := bufio.NewWriter(f)
	fmt.Fprintln(w, "hub\tname\tstops\tdate\tsched_n\tn\treached0\twait0\tmissed0\tmissknown0\tstranded0\treached1\twait1\tmissed1\tmissknown1\tstranded1")
	for _, h := range hubs {
		for i, d := range days {
			p, q := a[h][i], b[h][i]
			fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", c.StopNs.Name(h), c.StopName(h), stops[h], d,
				p.SchedN, p.N, p.Reached, p.SumWait, p.Missed, p.MissKnown, p.Stranded, q.Reached, q.SumWait, q.Missed, q.MissKnown, q.Stranded)
		}
	}
	check(w.Flush())
	check(f.Close())
}

// offsets gives the vehicle-limit problem's offsets for route variables x.
func offsets(vl *wait.Problem, pidx []int32, x []int8) []int {
	px := make([]int, len(vl.Names))
	for v, i := range pidx {
		if i >= 0 {
			px[i] = int(x[v])
		}
	}
	return px
}

// hubGuard turns the search into the guarded hub search: hub connections are grouped by hub
// (hubs under floor connections with actual times a tune day together), and no group may lose
// more than guard minutes a connection. With shuffle, hub stops swap labels at random first.
func hubGuard(c *wait.Calc, m *wait.TripModel, floor, guard float64, shuffle bool, rng *rand.Rand) {
	g := append([]int32(nil), c.HubGroups()...)
	if shuffle {
		var at []int
		var lab []int32
		for i, h := range g {
			if h >= 0 {
				at, lab = append(at, i), append(lab, h)
			}
		}
		rng.Shuffle(len(lab), func(i, j int) { lab[i], lab[j] = lab[j], lab[i] })
		for k, i := range at {
			g[i] = lab[k]
		}
	}
	count := map[int32]int64{}
	of := func(t *wait.TConn) int32 {
		if int(t.Stop) < len(g) {
			return g[t.Stop]
		}
		return -1
	}
	for i := range m.Conns {
		if h := of(&m.Conns[i]); h >= 0 && !m.Conns[i].SchedOnly {
			count[h]++
		}
	}
	dense := map[int32]int32{}
	small := int32(-1)
	nd := float64(len(m.Days))
	group := make([]int32, len(m.Conns))
	for i := range m.Conns {
		h := of(&m.Conns[i])
		switch {
		case h < 0:
			group[i] = -1
			continue
		case float64(count[h])/nd < floor:
			if small < 0 {
				small = int32(len(dense))
				dense[-2] = small
			}
			group[i] = small
			continue
		}
		k, ok := dense[h]
		if !ok {
			k = int32(len(dense))
			dense[h] = k
		}
		group[i] = k
	}
	m.SetGroups(group, len(dense), int64(math.Round(guard*60)))
	fmt.Printf("HUB GUARD: no hub may end more than %.2f min a connection with actual times worse on the tune days (stranded = 180 min); %d hubs of %.0f+ such connections a tune day guarded one by one, the rest as one group; objective as above over every connection in scope%s\n",
		guard, len(dense)-map[bool]int{true: 1, false: 0}[small >= 0], floor, map[bool]string{true: "; CONTROL: hub labels shuffled between hub stops for the search", false: ""}[shuffle])
}

func kindName(c *wait.Calc, k wait.Kind) string {
	return fmt.Sprintf("%s\t%s\t%d\t%s\t%d\t%d", c.StopNs.Name(k.Stop), c.Routes.Name(k.From), k.FromDir, c.Routes.Name(k.To), k.ToDir, k.Period)
}

// kindWeights gives, per estimate, the riders of each of a model's kinds of connection (0: none).
func kindWeights(c *wait.Calc, m *wait.TripModel, riders map[string][]float64, n int) [][]float32 {
	out := make([][]float32, n)
	for e := range out {
		out[e] = make([]float32, len(m.Kinds))
	}
	for i, k := range m.Kinds {
		for e, v := range riders[kindName(c, k)] {
			out[e][i] = float32(v)
		}
	}
	return out
}

// riderLines prints one RIDERS line per estimate: days, then riders on connections with actual
// times, their average wait, share missed and riders stranded, before and after.
func riderLines(set string, m *wait.TripModel, x0, x []int8, ws [][]float32, ests []string) {
	a, b := m.SumRiders(x0, ws), m.SumRiders(x, ws)
	for e, p := range a {
		q := b[e]
		w0, w1 := p.Wait/p.Reached/60, q.Wait/q.Reached/60
		fmt.Printf("RIDERS\t%s\t%s\tdays %d\tn %.0f\twait %.4f\t%.4f\t%+.4f\tmissed %.3f\t%.3f\tstranded %.1f\t%.1f\n", set, ests[e], len(m.Days), p.N,
			w0, w1, w1-w0, 100*p.Missed/p.MissKnown, 100*q.Missed/q.MissKnown, p.Stranded, q.Stranded)
	}
}

type kindSet struct {
	name string
	m    *wait.TripModel
	ws   [][]float32
}

// writeKinds writes the totals of every kind of connection with an estimated rider, per day.
// place is the hub the stop belongs to, or the stop.
func writeKinds(path string, c *wait.Calc, sets []kindSet, x0, x []int8) {
	f, err := os.Create(path)
	check(err)
	z, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	w := bufio.NewWriter(z)
	fmt.Fprintln(w, "set\tdate\tplace\tstop\tfrom_route\tfrom_direction\tto_route\tto_direction\tperiod\tn\treached0\twait0\tmissed0\tmissknown0\tstranded0\treached1\twait1\tmissed1\tmissknown1\tstranded1")
	g := c.HubGroups()
	for _, s := range sets {
		of := func(t *wait.TConn) int32 {
			for _, e := range s.ws {
				if e[t.Kind] != 0 {
					return t.Kind
				}
			}
			return -1
		}
		a, b := s.m.SumBy(x0, of), s.m.SumBy(x, of)
		for i, k := range s.m.Kinds {
			if a[int32(i)] == nil {
				continue
			}
			place := k.Stop
			if int(k.Stop) < len(g) && g[k.Stop] >= 0 {
				place = g[k.Stop]
			}
			name := kindName(c, k)
			for d, p := range a[int32(i)] {
				if p.N == 0 {
					continue
				}
				q := b[int32(i)][d]
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", s.name, s.m.Days[d], c.StopNs.Name(place), name, p.N,
					p.Reached, p.SumWait, p.Missed, p.MissKnown, p.Stranded, q.Reached, q.SumWait, q.Missed, q.MissKnown, q.Stranded)
			}
		}
	}
	check(w.Flush())
	check(z.Close())
	check(f.Close())
}

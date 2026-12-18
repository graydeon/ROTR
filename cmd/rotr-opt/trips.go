package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strings"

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
	control := fs.String("control", "", "random: score random allowed moves instead of searching; shuffle: search on tune days whose delays are swapped between trips of a route and direction")
	draws := fs.Int("draws", 20, "with -control random: draws")
	seed := fs.Int64("seed", 1, "random seed")
	out := fs.String("moves", "", "write the moves here (trip key, minutes)")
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
		m := &wait.TripModel{MaxMove: int32(*move), MaxHead: int32(*head), Limit: 3600, Majority: *majority}
		switch *objective {
		case "plain":
		case "buffer":
			m.Buffer, m.Penalty = int32(*buffer*60)-s.Slack, int32(*penalty*60)
		default:
			check(fmt.Errorf("-objective: plain or buffer"))
		}
		return m
	}
	rng := rand.New(rand.NewSource(*seed))
	tv := &wait.TripVars{Index: map[string]int32{}}
	stopNames := c.StopNs
	day := func(m *wait.TripModel, create, shuffle bool) func(string, []wait.Line, int) {
		return func(date string, lines []wait.Line, n int) {
			for _, l := range lines {
				c.Kinds[l.Q]++
			}
			if shuffle {
				shuffleDelays(lines, rng)
			}
			keys := c.TripKeys(lines, n, stopNames)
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
	want := func(ds []string) map[string]bool {
		w := map[string]bool{}
		for _, d := range ds {
			w[d] = true
		}
		return w
	}
	mt := newModel()
	check(wait.Days(c, fs.Args(), want(tuneDays), day(mt, true, *control == "shuffle")))
	if len(mt.Days) != len(tuneDays) {
		check(fmt.Errorf("tune days found: %d of %d", len(mt.Days), len(tuneDays)))
	}
	tv.Link()
	mt.V = tv
	x0 := make([]int8, len(tv.Keys))
	x := make([]int8, len(tv.Keys))

	fmt.Printf("SINGLE-TRIP CEILING (NOT A VALID TIMETABLE: no vehicle limits). Each bus trip moves as a whole by whole minutes within +-%d; neighbouring trips of a route and direction keep their gap within %d min; a move must lower the objective in total and on at least %.0f%% of tune days, strand no more riders and lose no last connection of the day\n",
		*move, *head, 100**majority)
	fmt.Printf("SCOPE: %s transfers%s; ready = arrival + walk + %d s\n", *tiers, map[bool]string{true: ", onto routes every 15 min or less often only", false: ""}[*rare], s.Slack)
	if mt.Buffer > 0 {
		fmt.Printf("OBJECTIVE: actual wait on the tune days, no reward below %d s (%d min beyond the walk), + %d min per missed connection; stranded = 180 min\n", mt.Buffer, *buffer, *penalty)
	} else {
		fmt.Printf("OBJECTIVE: average actual wait on the tune days; stranded = 180 min\n")
	}
	fmt.Printf("%s; \"actual\" below means %s\n", c.Sources(), c.Observed())
	if *control == "shuffle" {
		fmt.Printf("CONTROL: tune-day delays swapped at random between trips of the same route and direction, each day\n")
	}
	fmt.Printf("trips that may move: %d (bus trips seen on the tune days); tune connections %d (%d with actual times)\n", len(tv.Keys), len(mt.Conns), countKnown(mt))

	mt.Index(x)
	if *control != "random" {
		order := make([]int32, len(tv.Keys))
		for i := range order {
			order[i] = int32(i)
		}
		n := mt.Descent(x, *sweeps, order)
		fmt.Printf("search: %d moves accepted\n", n)
	}

	ms := newModel()
	ms.V = tv
	var checked, differ, unknown int64
	var example string
	check(wait.Days(c, fs.Args(), want(testDays), func(date string, lines []wait.Line, n int) {
		keys := c.TripKeys(lines, n, stopNames)
		vars := make([]int32, n)
		for i, k := range keys {
			vars[i] = tv.Var(c, k, false)
		}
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

	if *control == "random" {
		var tu, te []float64
		for i := 0; i < *draws; i++ {
			r := mt.RandomMoves(rng)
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

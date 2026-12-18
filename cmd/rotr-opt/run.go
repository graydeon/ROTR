package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/graydeon/rotr/internal/wait"
)

// run chooses offsets on the tune days and reports them on the tune and test days.
func run(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	var feeds list
	fs.Var(&feeds, "gtfs", "timetable for stops and transfers (repeat for each in force)")
	blockFeed := fs.String("blocks", "", "timetable in force on the first tune day, for vehicle blocks; also the feed retimed")
	tune := fs.String("tune", "", "comma-separated service dates (YYYY-MM-DD) to choose offsets on")
	test := fs.String("test", "", "comma-separated service dates to score on only")
	lay := fs.Int("layover", 3, "minimum layover, minutes")
	station := fs.Bool("station", false, "a handoff between two stops of one station counts as staying at one stop")
	street := fs.Bool("street", false, "score street transfers too (stops within the calculator's street radius), not only station ones")
	hub := fs.Bool("hub", false, "score hub transfers too (timetables marking no stations; see rotr-wait)")
	M := fs.Int("max-offset", 15, "largest offset, minutes")
	limit := fs.Int("limit", 60, "waits are capped at this many minutes, also when nothing leaves later that day")
	draws := fs.Int("draws", 200, "random feasible offset sets to draw")
	restarts := fs.Int("restarts", 20, "descents from random feasible starts, beside the one from zero")
	seed := fs.Int64("seed", 1, "random seed")
	outOff := fs.String("offsets", "", "write the offsets here")
	outZip := fs.String("retime", "", "write the retimed timetable zip here")
	export := fs.String("export", "", "write the problem here for an outside solver")
	free := fs.Bool("no-vehicles", false, "reference only: ignore vehicle blocks entirely (not a feasible timetable)")
	objective := fs.String("objective", "sched", "ceiling experiment: sched (scheduled waits, one day) or actual (actual waits on the tune days, recorded delays kept)")
	penalty := fs.Int("miss-penalty", 0, "with -objective actual: minutes added for each missed connection")
	chk := fs.Bool("check", false, "with -objective actual: rescore the offsets found line by line and compare with the tables")
	weights := fs.String("weights", "", "ceiling experiment: weight connections by this proxy ridership table (station route dir period ons offs)")
	load := fs.String("load", "", "skip the search and report these offsets (a file written by -offsets)")
	periods := fs.Bool("periods", false, "ceiling experiment: an offset per route and weekday period (before 9:00, 9:00-13:30, 13:30-16:00, 16:00-18:30, after), no vehicle limits")
	jump := fs.Int("jump", -1, "with -periods: neighbouring periods of a route differ by at most this many minutes (-1: no cap)")
	sub := fs.String("sub", "", "comma-separated routes: solve only these, every other route held at zero (with -export, for the exact benchmark)")
	fs.BoolVar(&wait.UsePositions, "positions", false, "count positioned lines (from vehicle positions) as observed; reports then say MIXED")
	fs.Parse(args)
	if len(feeds) == 0 || *blockFeed == "" || *tune == "" || fs.NArg() == 0 {
		fs.Usage()
		os.Exit(2)
	}
	s := wait.Default
	lim := int32(*limit * 60)
	tt, err := wait.ReadTimetables(feeds)
	check(err)
	c := wait.NewCalc(tt, s)
	tuneDays, testDays := strings.Split(*tune, ","), []string{}
	if *test != "" {
		testDays = strings.Split(*test, ",")
	}
	want := map[string]bool{}
	for _, d := range append(append([]string{}, tuneDays...), testDays...) {
		want[d] = true
	}
	days := map[string]*wait.DayData{}
	check(wait.Days(c, fs.Args(), want, func(date string, lines []wait.Line, n int) {
		for _, l := range lines {
			c.Kinds[l.Q]++
		}
		days[date] = c.Prepare(date, lines, n, *street, *hub)
	}))
	for d := range want {
		if days[d] == nil {
			check(fmt.Errorf("no lines for %s", d))
		}
	}
	if *weights != "" {
		r, err := wait.ReadRidership(*weights)
		check(err)
		for _, date := range append(append([]string{}, tuneDays...), testDays...) {
			n, riders := c.Weigh(days[date], r, lim)
			if date == tuneDays[0] {
				fmt.Printf("WEIGHTS (PROXY, a rough stand-in for transfer counts): %s; %d connections weighted on %s, carrying %.0f riders\n", *weights, n, date, riders)
			}
		}
	}
	b, err := wait.ReadBlocks(*blockFeed, strings.ReplaceAll(tuneDays[0], "-", ""))
	check(err)
	b.Station = *station
	if *free {
		b.Handoffs = nil
	}
	minLay := int32(*lay * 60)
	p := wait.NewProblem(days[tuneDays[0]], c.Routes, b, minLay, *M, lim)
	if *periods {
		if !*free {
			check(fmt.Errorf("-periods needs -no-vehicles: it is a ceiling experiment"))
		}
		p = wait.NewPeriodProblem(days[tuneDays[0]], c.Routes, b, *M, lim, *jump)
		fmt.Printf("PERIODS: an offset per route and weekday period by trip start (SDP Dec 2025 Table 1, merged: before 9:00, 9:00-13:30, 13:30-16:00, 16:00-18:30, after 18:30); jump between neighbouring periods capped at %d min (-1: none)\n", *jump)
	}
	rule := "the stop id must match"
	if *station {
		rule = "a stop of the same station counts"
	}
	if *free {
		rule = "NO VEHICLE LIMITS: reference only, not a feasible timetable"
	}
	fmt.Printf("SETTINGS: minimum layover %d min; a vehicle driving to another stop keeps its whole gap (%s); offsets whole minutes within +-%d; bus routes only, subway fixed; %s; waits capped at %d min (also when nothing leaves later); walk = min_walk_time + %d s, else min_transfer_time, else distance; %s\n",
		*lay, rule, *M, tiers(*street, *hub, s.Radius), *limit, s.Slack, map[bool]string{true: "every connection weighted the same", false: "connections WEIGHTED by proxy ridership (unweighted results reported beside)"}[*weights == ""])
	fmt.Printf("%s; \"measured\" below means %s\n", c.Sources(), c.Observed())
	if *objective == "actual" {
		var td []*wait.DayData
		for _, d := range tuneDays {
			td = append(td, days[d])
		}
		total := p.Conns
		kept, k0 := p.ActualTables(td, c.Routes, s.Lookback, int32(*penalty*60))
		fmt.Printf("OBJECTIVE: ACTUAL wait on the %d tune days (each trip's recorded delay kept, waits not capped, stranded counted at 180 min) + %d min per missed connection; measured connections only, and only those measured at every offset difference: %d kept of %d measured at no shift, of %d eligible (%.1f%%)\n",
			len(td), *penalty, kept, k0, total*int64(len(td)), 100*float64(kept)/float64(total*int64(len(td))))
	} else if *objective != "sched" {
		check(fmt.Errorf("-objective: sched or actual"))
	}
	fmt.Printf("problem from %s: %d routes movable, %d connections (%d between routes that do not move), %d route pairs\n\n", tuneDays[0], len(p.Names), p.Conns, p.Conns-sumN(p), len(p.Pairs))

	zero := make([]int, len(p.Names))
	if *sub != "" {
		keep := map[int32]bool{}
		for _, r := range strings.Split(*sub, ",") {
			i := sort.SearchStrings(p.Names, r)
			if i == len(p.Names) || p.Names[i] != r {
				check(fmt.Errorf("route %s not movable", r))
			}
			keep[int32(i)] = true
		}
		p = p.Restrict(keep)
		fmt.Printf("SUB-NETWORK: %d routes free, every other route held at zero\n", len(keep))
	}
	if *export != "" {
		f, err := os.Create(*export)
		check(err)
		p.Export(f)
		check(f.Close())
	}

	if *load != "" {
		x := loadOffsets(p, *load)
		fmt.Printf("LOADED offsets from %s (no search); objective %+.3f%% against no change\n\n", *load, 100*float64(p.Score(x)-p.Score(zero))/float64(p.Score(zero)))
		finish(c, p, b, days, tuneDays, testDays, x, minLay, lim, s.Lookback, "", "", *blockFeed)
		return
	}
	// search
	base := p.Score(zero)
	x := append([]int(nil), zero...)
	p.Descent(x, false)
	best := p.Score(x)
	rng := rand.New(rand.NewSource(*seed))
	var starts []int64
	for i := 0; i < *restarts; i++ {
		y := p.Random(rng, 5)
		p.Descent(y, false)
		v := p.Score(y)
		starts = append(starts, v)
		if v < best {
			best, x = v, y
		}
	}
	g := append([]int(nil), zero...)
	p.Greedy(g)
	var rnd []int64
	for i := 0; i < *draws; i++ {
		rnd = append(rnd, p.Score(p.Random(rng, 5)))
	}
	if !p.Feasible(x) || !p.Feasible(g) {
		check(fmt.Errorf("search left the feasible set"))
	}
	n := p.Conns
	pc := func(v int64) string {
		return fmt.Sprintf("%.4f min/connection, %+.3f%%", float64(v)/float64(n)/60, 100*float64(v-base)/float64(base))
	}
	fmt.Printf("SCHEDULED, one day, every connection (%d), capped average:\n", n)
	fmt.Printf("  no change            %s\n", pc(base))
	sort.Slice(rnd, func(i, j int) bool { return rnd[i] < rnd[j] })
	if len(rnd) > 0 {
		fmt.Printf("  random feasible x%d  best %s; median %s; worst %s\n", len(rnd), pc(rnd[0]), pc(rnd[len(rnd)/2]), pc(rnd[len(rnd)-1]))
	}
	fmt.Printf("  greedy, one route alone at a time  %s\n", pc(p.Score(g)))
	sort.Slice(starts, func(i, j int) bool { return starts[i] < starts[j] })
	fmt.Printf("  descent with linked moves  %s (from zero and %d random starts", pc(best), len(starts))
	if len(starts) > 0 {
		fmt.Printf("; random starts ended between %s and %s", pc(starts[0]), pc(starts[len(starts)-1]))
	}
	fmt.Println(")")
	fmt.Println()

	if *objective == "actual" && *chk {
		var td []*wait.DayData
		for _, d := range tuneDays {
			td = append(td, days[d])
		}
		obj, act, re, unk := p.CheckActual(td, c.Routes, s.Lookback, int32(*penalty*60), x)
		fmt.Printf("CHECK: tables say %d s (without fixed %d), rescored %d s (%+.3f%% apart; %d kept connections no longer measured after the shift); kept set actual over reached %.4f -> %.4f (%d -> %d reached)\n",
			best-p.Fixed, p.Fixed, obj, 100*float64(obj-(best-p.Fixed))/float64(best-p.Fixed), unk, float64(act[0])/float64(re[0])/60, float64(act[1])/float64(re[1])/60, re[0], re[1])
	}
	finish(c, p, b, days, tuneDays, testDays, x, minLay, lim, s.Lookback, *outOff, *outZip, *blockFeed)
}

// finish checks the offsets against the vehicles, reports them and writes them out.
func finish(c *wait.Calc, p *wait.Problem, b *wait.Blocks, days map[string]*wait.DayData, tuneDays, testDays []string, x []int, minLay, lim, lookback int32, outOff, outZip, blockFeed string) {
	moves(p, x, b, minLay)

	off := map[string]int32{}
	for i, v := range x {
		if v != 0 {
			off[p.Names[i]] = int32(v * 60)
		}
	}
	ok, h := b.Feasible(off, minLay)
	s0, a0 := b.Tightest(nil)
	s1, a1 := b.Tightest(off)
	fmt.Printf("VEHICLES: every handoff checked in seconds: feasible %t", ok)
	if h != nil {
		fmt.Printf(" (breaks at %s -> %s)", b.Trips[h.A].ID, b.Trips[h.B].ID)
	}
	fmt.Printf("; tightest layover at one stop %s before, %s after; tightest gap of any handoff %s before, %s after; handoffs to another stop whose gap shrank: %d\n",
		mmss(s0), mmss(s1), mmss(a0), mmss(a1), shrunk(b, off))
	u0, u1 := under(b, nil, minLay), under(b, off, minLay)
	fmt.Printf("  handoffs at one stop with less than the %d-min minimum layover: %d in the timetable as it stands, %d after (a shift may not shorten those)\n\n", minLay/60, u0, u1)
	if !ok {
		os.Exit(1)
	}

	if p.Periods {
		jumps(p, x)
	}
	report(c, days, tuneDays, testDays, func(d *wait.DayData, i int32) int32 {
		if v := p.VarOf(d, c.Routes, i); v >= 0 {
			return int32(x[v] * 60)
		}
		return 0
	}, lim, lookback)

	if outOff != "" {
		f, err := os.Create(outOff)
		check(err)
		fmt.Fprintln(f, "route\toffset_min")
		for i, v := range x {
			fmt.Fprintf(f, "%s\t%d\n", p.Names[i], v)
		}
		check(f.Close())
	}
	if outZip != "" && !p.Periods {
		only := map[string]bool{}
		for _, t := range b.Trips {
			only[t.ID] = true
		}
		moved, err := wait.Retime(blockFeed, outZip, off, only)
		check(err)
		fmt.Printf("retimed timetable: %s (%d stop times moved: trips running on %s only; other service days unchanged)\n", outZip, moved, b.Date)
		day, _ := time.Parse("20060102", b.Date)
		for i := 0; i < 7; i++ { // the week from the tuned day: every day type shares some trips' services
			date := day.AddDate(0, 0, i).Format("20060102")
			ob, err := wait.ReadBlocks(blockFeed, date)
			check(err)
			ob.Station = b.Station
			rb, err := wait.ReadBlocks(outZip, date)
			check(err)
			same, changed, broken, tight := ob.Compare(rb, minLay)
			fmt.Printf("  read back for %s: %d of %d handoffs pair the same trips, %d gaps changed, %d below the limit, %d overlapping; tightest changed layover at one stop %s\n",
				date, same, len(ob.Handoffs), changed, broken, rb.Overlaps, mmss(tight))
			if same != len(ob.Handoffs) || broken > 0 || rb.Overlaps > ob.Overlaps {
				check(fmt.Errorf("retimed timetable breaks a vehicle block on %s", date))
			}
		}
	}
}

// jumps prints how far each route's offset changes between neighbouring periods.
func jumps(p *wait.Problem, x []int) {
	hist := map[int]int{}
	n, big := 0, 0
	for i := 0; i+1 < len(x); i++ {
		if (i+1)%wait.NPeriods == 0 {
			continue
		}
		j := x[i+1] - x[i]
		if j < 0 {
			j = -j
		}
		hist[j]++
		n++
		if j > 2 {
			big++
		}
	}
	var ks []int
	for k := range hist {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	fmt.Printf("JUMPS between neighbouring periods (minutes the gap between two buses changes): %d boundaries, %d over 2 min; by size:", n, big)
	for _, k := range ks {
		fmt.Printf(" %d:%d", k, hist[k])
	}
	fmt.Println()
	fmt.Println()
}

func loadOffsets(p *wait.Problem, path string) []int {
	b, err := os.ReadFile(path)
	check(err)
	x := make([]int, len(p.Names))
	for _, ln := range strings.Split(strings.TrimSpace(string(b)), "\n")[1:] {
		var r string
		var v int
		_, err := fmt.Sscanf(strings.ReplaceAll(ln, "\t", " "), "%s %d", &r, &v)
		check(err)
		i := sort.SearchStrings(p.Names, r)
		if i == len(p.Names) || p.Names[i] != r {
			check(fmt.Errorf("%s: route %s not movable", path, r))
		}
		x[i] = v
	}
	return x
}

func sumN(p *wait.Problem) int64 {
	var n int64
	for _, pr := range p.Pairs {
		n += pr.N
	}
	return n
}

func mmss(s int32) string {
	if s == 1<<30 {
		return "-"
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func under(b *wait.Blocks, off map[string]int32, minLay int32) int {
	n := 0
	for _, h := range b.Handoffs {
		if (h.SameStop || b.Station && h.SameStn) && h.Gap+off[b.Trips[h.B].Route]-off[b.Trips[h.A].Route] < minLay {
			n++
		}
	}
	return n
}

func shrunk(b *wait.Blocks, off map[string]int32) int {
	n := 0
	for _, h := range b.Handoffs {
		if !h.SameStop && off[b.Trips[h.B].Route]-off[b.Trips[h.A].Route] < 0 {
			n++
		}
	}
	return n
}

// moves prints how many routes moved and by how much, and how many could not have moved alone.
func moves(p *wait.Problem, x []int, b *wait.Blocks, minLay int32) {
	hist := map[int]int{}
	moved, linked := 0, 0
	var list []string
	for i, v := range x {
		if v == 0 {
			continue
		}
		moved++
		a := v
		if a < 0 {
			a = -a
		}
		hist[a]++
		alone := map[string]int32{p.Names[i]: int32(v * 60)}
		tag := ""
		if ok, _ := b.Feasible(alone, minLay); !ok {
			linked++
			tag = "*"
		}
		list = append(list, fmt.Sprintf("%s %+d%s", p.Names[i], v, tag))
	}
	var ks []int
	for k := range hist {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	fmt.Printf("MOVES: %d of %d routes moved; %d only as part of a linked group (could not make that move alone)\n  by minutes moved:", moved, len(x), linked)
	for _, k := range ks {
		fmt.Printf(" %d:%d", k, hist[k])
	}
	fmt.Printf("\n  %s   (* linked)\n\n", strings.Join(list, ", "))
}

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func tiers(street, hub bool, radius float64) string {
	t := "station"
	if hub {
		t += fmt.Sprintf(" and HUB (within %d m)", wait.HubRadius)
	}
	if street {
		t += fmt.Sprintf(" and STREET (within %.0f m)", radius)
	}
	return t + " transfers"
}

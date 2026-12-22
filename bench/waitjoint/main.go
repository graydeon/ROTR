// How much of the timing part of the transfer wait can be had at once: offsets per route, direction
// and period of the day, no vehicle limits, no other rule. NOT A VALID TIMETABLE in any row.
// Chosen on the tune days, scored on the test days with the calculator.
//
//	go run ./bench/waitjoint -gtfs FEED... -tune DATES -test DATES -riders RIDERS.tsv [-weight riders_survey]
//	   [-actual] [-max 30] [-bus-only] [-whole-routes] [-all-day] [-half-headway] [-starts 16] [-from OFFSETS.tsv [-score]] [-offsets OUT.tsv] LOGS
package main

import (
	"bufio"
	"flag"
	"fmt"
	"hash/fnv"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/graydeon/rotr/internal/wait"
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// readRiders gives the first two estimates of a bench/connriders.py file per kind of connection.
func readRiders(path string, c *wait.Calc) (map[wait.Kind][2]float64, []string) {
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan()
	names := strings.Split(sc.Text(), "\t")[6:8]
	out := map[wait.Kind][2]float64{}
	n := func(s string) int { v, err := strconv.Atoi(s); check(err); return v }
	for sc.Scan() {
		x := strings.Split(sc.Text(), "\t")
		a, err := strconv.ParseFloat(x[6], 64)
		check(err)
		b, err := strconv.ParseFloat(x[7], 64)
		check(err)
		if a != 0 || b != 0 {
			out[wait.Kind{Stop: c.StopNs.ID([]byte(x[0])), From: c.Routes.ID([]byte(x[1])), FromDir: int8(n(x[2])),
				To: c.Routes.ID([]byte(x[3])), ToDir: int8(n(x[4])), Period: int8(n(x[5]))}] = [2]float64{a, b}
		}
	}
	check(sc.Err())
	return out, names
}

// sameTimetable is a day's scheduled lines as one number, whatever their order.
func sameTimetable(lines []wait.Line) (h uint64) {
	for _, l := range lines {
		if l.Trip >= 0 {
			f := fnv.New64a()
			fmt.Fprint(f, l.Route, l.Dir, l.Stop, l.Pos, l.SA, l.SD)
			h += f.Sum64()
		}
	}
	return
}

func main() {
	var feeds list
	flag.Var(&feeds, "gtfs", "timetable for stops and transfers (repeat for each in force)")
	tune := flag.String("tune", "", "comma-separated service dates to choose offsets on")
	test := flag.String("test", "", "comma-separated service dates to score on")
	ridersPath := flag.String("riders", "", "ESTIMATED riders per connection (bench/connriders.py)")
	weight := flag.String("weight", "riders_survey", "estimate the search counts by; both: the two added up")
	actual := flag.Bool("actual", false, "choose on the tune days' actual waits, not the timetable")
	maxOff := flag.Int("max", 30, "largest offset, minutes")
	busOnly := flag.Bool("bus-only", false, "rail stays where it is")
	whole := flag.Bool("whole-routes", false, "one offset for a whole route, both directions, all day")
	allDay := flag.Bool("all-day", false, "one offset for a route and direction, all day")
	half := flag.Bool("half-headway", false, "no offset over half the headway of what moves")
	starts := flag.Int("starts", 16, "searches: one from no offsets, the rest from random ones")
	from := flag.String("from", "", "start the first search from these offsets (a file -offsets wrote)")
	score := flag.Bool("score", false, "with -from: no search, score those offsets")
	out := flag.String("offsets", "", "write the offsets here")
	flag.Parse()
	tt, err := wait.ReadTimetables(feeds)
	check(err)
	c := wait.NewCalc(tt, wait.Default)
	riders, names := readRiders(*ridersPath, c)
	e := slices.Index(names, *weight)
	if e < 0 && *weight != "both" {
		check(fmt.Errorf("-weight: one of %v, or both", names))
	}
	set := func(s string) map[string]bool {
		w := map[string]bool{}
		for _, d := range strings.Split(s, ",") {
			w[d] = true
		}
		return w
	}
	t0 := time.Now()
	say := func(f string, a ...any) {
		fmt.Fprintf(os.Stderr, "%4.0f s  "+f+"\n", append([]any{time.Since(t0).Seconds()}, a...)...)
	}
	const long = 180 * 60
	j := &wait.Joint{Max: int32(*maxOff), Long: long, Whole: *whole, AllDay: *allDay, Half: *half}
	type day struct {
		date  string
		lines []wait.Line
		n     int
		times float64
	}
	seen := map[uint64]*day{}
	var distinct []*day
	days := 0
	by := func(e int) func(wait.Kind) float64 {
		if e < 0 {
			return func(k wait.Kind) float64 { return riders[k][0] + riders[k][1] }
		}
		return func(k wait.Kind) float64 { return riders[k][e] }
	}
	check(wait.Days(c, flag.Args(), set(*tune), func(date string, lines []wait.Line, n int) {
		days++
		if *actual {
			j.Add(c, c.Prepare(date, lines, n, true, true), by(e), 1, true)
			say("%s: %d connections", date, j.N())
			return
		}
		h := sameTimetable(lines)
		if d := seen[h]; d != nil {
			d.times++
			return
		}
		seen[h] = &day{date, lines, n, 1}
		distinct = append(distinct, seen[h])
	}))
	for _, d := range distinct {
		j.Add(c, c.Prepare(d.date, d.lines, d.n, true, true), by(e), d.times, false)
		say("%s x%.0f: %d connections", d.date, d.times, j.N())
		d.lines = nil
	}
	side := "the tune days' timetable"
	if *actual {
		side = "the tune days' actual waits (predicted times)"
	}
	fmt.Printf("NOT VALID TIMETABLES: no vehicle limits, no rules, every row. Offsets within +-%d min in whole minutes, chosen on %s (%d days), weighted by ESTIMATED riders (%s)%s\n",
		*maxOff, side, days, *weight, map[bool]string{true: "; rail fixed", false: ""}[*busOnly]+map[bool]string{true: "; ONE OFFSET PER WHOLE ROUTE", false: ""}[*whole]+map[bool]string{true: "; ONE OFFSET PER ROUTE AND DIRECTION, ALL DAY", false: ""}[*allDay]+map[bool]string{true: "; no offset over half the headway", false: ""}[*half])
	x0 := make([]int32, len(j.Groups))
	base := j.Total(x0)
	fmt.Printf("connections with riders %d, riders a day %.0f, groups %d; wait as it stands %.3f min (none later = 180 min)\n", j.N(), j.W/float64(days), len(j.Groups), base/j.W/60)
	row := func(name string, saved float64, n int) {
		fmt.Printf("STEP\t%s\t%d sets\tsaves %.3f min per rider\n", name, n, saved/j.W/60)
	}
	hub := c.HubGroups()
	type rd struct {
		r int32
		d int8
	}
	type pair struct {
		p0, p1 int32
		a, b   rd
		period int8
	}
	pairKey := func(place, dirs bool) func(wait.Kind, int32) (any, bool) {
		return func(k wait.Kind, to int32) (any, bool) {
			p := pair{a: rd{k.From, k.FromDir}, b: rd{k.To, k.ToDir}, period: k.Period}
			if !dirs {
				p.a.d, p.b.d = 0, 0
			}
			flip := p.b.r < p.a.r
			if flip {
				p.a, p.b = p.b, p.a
			}
			if place {
				if hub[k.Stop] >= 0 && hub[to] == hub[k.Stop] {
					p.p0, p.p1 = hub[k.Stop], -1
				} else {
					p.p0, p.p1 = min(k.Stop, to), max(k.Stop, to)
				}
			}
			return p, flip
		}
	}
	if !*busOnly {
		s, n := j.Apart(func(k wait.Kind, _ int32) (any, bool) { return k, false })
		row("0 every kind of connection alone (the timing part)", s, n)
		s, n = j.Apart(pairKey(true, true))
		row("1 both ways between two routes and directions at a place", s, n)
		s, n = j.Apart(pairKey(true, false))
		row("1b both ways between two routes at a place, all directions", s, n)
		s, n = j.Apart(pairKey(false, true))
		row("1c both ways between two routes and directions, every place they meet", s, n)
	} else {
		j.Fixed = make([]bool, len(j.Groups))
		for i, g := range j.Groups {
			j.Fixed[i] = tt.RouteType[c.Routes.Name(g.Route)] != "3"
		}
	}
	say("steps 0 and 1")
	s, n := j.Alone()
	row("2 one offset per route, direction and period, each alone, added up (each meeting counted from both sides)", s, n)
	say("step 2")
	x1 := make([]int32, len(j.Groups))
	if *from != "" {
		b, err := os.ReadFile(*from)
		check(err)
		for _, ln := range strings.Split(strings.TrimSpace(string(b)), "\n")[1:] {
			f := strings.Split(ln, "\t")
			var v [3]int
			for i := range v {
				v[i], err = strconv.Atoi(f[i+1])
				check(err)
			}
			x1[j.Group(wait.TripGroup{Route: c.Routes.ID([]byte(f[0])), Dir: int8(v[0]), Period: int8(v[1])})] = int32(v[2])
		}
	}
	if n := j.Allow(x1); n > 0 {
		fmt.Printf("  %d of the offsets loaded are not allowed here and were cut back\n", n)
	}
	xs, tot := [][]int32{x1}, []float64{j.Total(x1)}
	if !*score {
		xs, tot = j.Search(*starts, 1, x1)
	}
	saved := make([]float64, len(tot))
	for i, t := range tot {
		saved[i] = (base - t) / j.W / 60
	}
	row("3 everything together", saved[0]*j.W*60, len(j.Groups))
	slices.Sort(saved)
	fmt.Printf("  the %d searches end between %.3f and %.3f, median %.3f\n", len(saved), saved[0], saved[len(saved)-1], saved[len(saved)/2])
	say("step 3")
	x := xs[0]
	if *out != "" {
		f, err := os.Create(*out)
		check(err)
		fmt.Fprintln(f, "route\tdirection\tperiod\tminutes")
		for i, g := range j.Groups {
			fmt.Fprintf(f, "%s\t%d\t%d\t%d\n", c.Routes.Name(g.Route), g.Dir, g.Period, x[i])
		}
		check(f.Close())
	}
	off := map[wait.TripGroup]int32{}
	for i, g := range j.Groups {
		off[g] = x[i]
	}
	var all [2]wait.JointDay
	var better [2]int
	nt := 0
	check(wait.Days(c, flag.Args(), set(*test), func(date string, lines []wait.Line, n int) {
		r := wait.ScoreJoint(c, c.Prepare(date, lines, n, true, true), func(g wait.TripGroup) int32 { return off[j.Of(g)] }, []func(wait.Kind) float64{by(0), by(1)}, long)
		nt++
		for i := range all {
			if r[i].Wait[1]/r[i].Reached[1] < r[i].Wait[0]/r[i].Reached[0] {
				better[i]++
			}
			all[i].Add(r[i])
		}
	}))
	for i, a := range all {
		d := float64(nt)
		w := [2]float64{a.Wait[0] / a.Reached[0] / 60, a.Wait[1] / a.Reached[1] / 60}
		s := [2]float64{a.Sched[0] / a.SchedN / 60, a.Sched[1] / a.SchedN / 60}
		fmt.Printf("TEST\t%s\tactual wait %.3f -> %.3f (%+.3f)\tmissed %.2f%% -> %.2f%%\tstranded a day %.1f -> %.1f\tscheduled, every connection %.3f -> %.3f (%+.3f)\triders a day %.0f, left out as no longer known %.0f\tdays better %d of %d\n",
			names[i], w[0], w[1], w[1]-w[0], 100*a.Missed[0]/a.N[0], 100*a.Missed[1]/a.N[1], a.Stranded[0]/d, a.Stranded[1]/d, s[0], s[1], s[1]-s[0], a.N[0]/d, a.Left/d, better[i], nt)
		u := [2]float64{(a.Wait[0] + a.LeftWait[0]) / (a.Reached[0] + a.LeftReached[0]) / 60, (a.Wait[1] + a.LeftWait[1]) / (a.Reached[1] + a.LeftReached[1]) / 60}
		fmt.Printf("  scheduled wait of the riders scored %+.3f; riders left out: %.2f -> %.2f min if they take the next departure the log has, which would make it %.3f -> %.3f (%+.3f)\n",
			(a.KnownSched[1]-a.KnownSched[0])/a.N[0]/60, a.LeftWait[0]/a.LeftReached[0]/60, a.LeftWait[1]/a.LeftReached[1]/60, u[0], u[1], u[1]-u[0])
	}
	hist := map[int]int{}
	for _, v := range x {
		if v != 0 {
			hist[int(max(v, -v)-1)/5]++
		}
	}
	fmt.Printf("  offsets by size, 1-5, 6-10, ... min: %d %d %d %d %d %d, none %d\n", hist[0], hist[1], hist[2], hist[3], hist[4], hist[5], len(x)-hist[0]-hist[1]-hist[2]-hist[3]-hist[4]-hist[5])
	say("done")
}

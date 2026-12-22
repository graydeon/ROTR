// Where the transfer wait comes from: one line per kind of connection (stop, route and direction
// arriving, route and direction leaving, period of the day) with its waits in seconds, scheduled as
// they stand, at the kind's own best offset, and actual. bench/waitsplit.py adds them up.
//
//	go run ./bench/waitsplit -gtfs FEED... -days DATES [-step 60] [-range 0] [-in-period] LOGS > kinds.tsv
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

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

func main() {
	var feeds list
	flag.Var(&feeds, "gtfs", "timetable for stops and transfers (repeat for each in force)")
	days := flag.String("days", "", "comma-separated service dates")
	step := flag.Int("step", 60, "offsets are multiples of this, s")
	rng := flag.Int("range", 0, "largest offset, s; 0: half the departing headway")
	inPeriod := flag.Bool("in-period", false, "slide only the departures of the period")
	long := flag.Int("long-wait", 180, "actual waits over this many minutes are listed apart, as stranded")
	flag.BoolVar(&wait.UsePositions, "positions", false, "count positioned lines as observed (MIXED)")
	flag.Parse()
	tt, err := wait.ReadTimetables(feeds)
	check(err)
	c := wait.NewCalc(tt, wait.Default)
	want := map[string]bool{}
	for _, d := range strings.Split(*days, ",") {
		want[d] = true
	}
	sp := &wait.Split{O: wait.SplitOpts{Limit: c.S.MaxWait, LongWait: int32(*long * 60), Step: int32(*step), Range: int32(*rng), InPeriod: *inPeriod}}
	check(wait.Days(c, flag.Args(), want, func(date string, lines []wait.Line, n int) {
		for _, l := range lines {
			c.Kinds[l.Q]++
		}
		sp.Add(c, c.Prepare(date, lines, n, true, true))
		fmt.Fprintln(os.Stderr, date, len(sp.Kinds), "kinds")
	}))
	if sp.Days != len(want) {
		check(fmt.Errorf("days found: %d of %d", sp.Days, len(want)))
	}
	sp.Done()
	fmt.Fprintln(os.Stderr, c.Sources())
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	fmt.Fprintln(w, "stop\tfrom_route\tfrom_direction\tto_route\tto_direction\tperiod\ttier\tto_stop\thead_from\thead_to\teven\tgap_from\tgap_to\tphase\ttrips_from\tdays\tbest\tn\tfloor\tsched\tsched_best\tn_act\tfloor_act\tsched_act\tsched_best_act\tactual\tstranded\tn_long\tfloor_long\tsched_long\tsched_best_long\tactual_long")
	s := sp.O.Step
	b := map[bool]int{true: 1}
	for _, k := range sp.Kinds {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%d\t%d\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n",
			c.StopNs.Name(k.Stop), c.Routes.Name(k.From), k.FromDir, c.Routes.Name(k.To), k.ToDir, k.Period,
			[]string{"station", "street", "hub"}[k.Tier], c.StopNs.Name(k.ToStop), k.HeadA, k.HeadB, b[k.Even], k.GapA, k.GapB, k.Phase, k.NTrips, sp.Days, k.Best,
			k.N, k.Floor, k.Sched(), k.SchedBest(s), k.NK, k.FloorK, k.SchedK(), k.SchedKBest(s), k.WA, k.Stranded,
			k.NL, k.FloorL, k.SchedL(), k.SchedLBest(s), k.WL)
	}
}

// rotr-wait reports how long riders wait at transfers, from timetables and event logs.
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

func main() {
	var feeds list
	s := wait.Default
	flag.Var(&feeds, "gtfs", "timetable zip or folder, for stops and transfers (repeat for each timetable in force)")
	flag.Float64Var(&s.WalkSpeed, "walk-speed", s.WalkSpeed, "walking speed, m/s")
	minWalk := flag.Int("walk-min", int(s.WalkMin), "least walk between two stops, s")
	slack := flag.Int("slack", int(s.Slack), "seconds added to every walk")
	flag.Float64Var(&s.Radius, "radius", s.Radius, "street transfer distance, m")
	maxWait := flag.Int("max-wait", int(s.MaxWait), "longest scheduled wait still counted as a connection, s")
	frequent := flag.Int("frequent", int(s.Frequent), "a scheduled gap of this many seconds or more counts as infrequent")
	minStation := flag.Int64("min-station", 2000, "least connections for a station to be ranked")
	shift := flag.String("shift", "", "experiment: comma-separated route ids to shift 0 to their gap, one minute at a time")
	flag.BoolVar(&wait.UsePositions, "positions", false, "count positioned lines (from vehicle positions) as observed; reports then say MIXED")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: rotr-wait -gtfs FEED [-gtfs FEED ...] LOG [LOG ...]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if len(feeds) == 0 || flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	s.WalkMin, s.Slack, s.MaxWait, s.Frequent = int32(*minWalk), int32(*slack), int32(*maxWait), int32(*frequent)

	tt, err := wait.ReadTimetables(feeds)
	check(err)
	c := wait.NewCalc(tt, s)
	if *shift != "" {
		for _, r := range strings.Split(*shift, ",") {
			c.Shifts = append(c.Shifts, wait.NewShift(c.Routes.ID([]byte(r))))
		}
	}
	check(wait.Run(c, flag.Args()))
	w := bufio.NewWriter(os.Stdout)
	c.Report(w, *minStation)
	for _, x := range c.Shifts {
		x.Report(w, c)
	}
	check(w.Flush())
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "rotr-wait:", err)
		os.Exit(1)
	}
}

package wait

import (
	"bytes"
	"os"
	"testing"
)

// One station, one hour, worked by hand from the log.
//
// Orient Heights, 2026-11-04, 10:00 to 11:00: Blue Line trains toward Bowdoin arriving
// at stop 70051, onto route 120 leaving stop 5880 toward Maverick. The lines are cut
// from the November logs (testdata/orient-heights.tsv); the timetable rows from the
// feed in force (testdata/gtfs). transfers.txt gives min_walk_time 29 s from 70051 to 5880
// (its min_transfer_time of 149 s adds a 120 s buffer), plus 30 s slack: ready = arrival + 59.
//
// Route 120 departures at 5880, scheduled (actual): 36000 (36013), 37800 (37936),
// 39600 (39615), 41400 (41445), 43200 (43445). The gap is 1800 s everywhere, so every
// connection is onto a route running every 15 minutes or more.
//
//	Blue trip  sched  ready  promised  wait | actual  ready  caught  wait | promised left  missed
//	78879126   36180  36239  37800     1561 | 36408   36467  37936   1469 | 37936
//	78879128   36540  36599  37800     1201 | 37084   37143  37936    793 | 37936
//	78879130   36900  36959  37800      841 | 37361   37420  37936    516 | 37936
//	78879132   37200  37259  37800      541 | not observed (line missing)
//	78879140   37560  37619  37800      181 | 37850   37909  37936     27 | 37936
//	78879148   37980  38039  39600     1561 | 38760   38819  39615    796 | 39615
//	78879156   38340  38399  39600     1201 | 39182   39241  39615    374 | 39615
//	78879164   38760  38819  39600      781 | 39507   39566  39615     49 | 39615
//	78879117   39120  39179  39600      421 | 39851   39910  41445   1535 | 39615 < 39910  yes
//	78879113   39540  39599  39600        1 | 40181   40240  41445   1205 | 39615 < 40240  yes
//
// Observed: 9 connections, scheduled waits sum to 7749 s, actual to 6764 s, 2 missed.
// All 10 scheduled: 8290 s.
func TestOrientHeightsHour(t *testing.T) {
	c, out := run(t)
	g := c.G[Station][0][1]
	want := Group{N: 9, SumSched: 7749, SumActual: 6764, MissedKnown: 9, Missed: 2}
	if g.N != want.N || g.SumSched != want.SumSched || g.SumActual != want.SumActual ||
		g.MissedKnown != want.MissedKnown || g.Missed != want.Missed || g.Stranded != 0 {
		t.Errorf("got N %d sched %d actual %d missed %d/%d stranded %d; want 9 7749 6764 2/9 0",
			g.N, g.SumSched, g.SumActual, g.Missed, g.MissedKnown, g.Stranded)
	}
	if s := c.Sched[Station]; s.N != 10 || s.SumSched != 8290 {
		t.Errorf("every scheduled connection: got %d, %d s; want 10, 8290 s", s.N, s.SumSched)
	}
	if c.Unobserved[Station] != 1 || c.Unknown[Station] != 0 {
		t.Errorf("unobserved %d unknown %d; want 1 0", c.Unobserved[Station], c.Unknown[Station])
	}
	for q := 0; q < 2; q++ {
		for r := 0; r < 2; r++ {
			if (q != 0 || r != 1) && c.G[Station][q][r].N+c.G[Station][q][r].Stranded != 0 {
				t.Errorf("station group %d %d should be empty", q, r)
			}
			if c.G[Street][q][r].N+c.G[Street][q][r].Stranded != 0 {
				t.Errorf("street group %d %d should be empty: the stops are one station", q, r)
			}
		}
	}
	if gap := c.Gap[Station][mustRoute(t, c, "120")]; gap == nil || gap.N != 10 || gap.SumGap != 18000 {
		t.Errorf("gap check: %+v", gap)
	}
	_, again := run(t)
	if !bytes.Equal(out, again) {
		t.Error("two runs on the same input differ")
	}
}

// A departure the rider might have caught is missing: the wait is unknown, not long.
func TestMissingDepartureIsUnknown(t *testing.T) {
	tt, err := ReadTimetables([]string{"testdata/gtfs"})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCalc(tt, Default)
	blue, bus := c.Routes.ID([]byte("Blue")), c.Routes.ID([]byte("120"))
	oh, _ := c.StopNs.Lookup("70051")
	busway, _ := c.StopNs.Lookup("5880")
	other := c.StopNs.ID([]byte("elsewhere"))
	lines := []Line{
		{Route: blue, Trip: 0, Stop: other, Pos: 30, SA: 1000, SD: 1000, AA: 1000, AD: 1000, Q: Measured},
		{Route: blue, Trip: 0, Stop: oh, Pos: 40, SA: 1100, SD: 1100, AA: 1100, AD: 1100, Q: Measured},
		// the bus the rider would catch has no observation; the next one does
		{Route: bus, Dir: 1, Trip: 1, Stop: busway, Pos: 1, SA: 1500, SD: 1500, AA: None, AD: None, Q: Missing},
		{Route: bus, Dir: 1, Trip: 1, Stop: other, Pos: 2, SA: 1600, SD: 1600, AA: None, AD: None, Q: Missing},
		{Route: bus, Dir: 1, Trip: 2, Stop: busway, Pos: 1, SA: 3300, SD: 3300, AA: 3300, AD: 3300, Q: Measured},
		{Route: bus, Dir: 1, Trip: 2, Stop: other, Pos: 2, SA: 3400, SD: 3400, AA: 3400, AD: 3400, Q: Measured},
	}
	c.Day(lines, 3)
	if c.Unknown[Station] != 1 || c.G[Station][0][0].N+c.G[Station][0][1].N != 0 {
		t.Errorf("unknown %d, counted %d; want the connection unknown", c.Unknown[Station], c.G[Station][0][1].N)
	}
}

// Shifting route 120 one minute later adds a minute to each of the ten hand-worked connections
// onto it: 8290 s at offset 0, 8890 s at offset 1. Its gap is 30 minutes.
func TestShiftOrientHeights(t *testing.T) {
	tt, err := ReadTimetables([]string{"testdata/gtfs"})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCalc(tt, Default)
	x := NewShift(c.Routes.ID([]byte("120")))
	c.Shifts = append(c.Shifts, x)
	if err := Run(c, []string{"testdata/orient-heights.tsv"}); err != nil {
		t.Fatal(err)
	}
	if g := x.Gap(); g != 30 {
		t.Errorf("gap %d min, want 30", g)
	}
	onto, off, n, _, lost := x.Sums(30)
	if n != 10 || lost != 0 || onto[0] != 8290 || onto[1] != 8890 || off[0] != 0 {
		t.Errorf("onto %v (n %d, lost %d), off at 0 %d; want 8290, 8890, n 10", onto[:2], n, lost, off[0])
	}
}

func run(t *testing.T) (*Calc, []byte) {
	tt, err := ReadTimetables([]string{"testdata/gtfs"})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCalc(tt, Default)
	if err := Run(c, []string{"testdata/orient-heights.tsv"}); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	c.Report(&b, 1)
	return c, b.Bytes()
}

func mustRoute(t *testing.T, c *Calc, name string) int32 {
	id, ok := c.Routes.Lookup(name)
	if !ok {
		t.Fatalf("no route %s", name)
	}
	return id
}

// A positioned line is read as missing, times dropped, unless UsePositions is set.
func TestPositionedLines(t *testing.T) {
	log := "service_date\troute\tdirection\ttrip\tstop\tposition\tsched_arrive\tsched_depart\tactual_arrive\tactual_depart\tquality\n" +
		"2026-11-18\tr\t0\tt\ts\t2\t100\t100\t130\t130\tpositioned\n"
	p := t.TempDir() + "/log.tsv"
	if err := os.WriteFile(p, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, use := range []bool{false, true} {
		UsePositions, PositionedIgnored = use, 0
		lr, err := OpenLog(p)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := lr.ReadDay(nil, NewNames(), NewNames(), NewNames())
		lr.Close()
		if err != nil || len(lines) != 1 {
			t.Fatal(err, len(lines))
		}
		l := lines[0]
		if use && (l.Q != Positioned || l.AA != 130 || !Observed(l.Q) || PositionedIgnored != 0) ||
			!use && (l.Q != Missing || l.AA != None || PositionedIgnored != 1) {
			t.Errorf("UsePositions %v: got quality %d actual %d ignored %d", use, l.Q, l.AA, PositionedIgnored)
		}
	}
	UsePositions = false
}

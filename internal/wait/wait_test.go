package wait

import (
	"bytes"
	"testing"
)

// One station, one hour, worked by hand from the log.
//
// Orient Heights, 2026-11-04, 10:00 to 11:00: Blue Line trains toward Bowdoin arriving
// at stop 70051, onto route 120 leaving stop 5880 toward Maverick. The lines are cut
// from the November logs (testdata/orient-heights.tsv); the timetable rows from the
// feed in force (testdata/gtfs). transfers.txt gives 149 s from 70051 to 5880, plus
// 30 s slack: ready = arrival + 179.
//
// Route 120 departures at 5880, scheduled (actual): 36000 (36013), 37800 (37936),
// 39600 (39615), 41400 (41445), 43200 (43445). The gap is 1800 s everywhere, so every
// connection is onto a route running every 15 minutes or more.
//
//	Blue trip  sched  ready  promised  wait | actual  ready  caught  wait | promised left  missed
//	78879126   36180  36359  37800     1441 | 36408   36587  37936   1349 | 37936
//	78879128   36540  36719  37800     1081 | 37084   37263  37936    673 | 37936
//	78879130   36900  37079  37800      721 | 37361   37540  37936    396 | 37936
//	78879132   37200  37379  37800      421 | not observed (line missing)
//	78879140   37560  37739  37800       61 | 37850   38029  39615   1586 | 37936 < 38029  yes
//	78879148   37980  38159  39600     1441 | 38760   38939  39615    676 | 39615
//	78879156   38340  38519  39600     1081 | 39182   39361  39615    254 | 39615
//	78879164   38760  38939  39600      661 | 39507   39686  41445   1759 | 39615 < 39686  yes
//	78879117   39120  39299  39600      301 | 39851   40030  41445   1415 | 39615 < 40030  yes
//	78879113   39540  39719  41400     1681 | 40181   40360  41445   1085 | 41445
//
// Observed: 9 connections, scheduled waits sum to 8469 s, actual to 9193 s, 3 missed.
// All 10 scheduled: 8890 s.
func TestOrientHeightsHour(t *testing.T) {
	c, out := run(t)
	g := c.G[Station][0][1]
	want := Group{N: 9, SumSched: 8469, SumActual: 9193, MissedKnown: 9, Missed: 3}
	if g.N != want.N || g.SumSched != want.SumSched || g.SumActual != want.SumActual ||
		g.MissedKnown != want.MissedKnown || g.Missed != want.Missed || g.Stranded != 0 {
		t.Errorf("got N %d sched %d actual %d missed %d/%d stranded %d; want 9 8469 9193 3/9 0",
			g.N, g.SumSched, g.SumActual, g.Missed, g.MissedKnown, g.Stranded)
	}
	if s := c.Sched[Station]; s.N != 10 || s.SumSched != 8890 {
		t.Errorf("every scheduled connection: got %d, %d s; want 10, 8890 s", s.N, s.SumSched)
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

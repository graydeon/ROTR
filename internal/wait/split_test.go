package wait

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// Two routes with known headways at one station, where the split is known on paper.
//
//	A arrives every 12 min, 10:00 to 12:48 (15 trips); B leaves every 30 min at :05 and :35, all day.
//	2 min from arrival to ready. B runs 1 min late all day, A on time.
//
// gcd(12, 30) = 6, so a rider from A finds B at one of 5 gaps 6 min apart: 3, 9, 15, 21, 27 min.
// Average 15; with B slid 3 min earlier 0, 6, 12, 18, 24, average 12, and no offset does better.
// Per connection: floor 2, headway 12, timing 3, delay 1.
//
// From B (ready at :07 and :37) onto A: 5 and 11 min, average 8; best 3 (0 and 6): timing 5.
func twoRoutes(t *testing.T) (*Calc, *DayData) {
	dir := t.TempDir()
	for n, s := range map[string]string{
		"routes.txt":     "route_id,route_type\nA,3\nB,3\n",
		"trips.txt":      "route_id,trip_id\nA,a\nB,b\n",
		"stop_times.txt": "trip_id,stop_id,timepoint\na,SA,0\nb,SB,0\n",
		"stops.txt":      "stop_id,stop_name,stop_lat,stop_lon,parent_station\nP,P,45,-93,\nSA,SA,45,-93,P\nSB,SB,45,-93,P\nX,X,46,-93,\nY,Y,47,-93,\n",
		"transfers.txt":  "from_stop_id,to_stop_id,transfer_type,min_transfer_time\nSA,SB,2,120\nSB,SA,2,120\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tt, err := ReadTimetables([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCalc(tt, Default)
	var lines []Line
	trip := int32(0)
	run := func(route, stop string, m, late int32) { // a stop an hour before, the station, a stop an hour after
		r := c.Routes.ID([]byte(route))
		for i, s := range []string{"X", stop, "Y"} {
			at := (m + int32(i-1)*60) * 60
			lines = append(lines, Line{Route: r, Stop: c.StopNs.ID([]byte(s)), Trip: trip, Pos: int32(i), SA: at, SD: at, AA: at + late, AD: at + late, Q: Measured})
		}
		trip++
	}
	for m := int32(600); m < 780; m += 12 {
		run("A", "SA", m, 0)
	}
	for m := int32(425); m < 1380; m += 30 {
		run("B", "SB", m, 60)
	}
	return c, c.Prepare("d", lines, int(trip), false, false)
}

func TestSplitTwoRoutes(t *testing.T) {
	c, d := twoRoutes(t)
	sp := &Split{O: SplitOpts{Limit: 3600, LongWait: 10800, Step: 60}}
	sp.Add(c, d)
	sp.Add(c, d)
	sp.Done()
	found := false
	for _, k := range sp.Kinds {
		if c.Routes.Name(k.From) != "A" {
			continue
		}
		found = true
		n := int64(30) // 15 trips, two days
		if k.N != n || k.NK != n || k.HeadA != 720 || k.HeadB != 1800 {
			t.Fatalf("n %d %d, headways %d %d", k.N, k.NK, k.HeadA, k.HeadB)
		}
		floor, headway, timing, delay := k.FloorK/n, k.SchedKBest(60)/n, (k.SchedK()-k.SchedKBest(60))/n, (k.WA-k.SchedK())/n
		if floor != 120 || headway != 720 || timing != 180 || delay != 60 {
			t.Errorf("floor %d headway %d timing %d delay %d s, want 120 720 180 60", floor, headway, timing, delay)
		}
		if !k.Even || k.GapA != 720 || k.GapB != 1800 || k.Phase != 180 || k.Best != 180 && k.Best != -180 {
			t.Errorf("even %v gaps %d %d phase %d best %d, want true 720 1800 180 and 3 min either way", k.Even, k.GapA, k.GapB, k.Phase, k.Best)
		}
	}
	if !found {
		t.Fatal("no connections from A to B")
	}
}

// Both ways at once on the same two routes. From A alone the best is 3 min a connection; the two ways
// together cannot reach the sum of their own bests; the search finds the best of every pair of offsets
// tried one by one; and the scorer agrees with the search's own total.
func TestJointTwoRoutes(t *testing.T) {
	c, d := twoRoutes(t)
	route := func(s string) int32 { v, _ := c.Routes.Lookup(s); return v }
	from := func(names string) func(Kind) float64 {
		return func(k Kind) float64 {
			if k.Period == 1 && (names == "AB" || k.From == route(names)) {
				return 1
			}
			return 0
		}
	}
	alone := func(names string) (float64, *Joint) {
		j := &Joint{Max: 6, Long: 10800}
		j.Add(c, d, from(names), 1, false)
		s, _ := j.Apart(func(k Kind, _ int32) (any, bool) { return 0, k.From != route("A") })
		return s, j
	}
	a, _ := alone("A")
	b, _ := alone("B")
	both, j := alone("AB")
	if a != 15*180 {
		t.Errorf("from A alone saves %.0f s, want %d", a, 15*180)
	}
	if both >= a+b || both <= 0 {
		t.Errorf("both ways save %.0f s, each alone %.0f and %.0f", both, a, b)
	}
	_, whole := alone("AB") // its windows stay untrimmed
	xs, tot := j.Search(4, 1, nil)
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 2000; i++ {
		x := make([]int32, len(j.Groups))
		for g := range x {
			x[g] = rng.Int31n(13) - 6
		}
		if a, b := j.Total(x), whole.Total(x); a != b {
			t.Fatalf("offsets %v: %.0f s with trimmed windows, %.0f with whole ones", x, a, b)
		}
	}
	best := j.Total(make([]int32, len(j.Groups)))
	base := best
	// only B's trips starting before 9:00, from 9:00 and from 13:30, and A's, can matter
	var g []int
	for i := range j.Groups {
		if len(j.by[i]) > 0 {
			g = append(g, i)
		}
	}
	var try func(k int, x []int32)
	try = func(k int, x []int32) {
		if k == len(g) {
			best = min(best, j.Total(x))
			return
		}
		for o := -j.Max; o <= j.Max; o++ {
			x[g[k]] = o
			try(k+1, x)
		}
	}
	if len(g) > 4 {
		t.Fatalf("%d groups matter", len(g))
	}
	try(0, make([]int32, len(j.Groups)))
	if tot[0] != best || best >= base {
		t.Errorf("search ends at %.0f s, trying everything %.0f, as it stands %.0f", tot[0], best, base)
	}
	off := map[TripGroup]int32{}
	for i, k := range j.Groups {
		off[k] = xs[0][i]
	}
	h := &Joint{Max: 30, Long: 10800, Half: true}
	h.Add(c, d, from("AB"), 1, false)
	for i, k := range h.Groups {
		if want := map[int32]int32{route("A"): 6, route("B"): 15}[k.Route]; k.Period == 1 && h.cap[i] != want {
			t.Errorf("largest offset of %s %d min, want half its headway, %d", c.Routes.Name(k.Route), h.cap[i], want)
		}
	}
	h.Fixed = make([]bool, len(h.Groups))
	for i, k := range h.Groups {
		h.Fixed[i] = k.Route == route("A")
	}
	x := make([]int32, len(h.Groups))
	for i := range x {
		x[i] = 20
	}
	h.Allow(x)
	for i, k := range h.Groups {
		if k.Period == 1 && x[i] != map[int32]int32{route("A"): 0, route("B"): 15}[k.Route] {
			t.Errorf("20 min allowed as %d for %s", x[i], c.Routes.Name(k.Route))
		}
	}
	r := ScoreJoint(c, d, func(k TripGroup) int32 { return off[k] }, []func(Kind) float64{from("AB")}, 10800)[0]
	if r.Sched != [2]float64{base, tot[0]} {
		t.Errorf("scorer %v, search %v", r.Sched, [2]float64{base, tot[0]})
	}
}

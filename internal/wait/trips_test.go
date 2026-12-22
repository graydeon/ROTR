package wait

import (
	"math/rand"
	"testing"
)

// The trip model on the Orient Heights hour (see TestOrientHeightsHour): 9 measured connections onto
// route 120, actual waits summing to 6764 s. Moving every route 120 trip one minute later adds a
// minute to each: 7304 s. Then random allowed moves of single trips: the model must agree with the
// calculator rescoring departures shifted trip by trip, connection by connection.
func TestTripModelOrientHeights(t *testing.T) {
	tt, err := ReadTimetables([]string{"testdata/gtfs"})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCalc(tt, Default)
	var d *DayData
	var vars []int32
	tv := &TripVars{Index: map[string]int32{}}
	err = Days(c, []string{"testdata/orient-heights.tsv"}, map[string]bool{"2026-11-04": true}, func(date string, l []Line, n int) {
		for _, k := range c.TripKeys(l, n, c.StopNs) {
			vars = append(vars, tv.Var(c, k, true))
		}
		d = c.Prepare(date, l, n, false, false)
	})
	if err != nil || d == nil {
		t.Fatal(err)
	}
	tv.Link()
	varOf := func(line int32) int32 {
		if tr := d.Lines[line].Trip; tr >= 0 {
			return vars[tr]
		}
		return -1
	}
	m := &TripModel{V: tv, MaxMove: 3, MaxHead: 2, Limit: 3600, Majority: 0.5}
	sc := TripScope{Station: true}
	m.Add(c, d, varOf, sc, true)
	x := make([]int8, len(tv.Keys))
	if s := m.Sum(x)[0]; s.Reached != 9 || s.SumWait != 6764 {
		t.Fatalf("at no move: %d reached, %d s; want 9, 6764", s.Reached, s.SumWait)
	}
	for v, r := range tv.Route {
		if r == "120" {
			x[v] = 1
		}
	}
	if s := m.Sum(x)[0]; s.SumWait != 7304 {
		t.Errorf("route 120 a minute later: %d s, want 7304", s.SumWait)
	}
	rng := rand.New(rand.NewSource(1))
	var all int64
	for i := 0; i < 200; i++ {
		x := m.RandomMoves(rng)
		n, bad, _, ex := m.CheckTrips(c, d, varOf, sc, x, 0)
		all += n
		if bad > 0 {
			t.Fatalf("draw %d: %d of %d connections differ: %s", i, bad, n, ex)
		}
	}
	if all == 0 {
		t.Fatal("nothing checked")
	}
}

// Rider weights on the same hour: weighted totals follow the weights by hand, a search whose
// weights are all zero moves nothing, and leaving out connections no move can matter to changes
// neither the moves nor the totals.
func TestTripModelRiders(t *testing.T) {
	tt, err := ReadTimetables([]string{"testdata/gtfs"})
	if err != nil {
		t.Fatal(err)
	}
	build := func(lean bool) *TripModel {
		c := NewCalc(tt, Default)
		tv := &TripVars{Index: map[string]int32{}}
		m := &TripModel{V: tv, MaxMove: 3, MaxHead: 2, Limit: 3600, Majority: 0.5, Lean: lean}
		if err := Days(c, []string{"testdata/orient-heights.tsv"}, map[string]bool{"2026-11-04": true}, func(date string, l []Line, n int) {
			var vars []int32
			for _, k := range c.TripKeys(l, n, c.StopNs) {
				vars = append(vars, tv.Var(c, k, true))
			}
			d := c.Prepare(date, l, n, false, false)
			m.Add(c, d, func(line int32) int32 {
				if tr := d.Lines[line].Trip; tr >= 0 {
					return vars[tr]
				}
				return -1
			}, TripScope{Station: true}, true)
		}); err != nil {
			t.Fatal(err)
		}
		tv.Link()
		return m
	}
	search := func(m *TripModel, w float32) []int8 {
		x := make([]int8, len(m.V.Keys))
		m.W = make([]float32, len(m.Kinds))
		for i := range m.W {
			m.W[i] = w
		}
		m.Index(x)
		order := make([]int32, len(x))
		for i := range order {
			order[i] = int32(i)
		}
		m.Descent(x, 5, order)
		return x
	}
	m := build(false)
	x0 := make([]int8, len(m.V.Keys))
	half := make([]float32, len(m.Kinds))
	for i := range half {
		half[i] = 0.5
	}
	if s := m.SumRiders(x0, [][]float32{half})[0]; s.Reached != 4.5 || s.Wait != 3382 {
		t.Errorf("half a rider each: %v reached, %v s; want 4.5, 3382", s.Reached, s.Wait)
	}
	for v, k := range search(m, 0) {
		if k != 0 {
			t.Errorf("no riders: trip %s moved %d", m.V.Keys[v], k)
		}
	}
	a, b := search(m, 1), search(build(true), 1)
	moved := 0
	for v := range a {
		if a[v] != b[v] {
			t.Errorf("trip %s: %d with every connection, %d lean", m.V.Keys[v], a[v], b[v])
		}
		if a[v] != 0 {
			moved++
		}
	}
	// waits over 5 minutes counted as stranded: the same connections, split by hand from their waits
	m.LongWait = 300
	long := 0
	for i := range m.Conns {
		if o := m.eval(&m.Conns[i], x0); !m.Conns[i].SchedOnly && o.wait < 0 {
			long++
		}
	}
	if s := m.Sum(x0)[0]; s.Stranded != int64(long) || s.Reached+s.Stranded != 9 || long == 0 || s.SumWait > 300*s.Reached {
		t.Errorf("long waits: %d reached, %d stranded, %d s", s.Reached, s.Stranded, s.SumWait)
	}
	m.LongWait = 0
	if s := m.Sum(a)[0]; moved == 0 || s.SumWait >= 6764 {
		t.Errorf("search: %d moved, %d s", moved, s.SumWait)
	}
}

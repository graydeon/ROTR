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

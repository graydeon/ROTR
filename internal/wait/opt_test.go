package wait

import "testing"

// The ten hand-worked Orient Heights connections onto route 120 (see TestOrientHeightsHour) sum
// to 8290 s scheduled. With route 120 one minute later each waits a minute more: 8890 s, as the
// shift experiment found. The pair table must give the same, and the retimed lists must agree.
func TestProblemOrientHeights(t *testing.T) {
	tt, err := ReadTimetables([]string{"testdata/gtfs"})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCalc(tt, Default)
	var d *DayData
	err = Days(c, []string{"testdata/orient-heights.tsv"}, map[string]bool{"2026-11-04": true}, func(date string, l []Line, n int) {
		d = c.Prepare(date, l, n, false, false)
	})
	if err != nil || d == nil {
		t.Fatal(err, d == nil)
	}
	b := &Blocks{Trips: []BusTrip{{Route: "120"}}}
	p := NewProblem(d, c.Routes, b, 180, 15, 3600)
	if p.Conns != 10 || len(p.Names) != 1 {
		t.Fatalf("%d connections, routes %v; want 10, [120]", p.Conns, p.Names)
	}
	if s := p.Score([]int{0}); s != 8290 {
		t.Errorf("score at 0: %d, want 8290", s)
	}
	if s := p.Score([]int{1}); s != 8890 {
		t.Errorf("score at +1: %d, want 8890", s)
	}
	bus := c.Routes.ID([]byte("120"))
	mv := func(i int32) int32 {
		if d.Lines[i].Route == bus {
			return 60
		}
		return 0
	}
	s, a := d.Shifted(mv, mv)
	var sum int64
	for i := range d.Conns {
		sum += int64(d.ActualWait(&d.Conns[i], s, a, 0, 0, 3600, Default.Lookback).Sched)
	}
	if sum != 8890 {
		t.Errorf("retimed lists give %d, want 8890", sum)
	}
}

// Vehicle constraints of testdata/blocks at a 3-minute layover: x[X]-x[Y] <= 7, x[Y]-x[X] <= 0,
// x[Z]-x[Y] <= 0. Moves push the routes tied to them by the least they must.
func TestPush(t *testing.T) {
	b, err := ReadBlocks("testdata/blocks", "20261103")
	if err != nil {
		t.Fatal(err)
	}
	p := NewProblem(&DayData{}, NewNames(), b, 180, 15, 3600) // routes X, Y, Z
	for _, c := range []struct {
		r     int32
		v     int
		alone bool
		want  []int
		ok    bool
	}{
		{0, 7, true, []int{7, 0, 0}, true},
		{0, 8, true, nil, false},
		{0, 8, false, []int{8, 1, 0}, true},
		{1, 2, false, []int{2, 2, 0}, true},
		{2, 1, false, []int{1, 1, 1}, true},
		{2, -15, false, []int{0, 0, -15}, true},
		{1, -9, false, []int{-2, -9, -9}, true}, // X may stay at most 7 above Y
		{0, 15, false, []int{15, 8, 0}, true},
		{1, 15, false, []int{15, 15, 0}, true},
	} {
		x := []int{0, 0, 0}
		ch, ok := p.push(x, c.r, c.v, c.alone, nil)
		if ok != c.ok {
			t.Errorf("move %d to %d: ok %v, want %v", c.r, c.v, ok, c.ok)
			continue
		}
		if !ok {
			if x[0] != 0 || x[1] != 0 || x[2] != 0 {
				t.Errorf("failed move left %v", x)
			}
			continue
		}
		for i := range x {
			if x[i] != c.want[i] {
				t.Errorf("move %d to %d: %v, want %v", c.r, c.v, x, c.want)
				break
			}
		}
		if !p.Feasible(x) {
			t.Errorf("move %d to %d left an infeasible %v", c.r, c.v, x)
		}
		undo(x, ch)
		if x[0] != 0 || x[1] != 0 || x[2] != 0 {
			t.Errorf("undo left %v", x)
		}
	}
}

// A route whose first trip leaves at 0:04 can move 4 minutes earlier, not 15: a timetable has no times
// before 0:00. Routes pushed along are held to the same.
func TestBeforeMidnight(t *testing.T) {
	b := &Blocks{Trips: []BusTrip{
		{ID: "n", Route: "N", Start: 5 * 60, Early: 4 * 60, End: 30 * 60},
		{ID: "o", Route: "O", Start: 40 * 60, Early: 40 * 60, End: 60 * 60},
	}, Handoffs: []Handoff{{A: 0, B: 1, Gap: 600, SameStop: true}}} // x[N]-x[O] <= 7
	p := NewProblem(&DayData{}, NewNames(), b, 180, 15, 3600)
	if lo, hi := p.Range([]int{0, 0}, 0); lo != -4 || hi != 7 {
		t.Errorf("N may move %d to %d, want -4 to 7", lo, hi)
	}
	for _, c := range []struct {
		r  int32
		v  int
		ok bool
	}{{0, -4, true}, {0, -5, false}, {1, -11, true}, {1, -12, false}} {
		x := []int{0, 0}
		if _, ok := p.push(x, c.r, c.v, false, nil); ok != c.ok {
			t.Errorf("move %s to %d: ok %v, want %v", p.Names[c.r], c.v, ok, c.ok)
		}
	}
	if p.Feasible([]int{-5, 0}) || !p.Feasible([]int{-4, 0}) {
		t.Error("Feasible does not hold N to 4 minutes earlier")
	}
}

// With street connections on, the optimizer sees the same connections the calculator counts:
// every station one as before, and as many eligible street ones as the calculator's street tier.
// testdata/msp: Minneapolis routes 2 and 5 (crossing at Franklin and Chicago), 16:00 to 16:30 on
// 18 November 2026, cut from the live-feed log; no stations there, so street transfers only.
func TestPrepareStreet(t *testing.T) {
	tt, err := ReadTimetables([]string{"testdata/msp/gtfs"})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCalc(tt, Default)
	var st, both *DayData
	err = Days(c, []string{"testdata/msp/day.tsv"}, map[string]bool{"2026-11-18": true}, func(date string, l []Line, n int) {
		c.Day(l, n)
		st, both = c.Prepare(date, l, n, false, false), c.Prepare(date, l, n, true, false)
	})
	if err != nil || st == nil {
		t.Fatal(err, st == nil)
	}
	var station, street int64
	for i := range both.Conns {
		cn := &both.Conns[i]
		if !both.Eligible(cn, c.S.MaxWait) {
			continue
		}
		if cn.Street {
			street++
		} else {
			station++
		}
	}
	var want int64
	for i := range st.Conns {
		if st.Eligible(&st.Conns[i], c.S.MaxWait) {
			want++
		}
	}
	if station != want || street != c.Sched[Street].N || street == 0 {
		t.Errorf("station %d (want %d), street %d (calculator %d, want > 0)", station, want, street, c.Sched[Street].N)
	}
}

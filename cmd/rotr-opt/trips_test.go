package main

import (
	"testing"

	"github.com/graydeon/rotr/internal/wait"
)

// The zero-mean control on hand-made lines of route 0, direction 0, two identical tune days.
// Trips 0 and 1 start before 9:00, on time at their first stop and 60 and 120 s late at the second;
// trip 2 starts after 18:30, 30 s late at its first stop, missing at its second. One mean per period
// (45 s before 9:00, 30 s after 18:30) leaves -45, +15, -45, +75 and 0; per stop it leaves 0, -30,
// 0, +30 and 0. The missing line keeps no time.
func TestZeroMean(t *testing.T) {
	ln := func(trip, pos, stop, sched, late int32) wait.Line {
		return wait.Line{Route: 0, Stop: stop, Trip: trip, Q: wait.Predicted, Pos: pos, SA: sched, SD: sched, AA: sched + late, AD: sched + late}
	}
	day := func() []wait.Line {
		return []wait.Line{
			ln(0, 1, 0, 7*3600, 0), ln(0, 2, 1, 7*3600+600, 60),
			ln(1, 1, 0, 8*3600, 0), ln(1, 2, 1, 8*3600+600, 120),
			ln(2, 1, 0, 19*3600, 30),
			{Route: 0, Stop: 1, Trip: 2, Q: wait.Missing, Pos: 2, SA: 19*3600 + 600, SD: 19*3600 + 600, AA: wait.None, AD: wait.None},
		}
	}
	for _, byStop := range []bool{false, true} {
		sums := map[dkey]*dsum{}
		addDelays(sums, day(), 3, byStop)
		addDelays(sums, day(), 3, byStop) // a second tune day, the same
		l := day()
		zeroMean(sums, l, 3, byStop)
		var got []int32
		for _, x := range l {
			if x.AA == wait.None {
				got = append(got, -9999)
			} else {
				got = append(got, x.AA-x.SA)
			}
		}
		want := []int32{-45, 15, -45, 75, 0, -9999} // one mean per route, direction, period: (0+60+0+120)/4 = 45
		if byStop {
			want = []int32{0, -30, 0, 30, 0, -9999}
		}
		for i := range want {
			if got[i] != want[i] || l[i].AD-l[i].SD != got[i] && want[i] != -9999 {
				t.Fatalf("byStop %v: delays %v, want %v", byStop, got, want)
			}
		}
	}
}

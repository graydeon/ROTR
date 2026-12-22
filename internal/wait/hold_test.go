package wait

import "testing"

// A late feeder (ready 80 s after the bus leaves) holds the bus only when H >= 80; the hold
// carries to the bus's next stop and makes a third bus wait there in turn (a cascade).
func TestHolds(t *testing.T) {
	const Q = Measured
	lines := []Line{
		{Trip: 0, Pos: 0, Q: Q, SD: 800, AD: 850},                       // 0 feeder, stop A
		{Trip: 0, Pos: 1, Q: Q, SA: 900, AA: 1000},                      // 1 feeder arrives at B
		{Trip: 1, Pos: 1, Q: Q, SA: 1100, AA: 1100, SD: 1110, AD: 1110}, // 2 bus at C (listed first: order by Pos)
		{Trip: 1, Pos: 0, Q: Q, SD: 950, AD: 950},                       // 3 bus leaves B
		{Trip: 2, Pos: 0, Q: Q, SD: 1150, AD: 1150},                     // 4 third bus leaves C
	}
	reqs := []HoldReq{{Feeder: 1, Dep: 3, Walk: 30}, {Feeder: 2, Dep: 4, Walk: 30}}
	all := func(int32) bool { return true }
	for _, c := range []struct {
		H              int32
		dep3, arr2, d4 int32
	}{{60, 0, 0, 0}, {80, 80, 80, 60}, {120, 80, 80, 60}} {
		dep, arr, _, it := Holds(lines, reqs, c.H, all, nil)
		if dep[3] != c.dep3 || arr[2] != c.arr2 || dep[2] != c.arr2 || dep[4] != c.d4 || arr[3] != 0 || it < 1 {
			t.Errorf("H %d: dep %v arr %v iters %d", c.H, dep, arr, it)
		}
	}
	if dep, _, _, _ := Holds(lines, reqs, 120, func(l int32) bool { return l != 3 }, nil); dep[3] != 0 || dep[4] != 0 {
		t.Errorf("a line that may not hold held: %v", dep)
	}
}

// With predictions: a bus holds only on the prediction as it stood when it would leave, and
// waits at most H even if the rider comes later.
func TestHoldsPredicted(t *testing.T) {
	const Q = Measured
	lines := []Line{
		{Trip: 0, Pos: 1, Q: Q, SA: 900, AA: 1000}, // 0 feeder, rider ready 1030
		{Trip: 1, Pos: 0, Q: Q, SD: 950, AD: 950},  // 1 bus would leave 950
	}
	reqs := []HoldReq{{Feeder: 0, Dep: 1, Walk: 30}}
	all := func(int32) bool { return true }
	for _, c := range []struct {
		name     string
		H, p, d1 int32
	}{
		{"prediction right", 120, 1000, 80},
		{"predicted on time: no hold", 120, 900, 0},
		{"predicted late within H, really later: waits H only", 60, 960, 60},
		{"predicted too late", 60, 1100, 0},
	} {
		dep, _, bind, _ := Holds(lines, reqs, c.H, all, func(f, at int32) (int32, bool) { return c.p, at == 950 })
		if dep[1] != c.d1 || (c.d1 > 0) != (bind[1] == 0) {
			t.Errorf("%s: hold %d bind %d, want %d", c.name, dep[1], bind[1], c.d1)
		}
	}
}

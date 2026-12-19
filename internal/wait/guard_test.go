package wait

import "testing"

// One trip, three connections of one day: two at hub 0 wait for it (moving it earlier helps
// them), one at hub 1 is fed by it (moving it earlier makes that rider wait longer).
func TestGuard(t *testing.T) {
	run := func(guard int64, grouped bool) int8 {
		dep := []tcand{{v: 0, rel: 300, arel: NoTime}}
		fed := []tcand{{v: -1, rel: 300, arel: NoTime}}
		m := &TripModel{
			V:       &TripVars{Keys: []string{"r|0|s|0"}, Prev: []int32{-1}, Next: []int32{-1}},
			Days:    []string{"d"},
			Conns:   []TConn{{F: -1, S: dep, A: dep}, {F: -1, S: dep, A: dep}, {F: 0, S: fed, A: fed}},
			MaxMove: 3, MaxHead: 2, Limit: 3600, Majority: 1,
		}
		if grouped {
			m.SetGroups([]int32{0, 0, 1}, 2, guard)
		}
		x := []int8{0}
		m.Index(x)
		m.Descent(x, 5, []int32{0})
		return x[0]
	}
	for _, c := range []struct {
		guard   int64
		grouped bool
		want    int8
	}{{0, false, -3}, {0, true, 0}, {60, true, -1}, {180, true, -3}} {
		if got := run(c.guard, c.grouped); got != c.want {
			t.Errorf("guard %d grouped %v: move %d, want %d", c.guard, c.grouped, got, c.want)
		}
	}
}

// A move that carries a second variable along (as a vehicle push does) is scored on the
// connections of both.
func TestMoveTogether(t *testing.T) {
	run := func(tied bool) []int8 {
		dep := []tcand{{v: 0, rel: 300, arel: NoTime}}
		fed := []tcand{{v: -1, rel: 300, arel: NoTime}}
		m := &TripModel{
			V:       &TripVars{Keys: []string{"a|0||0", "b|0||0"}, Prev: []int32{-1, -1}, Next: []int32{-1, -1}},
			Days:    []string{"d"},
			Conns:   []TConn{{F: -1, S: dep, A: dep}, {F: -1, S: dep, A: dep}, {F: 1, S: fed, A: fed}},
			MaxMove: 3, MaxHead: 2, Limit: 3600, Majority: 1,
		}
		if tied {
			m.Move = func(x []int8, v int32, val int8) ([]int32, []int8, bool) {
				return []int32{v, 1 - v}, []int8{val, val}, true
			}
		}
		x := []int8{0, 0}
		m.Index(x)
		m.Descent(x, 5, []int32{0, 1})
		return x
	}
	if x := run(false); x[0] != -3 || x[1] != 3 { // alone, the feeder moves later to shorten its rider's wait
		t.Errorf("alone: %v", x)
	}
	// together: each minute earlier saves 2 x 60 s and costs 60 s
	if x := run(true); x[0] != -3 || x[1] != -3 {
		t.Errorf("together: %v", x)
	}
}

// One connection stranded and another unstranded: refused per connection, allowed net.
func TestNetStrand(t *testing.T) {
	run := func(net bool) int8 {
		late := []tcand{{v: -1, rel: -30, arel: NoTime}}
		early := []tcand{{v: 0, rel: 30, arel: NoTime}} // the third rider's bus is the one that moves
		m := &TripModel{
			V:       &TripVars{Keys: []string{"a|0||0"}, Prev: []int32{-1}, Next: []int32{-1}},
			Days:    []string{"d"},
			Conns:   []TConn{{F: 0, S: late[:1], A: late[:1]}, {F: 0, S: late[:1], A: late[:1]}, {F: -1, S: early, A: early}},
			MaxMove: 1, MaxHead: 2, Limit: 3600, Majority: 1, NetStrand: net,
		}
		x := []int8{0}
		m.Index(x)
		m.Descent(x, 5, []int32{0})
		return x[0]
	}
	// at 0 two riders are stranded (their only bus left 30 s before ready); -1 unstrands both and strands the third
	if a, b := run(false), run(true); a != 0 || b != -1 {
		t.Errorf("per connection %d (want 0), net %d (want -1)", a, b)
	}
}

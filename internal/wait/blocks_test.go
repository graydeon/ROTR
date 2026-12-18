package wait

import "testing"

// testdata/blocks, Tuesday 2026-11-03. Block B1: X ends at a 08:30, Y leaves a 08:40 (10 min, same stop),
// Y ends at b 09:00, X leaves c1 09:20 (20 min, another stop). Block B2: Z ends at c1 10:00, Y leaves
// c2 10:07 (7 min, same station). A Saturday trip and a subway trip on B1 must be left out.
func TestBlocks(t *testing.T) {
	b, err := ReadBlocks("testdata/blocks", "20261103")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Trips) != 5 || len(b.Handoffs) != 3 {
		t.Fatalf("%d trips, %d handoffs; want 5, 3", len(b.Trips), len(b.Handoffs))
	}
	const L = 180
	room := b.Room(L, 60)
	want := map[string][2]int{"X": {0, 7}, "Y": {0, 0}, "Z": {60, 0}}
	for r, w := range want {
		if room[r] != w {
			t.Errorf("stop rule: route %s room %v, want %v", r, room[r], w)
		}
	}
	for _, c := range []struct {
		off map[string]int32
		ok  bool
	}{
		{map[string]int32{"X": 420}, true},
		{map[string]int32{"X": 480}, false},
		{map[string]int32{"X": 300, "Y": 300}, true}, // both ends of B1 move together
		{map[string]int32{"Y": 300}, false},          // Y→X at another stop would shrink
		{map[string]int32{"Z": -600}, true},
	} {
		if ok, _ := b.Feasible(c.off, L); ok != c.ok {
			t.Errorf("Feasible(%v) = %v, want %v", c.off, ok, c.ok)
		}
	}
	if s, a := b.Tightest(nil); s != 600 || a != 420 {
		t.Errorf("tightest %d %d, want 600 420", s, a)
	}
	b.Station = true
	room = b.Room(L, 60)
	if room["Z"] != [2]int{60, 4} || room["Y"] != [2]int{4, 0} {
		t.Errorf("station rule: Z %v Y %v, want [60 4] [4 0]", room["Z"], room["Y"])
	}
	if g, _ := b.Groups(L, 60); len(g) != 3 {
		t.Errorf("groups %v, want three single routes", g)
	}
}

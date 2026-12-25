package wait

import "testing"

// A rider ready at 1090 is promised the 1200 departure, which is estimated to have left at 1050, and
// catches the measured one at 1800. That it was missed rests on an estimate, so the connection is not
// among the measured ones; with the same time measured it is, and counts as missed.
func TestEstimatedPromise(t *testing.T) {
	for _, x := range []struct {
		q    int8
		want [2]int64 // connections: measured, touching an estimate
	}{{Measured, [2]int64{1, 0}}, {Estimated, [2]int64{0, 1}}} {
		c := NewCalc(feed(t, "S,S,45,-93,\na,S,45,-93,S\nb,S,45,-93,S\nz,z,46,-93,\n", ""), Default)
		id := func(s string) int32 { return c.StopNs.ID([]byte(s)) }
		f, r := c.Routes.ID([]byte("f")), c.Routes.ID([]byte("r"))
		lines := []Line{
			{Route: f, Stop: id("z"), Trip: 0, Pos: 1, SA: 500, SD: 500, AA: 500, AD: 500},
			{Route: f, Stop: id("a"), Trip: 0, Pos: 2, SA: 1000, SD: 1000, AA: 1000, AD: 1000},
			{Route: r, Stop: id("b"), Trip: 1, Pos: 1, SA: 1200, SD: 1200, AA: 1050, AD: 1050, Q: x.q},
			{Route: r, Stop: id("z"), Trip: 1, Pos: 2, SA: 1500, SD: 1500, AA: 1400, AD: 1400},
			{Route: r, Stop: id("b"), Trip: 2, Pos: 1, SA: 1800, SD: 1800, AA: 1800, AD: 1800},
			{Route: r, Stop: id("z"), Trip: 2, Pos: 2, SA: 2100, SD: 2100, AA: 2100, AD: 2100},
		}
		c.Day(lines, 3)
		var n, missed [2]int64
		for q := range n {
			for _, g := range c.G[Station][q] {
				n[q] += g.N
				missed[q] += g.Missed
			}
		}
		if n != x.want || missed != x.want {
			t.Errorf("promise %s: connections %v, missed %v; want %v", Kinds[x.q], n, missed, x.want)
		}
		d := c.Prepare("d", lines, 3, false, false)
		known := 0
		for i := range d.Conns {
			if d.ActualWait(&d.Conns[i], d.Sched, d.Act, 0, 0, c.S.MaxWait, c.S.Lookback).Known {
				known++
			}
		}
		if int64(known) != x.want[0] {
			t.Errorf("promise %s: %d known to the optimizer, want %d", Kinds[x.q], known, x.want[0])
		}
	}
}

package wait

import (
	"fmt"
	"io"
	"slices"
)

// MaxShift is the largest offset tried, in minutes.
const MaxShift = 60

// Shift is an experiment: move every trip of one route, both directions, later by 0, 1, 2 ...
// minutes, and sum the scheduled station-transfer waits that involve the route: connections onto
// it (another route arriving, this one leaving) and off it (this one arriving, another leaving).
// Waits of other connections do not change. Only connections that exist at every offset from 0
// to the route's gap are summed, so every offset is scored on the same set. Scheduled times only.
type Shift struct {
	Route int32
	// by[L] sums the connections that stay valid (a later departure, wait within MaxWait) for
	// offsets 0..L-1 and fail at L; L = MaxShift+1 means valid throughout.
	onto, off [MaxShift + 2][MaxShift + 1]int64
	nOnto     [MaxShift + 2]int64
	nOff      [MaxShift + 2]int64
	gaps      []int64 // scheduled gaps of the route, by minute, for its median
}

func NewShift(route int32) *Shift { return &Shift{Route: route, gaps: make([]int64, 181)} }

// eval fills w[o] with the wait at each offset o in minutes until the connection fails
// (no departure, or a wait over limit), and returns how many offsets held.
func (x *Shift) eval(w *[MaxShift + 1]int64, f func(o int32) (int32, bool), limit int32) int {
	for o := 0; o <= MaxShift; o++ {
		v, ok := f(int32(o) * 60)
		if !ok || v > limit {
			return o
		}
		w[o] = int64(v)
	}
	return MaxShift + 1
}

func (x *Shift) add(sum *[MaxShift + 2][MaxShift + 1]int64, n *[MaxShift + 2]int64, w *[MaxShift + 1]int64, held int) {
	n[held]++
	for o := 0; o < held; o++ {
		sum[held][o] += w[o]
	}
}

func (x *Shift) day(c *Calc, lines []Line, firstPos []int32, sched map[rds][]dep, at map[int32][]rd) {
	for k, d := range sched {
		if k.route == x.Route {
			for i := 1; i < len(d); i++ {
				x.gaps[min((d[i].t-d[i-1].t)/60, 180)]++
			}
		}
	}
	var w [MaxShift + 1]int64
	type target struct {
		rd
		links []link
	}
	var ts []target
	for _, f := range lines {
		if f.Trip < 0 || f.Pos == firstPos[f.Trip] {
			continue
		}
		sa := or(f.SA, f.SD)
		if sa == None {
			continue
		}
		mine := f.Route == x.Route
		ts = ts[:0]
		for _, ln := range c.links[f.Stop] {
			for _, k := range at[ln.to] {
				// off the route: any other route; onto it: only the route itself
				if k.route == f.Route || !mine && k.route != x.Route || len(sched[rds{k, ln.to}]) == 0 {
					continue
				}
				i := slices.IndexFunc(ts, func(t target) bool { return t.rd == k })
				if i < 0 {
					ts = append(ts, target{rd: k})
					i = len(ts) - 1
				}
				ts[i].links = append(ts[i].links, ln)
			}
		}
		for _, t := range ts {
			// earliest departure the rider can make at offset o; the shifted route's times move by o
			wait := func(o int32) (int32, bool) {
				best, ok := int32(0), false
				for _, ln := range t.links {
					d := sched[rds{t.rd, ln.to}]
					ready, shift := sa+ln.walk, int32(0)
					if mine {
						ready += o
					} else {
						shift = o
					}
					if i := first(d, ready-shift); i >= 0 && (!ok || d[i].t+shift-ready < best) {
						best, ok = d[i].t+shift-ready, true
					}
				}
				return best, ok
			}
			held := x.eval(&w, wait, c.S.MaxWait)
			if mine {
				x.add(&x.off, &x.nOff, &w, held)
			} else {
				x.add(&x.onto, &x.nOnto, &w, held)
			}
		}
	}
}

// Gap is the route's median scheduled gap between vehicles, in minutes.
func (x *Shift) Gap() int {
	var n, run int64
	for _, v := range x.gaps {
		n += v
	}
	for m, v := range x.gaps {
		if run += v; run*2 >= n {
			return m
		}
	}
	return 0
}

// Sums returns, for offsets 0 to g minutes, the seconds waited onto and off the route by the
// connections valid at all of them, their counts, and how many connections were left out.
func (x *Shift) Sums(g int) (onto, off []int64, nOnto, nOff, lost int64) {
	onto, off = make([]int64, g+1), make([]int64, g+1)
	for l := 0; l <= MaxShift+1; l++ {
		if l <= g {
			if l > 0 { // l == 0: not a connection even unshifted
				lost += x.nOnto[l] + x.nOff[l]
			}
			continue
		}
		nOnto, nOff = nOnto+x.nOnto[l], nOff+x.nOff[l]
		for o := 0; o <= g; o++ {
			onto[o] += x.onto[l][o]
			off[o] += x.off[l][o]
		}
	}
	return
}

// Report writes the experiment for offsets 0 to the route's gap.
func (x *Shift) Report(w io.Writer, c *Calc) {
	g := min(x.Gap(), MaxShift)
	onto, off, nOnto, nOff, lost := x.Sums(g)
	network := float64(c.Sched[Station].SumSched) / 60 // rider-minutes, every scheduled station connection
	span := func(v []int64) (lo, hi int) {
		for o := range v {
			if v[o] < v[lo] {
				lo = o
			}
			if v[o] > v[hi] {
				hi = o
			}
		}
		return
	}
	tot := make([]int64, g+1)
	for o := range tot {
		tot[o] = onto[o] + off[o]
	}
	fmt.Fprintf(w, "ROUTE %s shifted 0 to %d min (its median gap); %d connections onto it, %d off it, %d left out (no departure or over the limit at some offset)\n",
		c.Routes.Name(x.Route), g, nOnto, nOff, lost)
	for _, part := range []struct {
		name string
		v    []int64
	}{{"total", tot}, {"onto the route", onto}, {"off the route", off}} {
		lo, hi := span(part.v)
		d := float64(part.v[hi]-part.v[lo]) / 60
		fmt.Fprintf(w, "  %-15s best +%2d min %11.0f, worst +%2d min %11.0f, at 0 %11.0f rider-min; best to worst %9.0f rider-min, %.3f%% of the network, %.2f%% of these connections at 0\n",
			part.name, lo, float64(part.v[lo])/60, hi, float64(part.v[hi])/60, float64(part.v[0])/60, d, 100*d/network, 100*d/(float64(part.v[0])/60))
	}
	fmt.Fprintf(w, "  by offset (min: onto, off, total, in rider-min):")
	for o := range tot {
		fmt.Fprintf(w, " %d: %.0f %.0f %.0f;", o, float64(onto[o])/60, float64(off[o])/60, float64(tot[o])/60)
	}
	fmt.Fprintf(w, "\n  network total %.0f rider-min (every scheduled station connection within the limit)\n\n", network)
}

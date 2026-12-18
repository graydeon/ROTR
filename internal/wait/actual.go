package wait

import (
	"sort"
	"sync"
)

// StrandedWait is what a stranded rider costs the actual objective, seconds.
const StrandedWait = 180 * 60

// ActualTables replaces the problem's tables with ones scored on actual times over days: for each
// connection, the actual wait (not capped: a cap lets the search push connections past it for free;
// stranded counts as StrandedWait) plus penalty seconds if
// the rider misses the promised vehicle, as the feeder's route moves d minutes against the
// departing route. Each trip keeps its recorded delay. Only connections measured at every
// difference in [-2M, 2M] count, so the set does not change with the offsets.
// It returns the connections kept and those measured at no shift.
func (p *Problem) ActualTables(days []*DayData, routes *Names, lookback, penalty int32) (kept, known0 int64) {
	v := map[string]int32{}
	for i, n := range p.Names {
		v[n] = int32(i)
	}
	vr := func(r int32) int32 {
		if x, ok := v[routes.Name(r)]; ok {
			return x
		}
		return -1
	}
	W := 4*p.M + 1
	type part struct {
		tab                       map[[2]int32][]int64
		n                         map[[2]int32]int64
		fixed, kept, known0, wsum int64
	}
	parts := make([]part, len(days))
	var wg sync.WaitGroup
	for di, d := range days {
		wg.Add(1)
		go func(pt *part, d *DayData) {
			defer wg.Done()
			pt.tab, pt.n = map[[2]int32][]int64{}, map[[2]int32]int64{}
			row := make([]int64, W)
			for i := range d.Conns {
				cn := &d.Conns[i]
				if !d.Eligible(cn, p.Limit) {
					continue
				}
				wt := int64(1)
				if d.W != nil {
					if wt = d.W[i]; wt == 0 {
						continue
					}
				}
				ok := true
				for j := 0; j < W && ok; j++ {
					k := (j + 2*p.M) % W // no shift first
					delta := int32((k - 2*p.M) * 60)
					o := d.ActualWait(cn, d.Sched, d.Act, delta, delta, p.Limit, lookback)
					if !o.Known {
						ok = false
						break
					}
					if j == 0 {
						pt.known0++
					}
					w := o.Actual
					if w < 0 {
						w = StrandedWait
					}
					pl := d.Lines[o.Prom]
					if o.Missed(or(pl.AD, pl.AA)) {
						w += penalty
					}
					row[k] = int64(w)
				}
				if !ok {
					continue
				}
				pt.kept++
				pt.wsum += wt
				for k := range row {
					row[k] *= wt
				}
				a, c := vr(d.Lines[cn.Feeder].Route), vr(cn.To.route)
				if a < 0 && c < 0 {
					pt.fixed += row[2*p.M]
					continue
				}
				key := [2]int32{a, c}
				t := pt.tab[key]
				if t == nil {
					t = make([]int64, W)
					pt.tab[key] = t
				}
				for k := range row {
					t[k] += row[k]
				}
				pt.n[key]++
			}
		}(&parts[di], d)
	}
	wg.Wait()
	all, n := map[[2]int32][]int64{}, map[[2]int32]int64{}
	p.Fixed = 0
	var wsum int64
	for _, pt := range parts {
		wsum += pt.wsum
		p.Fixed += pt.fixed
		kept += pt.kept
		known0 += pt.known0
		for key, t := range pt.tab {
			if all[key] == nil {
				all[key] = make([]int64, W)
			}
			for k := range t {
				all[key][k] += t[k]
			}
			n[key] += pt.n[key]
		}
	}
	keys := make([][2]int32, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i][0] < keys[j][0] || keys[i][0] == keys[j][0] && keys[i][1] < keys[j][1]
	})
	p.Pairs = p.Pairs[:0]
	for _, k := range keys {
		p.Pairs = append(p.Pairs, Pair{A: k[0], B: k[1], N: n[k], Tab: all[k]})
	}
	p.Conns = wsum
	p.index()
	return kept, known0
}

// CheckActual rescores offsets x (minutes, by p.Names) the way the report does, with every line
// shifted by its own route's offset, over the connections ActualTables keeps. It returns the
// objective's seconds (without Fixed) and, over the same set, actual seconds and riders reached
// before and after. A check that the tables match a direct rescore.
func (p *Problem) CheckActual(days []*DayData, routes *Names, lookback, penalty int32, x []int) (obj int64, act [2]int64, reached [2]int64) {
	off := map[int32]int32{}
	for i, n := range p.Names {
		if id, ok := routes.Lookup(n); ok {
			off[id] = int32(x[i] * 60)
		}
	}
	for _, d := range days {
		o := func(i int32) int32 { return off[d.Lines[i].Route] }
		s1, a1 := d.Shifted(o, o)
		for i := range d.Conns {
			cn := &d.Conns[i]
			if !d.Eligible(cn, p.Limit) {
				continue
			}
			wt := int64(1)
			if d.W != nil {
				if wt = d.W[i]; wt == 0 {
					continue
				}
			}
			ok := true
			for k := -2 * p.M; k <= 2*p.M && ok; k++ {
				ok = d.ActualWait(cn, d.Sched, d.Act, int32(k*60), int32(k*60), p.Limit, lookback).Known
			}
			if !ok {
				continue
			}
			fo := off[d.Lines[cn.Feeder].Route]
			b := d.ActualWait(cn, d.Sched, d.Act, 0, 0, p.Limit, lookback)
			a := d.ActualWait(cn, s1, a1, fo, fo, p.Limit, lookback)
			for k, w := range []Outcome{b, a} {
				if w.Actual >= 0 {
					act[k] += int64(w.Actual)
					reached[k]++
				}
			}
			if !a.Known {
				panic("kept connection unknown after shift")
			}
			if !p.movable(routes, d.Lines[cn.Feeder].Route) && !p.movable(routes, cn.To.route) {
				continue // in Fixed
			}
			w := a.Actual
			if w < 0 {
				w = StrandedWait
			}
			pl := d.Lines[a.Prom]
			if a.Missed(or(pl.AD, pl.AA) + o(a.Prom)) {
				w += penalty
			}
			obj += wt * int64(w)
		}
	}
	return
}

func (p *Problem) movable(routes *Names, r int32) bool {
	n := routes.Name(r)
	i := sort.SearchStrings(p.Names, n)
	return i < len(p.Names) && p.Names[i] == n
}

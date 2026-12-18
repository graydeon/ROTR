package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/graydeon/rotr/internal/wait"
)

// sums of one set of days, before (0) and after (1)
type sums struct {
	n, eligible      int64
	sched, noNext    [2]int64
	hist             [2][]int64 // scheduled waits by second, capped
	kn               int64      // measured both before and after
	schedK           [2]int64   // their scheduled waits
	act, stranded    [2]int64
	adj, strandedAdj int64    // after, with the delay adjustment
	schedU           [2]int64 // scheduled waits not capped, connections with a later departure only
	noNextU          int64
	miss             [2]int64 // measured connections that missed the promised vehicle (stranded included)
	missAdj          int64
	histA            [2][]int64
	wn, wkn          int64    // weighted (thousandths of a proxy rider): every eligible, measured
	wsched, wact     [2]int64 // weighted scheduled waits (every eligible), actual waits (measured, reached)
	wreach, wmiss    [2]int64 // actual waits of riders reached, by second, capped at 4 h
	route, stn       map[string]int64
	routeN, stnN     map[string]int64
}

func newSums(lim int32) *sums {
	return &sums{hist: [2][]int64{make([]int64, lim+1), make([]int64, lim+1)}, histA: [2][]int64{make([]int64, 4*3600+1), make([]int64, 4*3600+1)},
		route: map[string]int64{}, stn: map[string]int64{}, routeN: map[string]int64{}, stnN: map[string]int64{}}
}

// delays is the median recorded delay of each route by 15-minute bucket of scheduled time, measured lines of the given days.
func delays(days map[string]*wait.DayData, which []string) map[[2]int32]int32 {
	all := map[[2]int32][]int32{}
	for _, d := range which {
		for _, l := range days[d].Lines {
			s, a := or(l.SD, l.SA), or(l.AD, l.AA)
			if l.Q != wait.Measured || s == wait.None || a == wait.None || a-s > 3600 || s-a > 3600 {
				continue
			}
			k := [2]int32{l.Route, s / 900}
			all[k] = append(all[k], a-s)
		}
	}
	med := map[[2]int32]int32{}
	for k, v := range all {
		if len(v) >= 20 {
			sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
			med[k] = v[len(v)/2]
		}
	}
	return med
}

func or(a, b int32) int32 {
	if a != wait.None {
		return a
	}
	return b
}

func report(c *wait.Calc, days map[string]*wait.DayData, tune, test []string, off func(*wait.DayData, int32) int32, lim, lookback int32) {
	med := delays(days, tune)
	for _, set := range []struct {
		name string
		days []string
	}{{"TUNE DAYS (offsets chosen here)", tune}, {"TEST DAYS (not seen by the search)", test}} {
		if len(set.days) == 0 {
			continue
		}
		t := newSums(lim)
		var per []string
		for _, date := range set.days {
			one := newSums(lim)
			add(one, c, days[date], off, med, lim, lookback)
			wd := ""
			if one.wn != one.n*1000 {
				wd = fmt.Sprintf("/w%+.4f", (float64(one.wact[1])/float64(one.wreach[1])-float64(one.wact[0])/float64(one.wreach[0]))/60)
			}
			per = append(per, fmt.Sprintf("%s %+.4f/%+.4f%s", date[5:], one.reachedDiff(false), one.reachedDiff(true), wd))
			add(t, c, days[date], off, med, lim, lookback)
		}
		print(c, t, set.name, set.days, lim)
		fmt.Printf("  actual change by day, min per measured connection reached (recorded delay / adjusted): %s\n\n", strings.Join(per, "; "))
		fmt.Printf("  SUMMARY\t%s\tmeasured %d of %d (%.1f%%)\tactual %.4f\t%.4f\tmissed %.3f\t%.3f\tstranded %d\t%d\tp90 %.2f\t%.2f\tadjusted %.4f\t%.3f\n\n",
			set.name[:4], t.kn, t.eligible, 100*float64(t.kn)/float64(t.eligible),
			float64(t.act[0])/float64(t.kn-t.stranded[0])/60, float64(t.act[1])/float64(t.kn-t.stranded[1])/60,
			100*float64(t.miss[0])/float64(t.kn), 100*float64(t.miss[1])/float64(t.kn), t.stranded[0], t.stranded[1],
			p90(t.histA[0]), p90(t.histA[1]), float64(t.adj)/float64(t.kn-t.strandedAdj)/60, 100*float64(t.missAdj)/float64(t.kn))
		if t.wn != t.n*1000 {
			fmt.Printf("  WSUMMARY\t%s\tmeasured weight %.1f%%\tactual %.4f\t%.4f\tmissed %.3f\t%.3f\tsched %.4f\t%.4f\n\n", set.name[:4], 100*float64(t.wkn)/float64(t.wn),
				float64(t.wact[0])/float64(t.wreach[0])/60, float64(t.wact[1])/float64(t.wreach[1])/60, 100*float64(t.wmiss[0])/float64(t.wkn), 100*float64(t.wmiss[1])/float64(t.wkn),
				float64(t.wsched[0])/float64(t.wn)/60, float64(t.wsched[1])/float64(t.wn)/60)
		}
	}
}

func add(t *sums, c *wait.Calc, d *wait.DayData, off func(*wait.DayData, int32) int32, med map[[2]int32]int32, lim, lookback int32) {
	o := func(i int32) int32 { return off(d, i) }
	adj := func(i int32) int32 {
		l := d.Lines[i]
		v := off(d, i)
		s := or(l.SD, l.SA)
		if v == 0 || s == wait.None {
			return v
		}
		a, ok1 := med[[2]int32{l.Route, (s + v) / 900}]
		b, ok2 := med[[2]int32{l.Route, s / 900}]
		if ok1 && ok2 {
			return v + a - b
		}
		return v
	}
	none := func(int32) int32 { return 0 }
	s0, a0 := d.Shifted(none, none)
	s1, a1 := d.Shifted(o, o)
	_, a2 := d.Shifted(o, adj)
	for i := range d.Conns {
		cn := &d.Conns[i]
		if !d.Eligible(cn, lim) {
			continue
		}
		f := d.Lines[cn.Feeder]
		fo := off(d, cn.Feeder)
		b := d.ActualWait(cn, s0, a0, 0, 0, lim, lookback)
		a := d.ActualWait(cn, s1, a1, fo, fo, lim, lookback)
		x := d.ActualWait(cn, s1, a2, fo, adj(cn.Feeder), lim, lookback)
		t.n++
		for k, w := range []wait.Outcome{b, a} {
			t.sched[k] += int64(w.Sched)
			t.hist[k][w.Sched]++
			if w.NoNext {
				t.noNext[k]++
			}
		}
		wt := d.Weight(i)
		t.wn += wt
		t.wsched[0] += wt * int64(b.Sched)
		t.wsched[1] += wt * int64(a.Sched)
		t.schedU[0] += int64(b.Sched)
		if u := d.ActualWait(cn, s1, a1, fo, fo, 1<<30, lookback); u.NoNext {
			t.noNextU++
		} else {
			t.schedU[1] += int64(u.Sched)
		}
		ch := int64(a.Sched - b.Sched)
		for _, r := range []int32{f.Route, cn.To.Route()} {
			t.route[c.Routes.Name(r)] += ch
			t.routeN[c.Routes.Name(r)]++
		}
		st := c.StopNs.Name(cn.Station)
		t.stn[st] += ch
		t.stnN[st]++
		{
			t.eligible++
			if b.Known && a.Known && x.Known {
				t.kn++
				t.schedK[0] += int64(b.Sched)
				t.schedK[1] += int64(a.Sched)
				pa := func(o wait.Outcome, by func(int32) int32) int32 {
					l := d.Lines[o.Prom]
					if v := or(l.AD, l.AA); v != wait.None {
						return v + by(o.Prom)
					}
					return wait.None
				}
				t.wkn += wt
				for k, w := range []wait.Outcome{b, a} {
					if w.Actual >= 0 {
						t.wact[k] += wt * int64(w.Actual)
						t.wreach[k] += wt
					}
				}
				if b.Missed(pa(b, none)) {
					t.miss[0]++
					t.wmiss[0] += wt
				}
				if a.Missed(pa(a, o)) {
					t.miss[1]++
					t.wmiss[1] += wt
				}
				if x.Missed(pa(x, adj)) {
					t.missAdj++
				}
				for k, w := range []wait.Outcome{b, a} {
					if w.Actual < 0 {
						t.stranded[k]++
					} else {
						t.act[k] += int64(w.Actual)
						t.histA[k][min(w.Actual, 4*3600)]++
					}
				}
				if x.Actual < 0 {
					t.strandedAdj++
				} else {
					t.adj += int64(x.Actual)
				}
			}
		}
	}
}

// reachedDiff is the average actual wait after minus before, each over the connections reached
// (stranded riders are counted apart, as in the report).
func (t *sums) reachedDiff(adjusted bool) float64 {
	b := float64(t.act[0]) / float64(t.kn-t.stranded[0]) / 60
	a := float64(t.act[1]) / float64(t.kn-t.stranded[1]) / 60
	if adjusted {
		a = float64(t.adj) / float64(t.kn-t.strandedAdj) / 60
	}
	return a - b
}

func p90(h []int64) float64 {
	var n, run int64
	for _, v := range h {
		n += v
	}
	want := (n*9 + 9) / 10
	for w, v := range h {
		if run += v; run >= want {
			return float64(w) / 60
		}
	}
	return 0
}

func print(c *wait.Calc, t *sums, name string, ds []string, lim int32) {
	m := func(s, n int64) float64 { return float64(s) / float64(n) / 60 }
	fmt.Printf("%s: %v\n", name, ds)
	fmt.Printf("  SCHEDULED, every eligible station connection (%d; eligible: something leaves within %d min at the timetable as it stands; after a shift waits are capped there):\n", t.n, lim/60)
	fmt.Printf("    at the %d-min cap: %d -> %d; NOT CAPPED (nothing leaving later that day left out: %d): %.4f -> %.4f min (%+.3f%%)\n", lim/60, t.hist[0][lim], t.hist[1][lim],
		t.noNextU, m(t.schedU[0], t.n), m(t.schedU[1], t.n-t.noNextU), 100*(float64(t.schedU[1])/float64(t.n-t.noNextU)/(float64(t.schedU[0])/float64(t.n))-1))
	fmt.Printf("    average %.4f -> %.4f min (%+.4f, %+.3f%%); p90 %.2f -> %.2f min; no later departure that day %d -> %d\n",
		m(t.sched[0], t.n), m(t.sched[1], t.n), m(t.sched[1]-t.sched[0], t.n), 100*float64(t.sched[1]-t.sched[0])/float64(t.sched[0]),
		p90(t.hist[0]), p90(t.hist[1]), t.noNext[0], t.noNext[1])
	k := t.kn
	act := func(s, st int64) string {
		return fmt.Sprintf("%.4f min over %d reached, %d stranded", float64(s)/float64(k-st)/60, k-st, st)
	}
	fmt.Printf("  ACTUAL, measured connections only, the same set before and after: %d of %d eligible (%.1f%%)\n", k, t.eligible, 100*float64(k)/float64(t.eligible))
	fmt.Printf("    their scheduled waits: %.4f -> %.4f min (%+.4f)\n", m(t.schedK[0], k), m(t.schedK[1], k), m(t.schedK[1]-t.schedK[0], k))
	fmt.Printf("    before %s\n    after  %s  (recorded delay kept)\n    after  %s  (delay moved with the route's typical delay at the new time)\n",
		act(t.act[0], t.stranded[0]), act(t.act[1], t.stranded[1]), act(t.adj, t.strandedAdj))
	fmt.Printf("    missed the promised vehicle (stranded included): %.3f%% -> %.3f%% (adjusted %.3f%%); actual p90 of riders reached %.2f -> %.2f min\n",
		100*float64(t.miss[0])/float64(k), 100*float64(t.miss[1])/float64(k), 100*float64(t.missAdj)/float64(k), p90(t.histA[0]), p90(t.histA[1]))
	if t.wn != t.n*1000 {
		fmt.Printf("  WEIGHTED by proxy ridership (rough stand-in; not comparable with the unweighted numbers): %.0f riders a day over these days\n", float64(t.wn)/1000/float64(len(ds)))
		fmt.Printf("    scheduled %.4f -> %.4f min (%+.3f%%); measured %.1f%% of weight: actual %.4f -> %.4f min (%+.4f); missed %.3f%% -> %.3f%%\n",
			m(t.wsched[0], t.wn), m(t.wsched[1], t.wn), 100*(float64(t.wsched[1])/float64(t.wsched[0])-1), 100*float64(t.wkn)/float64(t.wn),
			m(t.wact[0], t.wreach[0]), m(t.wact[1], t.wreach[1]), m(t.wact[1], t.wreach[1])-m(t.wact[0], t.wreach[0]),
			100*float64(t.wmiss[0])/float64(t.wkn), 100*float64(t.wmiss[1])/float64(t.wkn))
	}
	worst := func(sum, n map[string]int64, label string, name func(string) string) {
		type kv struct {
			k string
			v int64
		}
		var l []kv
		losers := 0
		for k, v := range sum {
			if v > 0 {
				losers++
			}
			l = append(l, kv{k, v})
		}
		sort.Slice(l, func(i, j int) bool { return l[i].v > l[j].v || l[i].v == l[j].v && l[i].k < l[j].k })
		fmt.Printf("  %s worse off: %d of %d; worst five (scheduled rider-min over these days, connections):", label, losers, len(sum))
		for i := 0; i < 5 && i < len(l) && l[i].v > 0; i++ {
			fmt.Printf(" %s %+.0f (%d);", name(l[i].k), float64(l[i].v)/60, n[l[i].k])
		}
		fmt.Println()
	}
	worst(t.route, t.routeN, "routes (as feeder or departing)", func(s string) string { return s })
	worst(t.stn, t.stnN, "stations", func(s string) string { return stopName(c, s) })
	fmt.Println()
}

func stopName(c *wait.Calc, id string) string {
	if s := c.Stop(id); s != nil && s.Name != "" {
		return s.Name
	}
	return id
}

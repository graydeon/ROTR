package wait

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

func mins(sum, n int64) string {
	if n == 0 {
		return "-"
	}
	return fmt.Sprintf("%.2f", float64(sum)/float64(n)/60)
}

func pct(a, b int64) string {
	if b == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(a)/float64(b))
}

// p90 in minutes from a histogram of seconds.
func p90(h []int64) string {
	var n int64
	for _, v := range h {
		n += v
	}
	if n == 0 {
		return "-"
	}
	want := (n*9 + 9) / 10 // the smallest wait with at least 90% at or below it
	var run int64
	for w, v := range h {
		if run += v; run >= want {
			if w == HistMax {
				return fmt.Sprintf(">%d", HistMax/60)
			}
			return fmt.Sprintf("%.2f", float64(w)/60)
		}
	}
	return "-"
}

func (g *Group) add(o *Group) {
	g.N += o.N
	g.SumSched += o.SumSched
	g.SumActual += o.SumActual
	g.Stranded += o.Stranded
	g.MissedKnown += o.MissedKnown
	g.Missed += o.Missed
	if o.HistSched != nil {
		if g.HistSched == nil {
			g.HistSched, g.HistActual = make([]int64, HistMax+1), make([]int64, HistMax+1)
		}
		for i := range o.HistSched {
			g.HistSched[i] += o.HistSched[i]
			g.HistActual[i] += o.HistActual[i]
		}
	}
}

func (c *Calc) sum(tier, q int, rare bool) *Group {
	g := &Group{}
	g.add(&c.G[tier][q][1])
	if !rare {
		g.add(&c.G[tier][q][0])
	}
	return g
}

func row(w io.Writer, label string, g *Group) {
	fmt.Fprintf(w, "  %-34s %10d  %8s  %8s  %+7.2f  %8s  %8s  %7s  %7d\n", label, g.N,
		mins(g.SumSched, g.N), mins(g.SumActual, g.N), diff(g), p90(g.HistSched), p90(g.HistActual),
		pct(g.Missed, g.MissedKnown), g.Stranded)
}

func diff(g *Group) float64 {
	if g.N == 0 {
		return 0
	}
	return float64(g.SumActual-g.SumSched) / float64(g.N) / 60
}

// Observed names the lines with a time: "measured" (recorded), "predicted" (from a live feed),
// "positioned" (from vehicle positions), or a MIXED list of them.
func (c *Calc) Observed() string {
	var on []string
	for _, q := range []int8{Measured, Predicted, Positioned} {
		if c.Kinds[q] > 0 {
			on = append(on, Kinds[q])
		}
	}
	switch len(on) {
	case 0:
		return "measured"
	case 1:
		return on[0]
	}
	return strings.Join(on, " or ") + " (MIXED)"
}

// Sources says how many lines of each quality were read.
func (c *Calc) Sources() string {
	var parts []string
	for q, n := range c.Kinds {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", Kinds[q], n))
		}
	}
	s := "log lines: " + strings.Join(parts, ", ") +
		"; predicted = a live feed's last prediction before the stop was passed, not a recorded time"
	if c.Kinds[Positioned] > 0 {
		s += "; positioned = first vehicle position within 50 m of the stop, closer to an arrival than predicted times are"
	}
	if PositionedIgnored > 0 {
		s += fmt.Sprintf("; %d positioned lines read as missing (no -positions)", PositionedIgnored)
	}
	return s
}

// Report writes the results. Minutes, two decimals.
func (c *Calc) Report(w io.Writer, minStation int64) {
	s := c.S
	fmt.Fprintf(w, "service days %d; ready = arrival + min_walk_time + %d s slack, else + min_transfer_time, else + distance at %.1f m/s (at least %d s) + %d s; street radius %.0f m; scheduled waits over %d min dropped\n\n",
		c.Days, s.Slack, s.WalkSpeed, s.WalkMin, s.Slack, s.Radius, s.MaxWait/60)
	fmt.Fprintf(w, "%s\n\n", c.Sources())
	obs := c.Observed()
	names := [Tiers]string{"STATION TRANSFERS", "STREET TRANSFERS",
		fmt.Sprintf("HUB TRANSFERS (timetables marking no stations: rail stops and stops within %d m of one, or timing points of 2+ routes within %d m; %d hub stops)", HubRadius, HubRadius, c.HubStops)}
	for _, tier := range []int{Station, Hub, Street} {
		if tier == Hub && len(c.HubFeeds) == 0 {
			continue
		}
		fmt.Fprintf(w, "%s\n", names[tier])
		fmt.Fprintf(w, "  %-34s %10s  %8s  %8s  %7s  %8s  %8s  %7s  %7s\n", "", "connections", "sched", "actual", "diff", "p90 sch", "p90 act", "missed", "stranded")
		for q, ql := range []string{obs, "touching an estimated line"} {
			row(w, ql, c.sum(tier, q, false))
			row(w, "  onto routes every 15 min or more", c.sum(tier, q, true))
		}
		k := &c.Sched[tier]
		all := k.N + c.Cut[tier]
		m, e := c.sum(tier, 0, false), c.sum(tier, 1, false)
		fmt.Fprintf(w, "  coverage: %d scheduled connections. %s %d (%s), touching an estimated line %d (%s); not %s: feeder unobserved %d (%s), a departure that might come first missing %d (%s); dropped by the %d-min limit %d (%s)\n",
			all, obs, m.N+m.Stranded, pct(m.N+m.Stranded, all), e.N+e.Stranded, pct(e.N+e.Stranded, all), obs,
			c.Unobserved[tier], pct(c.Unobserved[tier], all), c.Unknown[tier], pct(c.Unknown[tier], all),
			s.MaxWait/60, c.Cut[tier], pct(c.Cut[tier], all))
		fmt.Fprintf(w, "  every scheduled connection within the limit: %d, average scheduled wait %s min (feeders with no later departure that day: %d); onto routes every %d min or more: %d (%s)\n",
			k.N, mins(k.SumSched, k.N), c.NoNext[tier], s.Frequent/60, c.SchedRare[tier], pct(c.SchedRare[tier], k.N))
		// by the kind of the route left on: GTFS route_type 0 and 1 are trams and metro, 3 is bus
		kinds := map[string]*Check{}
		for r, g := range c.Gap[tier] {
			kind := "other"
			switch c.routeType[c.Routes.Name(r)] {
			case "0", "1":
				kind = "onto rail"
			case "3":
				kind = "onto bus"
			}
			if kinds[kind] == nil {
				kinds[kind] = &Check{}
			}
			k := kinds[kind]
			k.N, k.SumWait, k.SumGap = k.N+g.N, k.SumWait+g.SumWait, k.SumGap+g.SumGap
		}
		for _, kind := range []string{"onto rail", "onto bus", "other"} {
			if k := kinds[kind]; k != nil && k.N > 0 {
				fmt.Fprintf(w, "  check %-9s scheduled wait %s min, half the gap it falls in %s min, ratio %.3f (%d connections, gaps up to %d min)\n",
					kind, mins(k.SumWait, k.N), mins(k.SumGap/2, k.N), float64(k.SumWait)/(float64(k.SumGap)/2), k.N, s.MaxWait/60)
			}
		}
		fmt.Fprintln(w)
	}

	type st struct {
		id int32
		g  *Group
	}
	var list []st
	for id, g := range c.Stations {
		if g.N >= minStation {
			list = append(list, st{id, g})
		}
	}
	// Every connection counts the same, so the worst stations are where the most rider-minutes go to waiting.
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i].g, list[j].g
		return a.SumActual > b.SumActual || a.SumActual == b.SumActual && list[i].id < list[j].id
	})
	fmt.Fprintf(w, "WORST STATIONS (station transfers, %s; most hours waited in the period; at least %d connections)\n", c.Observed(), minStation)
	fmt.Fprintf(w, "  %-34s %10s  %8s  %8s  %8s  %7s  %7s\n", "", "connections", "hours", "sched", "actual", "diff", "missed")
	for i, x := range list {
		if i == 15 {
			break
		}
		name := c.StopNs.Name(x.id)
		if s := c.stop(x.id); s != nil && s.Name != "" {
			name = s.Name
		}
		fmt.Fprintf(w, "  %-34s %10d  %8d  %8s  %8s  %+7.2f  %7s\n", name, x.g.N, x.g.SumActual/3600,
			mins(x.g.SumSched, x.g.N), mins(x.g.SumActual, x.g.N), diff(x.g), pct(x.g.Missed, x.g.MissedKnown))
	}
}

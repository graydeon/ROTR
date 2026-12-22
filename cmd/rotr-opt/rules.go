package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/graydeon/rotr/internal/wait"
)

// timeOfDay names wait.Period's periods.
var timeOfDay = []string{"before 09:00", "09:00-13:30", "13:30-16:00", "16:00-18:30", "after 18:30"}

// rules writes a saved holding rule set as a plain text table with the tune-day evidence per rule.
func rules(args []string) {
	fs := flag.NewFlagSet("rules", flag.ExitOnError)
	stats := fs.String("pair-stats", "", "tune-day pair statistics from hold -pair-stats, the same prefix; each rule reads the file of its own longest hold")
	city := fs.String("city", "", "city the rules are for (goes in the header)")
	days := fs.String("days", "", "the tune days behind the pair statistics, comma-separated (goes in the header)")
	fs.Parse(args)
	if *stats == "" || *city == "" || *days == "" || fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: rotr-opt rules -pair-stats PREFIX -city CITY -days D,D,... RULES.tsv > TABLE.tsv")
		os.Exit(2)
	}
	check(writeRules(os.Stdout, fs.Arg(0), *stats, *city, *days))
}

func writeRules(w io.Writer, path, stats, city, days string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	type evidence struct{ days, holds, sec, gain int64 }
	byH := map[string]map[string]evidence{}
	load := func(h string) (map[string]evidence, error) {
		b, err := os.ReadFile(stats + h)
		if err != nil {
			return nil, err
		}
		out := map[string]evidence{}
		for i, ln := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			f := strings.Split(ln, "\t")
			if i == 0 {
				continue
			}
			if len(f) != 9 {
				return nil, fmt.Errorf("%s%s line %d: want 9 columns, got %d", stats, h, i+1, len(f))
			}
			var v [5]int64
			for j := range v {
				if v[j], err = strconv.ParseInt(f[4+j], 10, 64); err != nil {
					return nil, fmt.Errorf("%s%s line %d: %w", stats, h, i+1, err)
				}
			}
			out[strings.Join(f[:4], "\t")] = evidence{v[0], v[1], v[2], v[4]}
		}
		return out, nil
	}
	var rows []string
	for i, ln := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if i == 0 {
			continue
		}
		f := strings.Split(ln, "\t")
		if len(f) < 5 {
			return fmt.Errorf("%s line %d: want stop, from route, to route, period, max hold", path, i+1)
		}
		p, err := strconv.Atoi(f[3])
		if err != nil || p < 0 || p >= len(timeOfDay) {
			return fmt.Errorf("%s line %d: no such period %q", path, i+1, f[3])
		}
		if byH[f[4]] == nil {
			if byH[f[4]], err = load(f[4]); err != nil {
				return err
			}
		}
		e, ok := byH[f[4]][strings.Join(f[:4], "\t")]
		if !ok {
			return fmt.Errorf("%s line %d: rule not in %s%s; are these the statistics it was chosen from?", path, i+1, stats, f[4])
		}
		ratio := "-"
		if e.sec > 0 {
			ratio = fmt.Sprintf("%.2f", float64(e.gain)/float64(e.sec))
		}
		rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%d\t%d\t%.1f\t%.1f\t%s", f[0], f[1], f[2], timeOfDay[p], f[4],
			e.days, e.holds, float64(e.gain)/60, float64(e.sec)/60, ratio))
	}
	ds := strings.Split(days, ",")
	sort.Strings(ds)
	fmt.Fprintf(w, "# Holding rules, %s: %d rules\n", city, len(rows))
	fmt.Fprintf(w, "# Evidence from %d tune days, %s to %s: %s\n", len(ds), ds[0], ds[len(ds)-1], strings.Join(ds, ","))
	fmt.Fprintln(w, "# Rule: at the stop, a bus of to_route waits up to max_hold_s for a late from_route vehicle whose riders the timetable promised that departure.")
	fmt.Fprintln(w, "# time_of_day is when the waiting bus's trip starts, not when it reaches the stop.")
	fmt.Fprintln(w, "# Limit: a first-order estimate; a held bus is not slowed further by the riders it picks up.")
	fmt.Fprintln(w, "# Limit: the cost to riders already on board is not counted; there is no ridership data. Gains count connections, not riders.")
	fmt.Fprintf(w, "# connection_min_gained is the actual wait saved on all the pair's connections, whichever pair's hold saved it; a stranded connection counts as %d min, so a few of them can make a ratio very large.\n", wait.StrandedWait/60)
	fmt.Fprintln(w, "# Limit: evidence assumes arrivals were known exactly and every pair was held for at once; it is why a rule was considered, not a result on unseen days.")
	fmt.Fprintln(w, "# Limit: for this city and these dates only.")
	fmt.Fprintln(w, "stop\tfrom_route\tto_route\ttime_of_day\tmax_hold_s\tdays_fired\tholds\tconnection_min_gained\tvehicle_min_held\tgained_per_held")
	for _, r := range rows {
		fmt.Fprintln(w, r)
	}
	return nil
}

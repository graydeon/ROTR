package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/graydeon/rotr/internal/wait"
)

// blocks prints how far each bus route can move alone, under each minimum layover.
func blocks(args []string) {
	fs := flag.NewFlagSet("blocks", flag.ExitOnError)
	feed := fs.String("gtfs", "", "timetable zip or folder in force on the date")
	date := fs.String("date", "", "service date, YYYYMMDD")
	lays := fs.String("layover", "0,3,5", "minimum layovers to try, minutes")
	show := fs.String("routes", "23,32,9", "routes to print in full")
	station := fs.Bool("station", false, "a handoff between two stops of one station counts as staying at one stop")
	dump := fs.String("dump", "", "write every handoff to this file, tab separated")
	fs.Parse(args)
	if *feed == "" || *date == "" {
		fs.Usage()
		os.Exit(2)
	}
	b, err := wait.ReadBlocks(*feed, *date)
	check(err)
	b.Station = *station
	fmt.Println(b)
	if *dump != "" {
		f, err := os.Create(*dump)
		check(err)
		fmt.Fprintln(f, "block\tfrom_trip\tfrom_route\tto_trip\tto_route\tend\tstart\tgap\tfrom_stop\tto_stop")
		for _, h := range b.Handoffs {
			a, c := b.Trips[h.A], b.Trips[h.B]
			fmt.Fprintf(f, "%s\t%s\t%s\t%s\t%s\t%d\t%d\t%d\t%s\t%s\n", a.Block, a.ID, a.Route, c.ID, c.Route, a.End, c.Start, h.Gap, a.Last, c.First)
		}
		check(f.Close())
	}
	const max = 60
	for _, s := range strings.Split(*lays, ",") {
		l, err := strconv.Atoi(s)
		check(err)
		room := b.Room(int32(l*60), max)
		var later, earlier, total []int
		stuck, le5, le10 := 0, 0, 0
		for _, r := range room {
			later, earlier, total = append(later, r[1]), append(earlier, r[0]), append(total, r[0]+r[1])
			switch t := r[0] + r[1]; {
			case t == 0:
				stuck++
				fallthrough
			case t <= 5:
				le5++
				fallthrough
			case t <= 10:
				le10++
			}
		}
		fmt.Printf("  min layover %d min: %d routes; median room later %d, earlier %d (capped at %d); cannot move %d, total room <= 5 min %d, <= 10 min %d\n",
			l, len(room), median(later), median(earlier), max, stuck, le5, le10)
		gs, gr := b.Groups(int32(l*60), max)
		sizes := map[int]int{}
		free := 0
		for i, g := range gs {
			sizes[len(g)]++
			if gr[i][0]+gr[i][1] > 0 {
				free++
			}
		}
		big := 0
		for i, g := range gs {
			if len(g) > len(gs[big]) {
				big = i
			}
			_ = g
		}
		fmt.Printf("    moving together: %d sets that must share an offset (sizes %v); %d can move at all as a set; largest has %d routes, room earlier %d later %d\n",
			len(gs), sizes, free, len(gs[big]), gr[big][0], gr[big][1])
		for _, r := range strings.Split(*show, ",") {
			if x, ok := room[r]; ok {
				fmt.Printf("    route %s: earlier %d, later %d\n", r, x[0], x[1])
			}
		}
	}
}

func median(v []int) int {
	if len(v) == 0 {
		return 0
	}
	sort.Ints(v)
	return v[(len(v)-1)/2]
}

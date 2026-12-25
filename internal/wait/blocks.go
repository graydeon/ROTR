package wait

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// BusTrip is one bus trip that runs on a date, as its vehicle block sees it.
type BusTrip struct {
	ID, Route, Block string
	Dir              int8
	First, Last      string // stop ids where the trip starts and ends
	Start, End       int32  // first scheduled departure, last scheduled arrival, seconds of the service day
	Early            int32  // its earliest time: the first arrival, if that is before Start
}

// Handoff is one vehicle going from trip A straight to trip B of the same block.
type Handoff struct {
	A, B     int   // indexes into the day's trips
	Gap      int32 // seconds from A's last arrival to B's first departure
	SameStop bool  // B starts at the stop where A ended
	SameStn  bool  // B starts at the stop where A ended, or at another stop of the same parent station
}

// Blocks is the bus vehicle schedule of one service date.
type Blocks struct {
	Date     string // YYYYMMDD
	Trips    []BusTrip
	Handoffs []Handoff
	Overlaps int // handoffs where B starts before A ends in the timetable itself
	// Station: a handoff between two stops of one parent station counts as staying at one stop.
	// Off, the stop ids must be equal.
	Station bool
}

// ReadBlocks reads the bus trips (route_type 3) of one feed that run on date (YYYYMMDD),
// and pairs consecutive trips of each block_id. Trips without a block are left out of handoffs.
func ReadBlocks(feed, date string) (*Blocks, error) {
	day, err := time.Parse("20060102", date)
	if err != nil {
		return nil, err
	}
	wd := strings.ToLower(day.Weekday().String())
	parent := map[string]string{}
	if err := readCSV(feed, "stops.txt", []string{"stop_id", "parent_station"}, func(r []string) {
		parent[r[0]] = r[0]
		if r[1] != "" {
			parent[r[0]] = r[1]
		}
	}); err != nil {
		return nil, err
	}
	bus := map[string]bool{}
	if err := readCSV(feed, "routes.txt", []string{"route_id", "route_type"}, func(r []string) {
		if r[1] == "3" {
			bus[r[0]] = true
		}
	}); err != nil {
		return nil, err
	}
	on := map[string]bool{}
	if err := readCSV(feed, "calendar.txt", []string{"service_id", wd, "start_date", "end_date"}, func(r []string) {
		if r[1] == "1" && r[2] <= date && date <= r[3] {
			on[r[0]] = true
		}
	}); err != nil {
		return nil, err
	}
	if err := readCSV(feed, "calendar_dates.txt", []string{"service_id", "date", "exception_type"}, func(r []string) {
		if r[1] == date {
			on[r[0]] = r[2] == "1"
		}
	}); err != nil {
		return nil, err
	}
	b := &Blocks{Date: date}
	idx := map[string]int{}
	if err := readCSV(feed, "trips.txt", []string{"trip_id", "route_id", "service_id", "direction_id", "block_id"}, func(r []string) {
		if bus[r[1]] && on[r[2]] {
			d, _ := strconv.Atoi(r[3])
			idx[r[0]] = len(b.Trips)
			b.Trips = append(b.Trips, BusTrip{ID: r[0], Route: r[1], Block: r[4], Dir: int8(d), Start: None, End: None})
		}
	}); err != nil {
		return nil, err
	}
	firstSeq := make([]int, len(b.Trips))
	lastSeq := make([]int, len(b.Trips))
	for i := range firstSeq {
		firstSeq[i], lastSeq[i] = 1<<30, -1
	}
	if err := readCSV(feed, "stop_times.txt", []string{"trip_id", "arrival_time", "departure_time", "stop_id", "stop_sequence"}, func(r []string) {
		i, ok := idx[r[0]]
		if !ok {
			return
		}
		seq, _ := strconv.Atoi(r[4])
		t := &b.Trips[i]
		if seq < firstSeq[i] {
			firstSeq[i], t.First, t.Start = seq, r[3], hms(r[2])
			t.Early = t.Start
			if a := hms(r[1]); a != None {
				t.Early = min(t.Early, a)
			}
		}
		if seq > lastSeq[i] {
			lastSeq[i], t.Last, t.End = seq, r[3], hms(r[1])
		}
	}); err != nil {
		return nil, err
	}
	by := map[string][]int{}
	for i, t := range b.Trips {
		if t.Block != "" && t.Start != None && t.End != None {
			by[t.Block] = append(by[t.Block], i)
		}
	}
	names := make([]string, 0, len(by))
	for k := range by {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		v := by[k]
		sort.Slice(v, func(x, y int) bool {
			a, c := b.Trips[v[x]], b.Trips[v[y]]
			return a.Start < c.Start || a.Start == c.Start && a.ID < c.ID
		})
		for j := 1; j < len(v); j++ {
			a, c := b.Trips[v[j-1]], b.Trips[v[j]]
			h := Handoff{A: v[j-1], B: v[j], Gap: c.Start - a.End, SameStop: a.Last == c.First,
				SameStn: a.Last == c.First || parent[a.Last] != "" && parent[a.Last] == parent[c.First]}
			if h.Gap < 0 {
				b.Overlaps++
			}
			b.Handoffs = append(b.Handoffs, h)
		}
	}
	return b, nil
}

// hms turns "25:15:00" into 90900, or None.
func hms(s string) int32 {
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return None
	}
	h, e1 := strconv.Atoi(p[0])
	m, e2 := strconv.Atoi(p[1])
	x, e3 := strconv.Atoi(p[2])
	if e1 != nil || e2 != nil || e3 != nil {
		return None
	}
	return int32(h*3600 + m*60 + x)
}

// Need is the least gap a handoff may be left with: the minimum layover where the vehicle
// stays at one stop, but never more than the timetable already gives; where it must drive to
// another stop, the gap the timetable gives, since the driving time is unknown.
func (b *Blocks) Need(h Handoff, minLayover int32) int32 {
	if !h.SameStop && !(b.Station && h.SameStn) {
		return h.Gap
	}
	return min(h.Gap, minLayover)
}

// Feasible reports whether shifting every trip of each route by off[route] seconds leaves every
// handoff at least its Need, and the handoff that breaks first if not.
func (b *Blocks) Feasible(off map[string]int32, minLayover int32) (bool, *Handoff) {
	for i := range b.Handoffs {
		h := &b.Handoffs[i]
		if h.Gap+off[b.Trips[h.B].Route]-off[b.Trips[h.A].Route] < b.Need(*h, minLayover) {
			return false, h
		}
	}
	return true, nil
}

// Tightest is the smallest layover in the network after the offsets, over handoffs that stay at one stop (or station),
// and over all handoffs.
func (b *Blocks) Tightest(off map[string]int32) (sameStop, all int32) {
	sameStop, all = 1<<30, 1<<30
	for _, h := range b.Handoffs {
		g := h.Gap + off[b.Trips[h.B].Route] - off[b.Trips[h.A].Route]
		all = min(all, g)
		if h.SameStop || b.Station && h.SameStn {
			sameStop = min(sameStop, g)
		}
	}
	return
}

// Room is, for each route moved alone, how many whole minutes it can move earlier and later
// (each capped at max) before some handoff falls below its Need.
func (b *Blocks) Room(minLayover int32, max int) map[string][2]int {
	room := map[string][2]int{}
	for _, t := range b.Trips {
		room[t.Route] = [2]int{max, max}
	}
	for _, h := range b.Handoffs {
		ra, rb := b.Trips[h.A].Route, b.Trips[h.B].Route
		if ra == rb {
			continue // both move together
		}
		slack := int((h.Gap - b.Need(h, minLayover)) / 60) // whole minutes the gap may shrink
		// A later, or B earlier, shrinks the gap
		x := room[ra]
		x[1] = min(x[1], slack)
		room[ra] = x
		y := room[rb]
		y[0] = min(y[0], slack)
		room[rb] = y
	}
	return room
}

// String is a one-line summary.
func (b *Blocks) String() string {
	cross, same := 0, 0
	blocks := map[string]bool{}
	for _, h := range b.Handoffs {
		if b.Trips[h.A].Route != b.Trips[h.B].Route {
			cross++
		}
		if h.SameStop {
			same++
		}
		blocks[b.Trips[h.A].Block] = true
	}
	return fmt.Sprintf("%s: %d bus trips, %d handoffs on %d blocks with more than one trip, %d between routes, %d at the same stop, %d overlapping",
		b.Date, len(b.Trips), len(b.Handoffs), len(blocks), cross, same, b.Overlaps)
}

// Groups splits the routes into sets that must move by the same offset, because handoffs with no
// room bind them both ways (directly or through other routes), and gives each set's room when it
// moves as one, earlier and later, in whole minutes capped at max. Sets are sorted by first route.
func (b *Blocks) Groups(minLayover int32, max int) (groups [][]string, room [][2]int) {
	id := map[string]int{}
	var names []string
	for _, t := range b.Trips {
		if _, ok := id[t.Route]; !ok {
			id[t.Route] = len(names)
			names = append(names, t.Route)
		}
	}
	n := len(names)
	const inf = 1 << 20
	d := make([][]int, n) // d[a][c]: the most x_a - x_c may be, in minutes
	for i := range d {
		d[i] = make([]int, n)
		for j := range d[i] {
			d[i][j] = inf
		}
		d[i][i] = 0
	}
	for _, h := range b.Handoffs {
		a, c := id[b.Trips[h.A].Route], id[b.Trips[h.B].Route]
		if a != c {
			d[a][c] = min(d[a][c], int((h.Gap-b.Need(h, minLayover))/60))
		}
	}
	direct := make([][]int, n)
	for i := range d {
		direct[i] = append([]int(nil), d[i]...)
	}
	for k := 0; k < n; k++ {
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				d[i][j] = min(d[i][j], d[i][k]+d[k][j])
			}
		}
	}
	of := make([]int, n)
	for i := range of {
		of[i] = -1
	}
	for i := 0; i < n; i++ {
		if of[i] >= 0 {
			continue
		}
		of[i] = len(groups)
		g := []int{i}
		for j := i + 1; j < n; j++ {
			if of[j] < 0 && d[i][j]+d[j][i] == 0 {
				of[j] = of[i]
				g = append(g, j)
			}
		}
		var s []string
		later, earlier := max, max
		for _, a := range g {
			s = append(s, names[a])
			for c := 0; c < n; c++ {
				if of[c] != of[i] { // handoffs to and from routes outside the set
					later = min(later, direct[a][c])
					earlier = min(earlier, direct[c][a])
				}
			}
		}
		sort.Strings(s)
		groups = append(groups, s)
		room = append(room, [2]int{earlier, later})
	}
	return groups, room
}

// Compare checks a retimed day's blocks against the original's, handoff by handoff, matched by
// trip ids: how many handoffs pair the same trips, how many gaps changed, how many fall below what
// the original allows (Need), and the smallest changed gap among those at one stop (or station).
func (b *Blocks) Compare(r *Blocks, minLayover int32) (same, changed, broken int, tightest int32) {
	type key struct{ a, c string }
	orig := map[key]Handoff{}
	for _, h := range b.Handoffs {
		orig[key{b.Trips[h.A].ID, b.Trips[h.B].ID}] = h
	}
	tightest = 1 << 30
	for _, h := range r.Handoffs {
		o, ok := orig[key{r.Trips[h.A].ID, r.Trips[h.B].ID}]
		if !ok {
			continue
		}
		same++
		if h.Gap != o.Gap {
			changed++
			if o.SameStop || b.Station && o.SameStn {
				tightest = min(tightest, h.Gap)
			}
		}
		if h.Gap < b.Need(o, minLayover) {
			broken++
		}
	}
	return
}

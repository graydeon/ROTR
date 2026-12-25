package wait

import (
	"archive/zip"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Stop is a stop or station from stops.txt.
type Stop struct {
	ID, Name, Parent string
	Lat, Lon         float64
	HasPos           bool
}

// Transfer is a stop-to-stop row of transfers.txt.
type Transfer struct {
	From, To string
	Type     int
	MinTime  int // min_transfer_time in seconds, -1 when empty
	MinWalk  int // min_walk_time (an MBTA extension) in seconds, -1 when empty
}

// Timetable holds what the calculator needs from GTFS: stops and the transfer list.
type Timetable struct {
	Stops     map[string]*Stop
	Order     []string // stop ids in the order first read, for stable output
	Transfers []Transfer
	RouteType map[string]string // route_id -> route_type
	Hubs      map[string]bool   // hub stops, from timetables that mark no stations (see hubs)
	HubFeeds  []string          // the timetables the hub rule was applied to
}

// HubRadius is the distance of the hub rule, m.
const HubRadius = 150

// rail is true for GTFS route types that run on rails: tram, metro, rail, monorail, and the
// extended rail, metro and tram types.
func rail(t string) bool {
	n, err := strconv.Atoi(t)
	return err == nil && (n == 0 || n == 1 || n == 2 || n == 12 || 100 <= n && n < 200 || 400 <= n && n < 500 || 900 <= n && n < 1000)
}

// hubs marks the hub stops of one timetable that marks no stations: no parent station has stops
// of two or more routes. A hub stop is a rail stop, a stop within HubRadius of one, or a timing
// point (stop_times.timepoint = 1) with timing points of two or more routes within HubRadius.
// It returns nil when the timetable does mark stations.
func hubs(p string, stops map[string]*Stop, routeType map[string]string) (map[string]bool, error) {
	route := map[string]string{}
	if err := readCSV(p, "trips.txt", []string{"trip_id", "route_id"}, func(r []string) { route[r[0]] = r[1] }); err != nil {
		return nil, err
	}
	serves := map[string]map[string]bool{} // stop -> routes
	timed := map[string]map[string]bool{}  // stop -> routes with a timing point there
	add := func(m map[string]map[string]bool, s, r string) {
		if m[s] == nil {
			m[s] = map[string]bool{}
		}
		m[s][r] = true
	}
	err := readCSV(p, "stop_times.txt", []string{"trip_id", "stop_id", "timepoint"}, func(r []string) {
		if rt, ok := route[r[0]]; ok {
			add(serves, r[1], rt)
			if r[2] == "1" {
				add(timed, r[1], rt)
			}
		}
	})
	if err != nil {
		return nil, err
	}
	byParent := map[string]map[string]bool{}
	for s, rs := range serves {
		if st := stops[s]; st != nil && st.Parent != "" {
			for r := range rs {
				add(byParent, st.Parent, r)
			}
		}
	}
	for _, rs := range byParent {
		if len(rs) >= 2 {
			return nil, nil // marks stations
		}
	}
	var ids []string
	for s := range serves {
		if st := stops[s]; st != nil && st.HasPos {
			ids = append(ids, s)
		}
	}
	sort.Strings(ids)
	isRail := map[string]bool{}
	for _, s := range ids {
		for r := range serves[s] {
			if rail(routeType[r]) {
				isRail[s] = true
			}
		}
	}
	grid := map[[2]int][]string{}
	cellOf := func(s *Stop) [2]int { return [2]int{int(s.Lat * 400), int(s.Lon * 300)} } // about 280 by 250 m
	for _, s := range ids {
		grid[cellOf(stops[s])] = append(grid[cellOf(stops[s])], s)
	}
	out := map[string]bool{}
	for _, s := range ids {
		a := stops[s]
		g := cellOf(a)
		near := isRail[s]
		tp := map[string]bool{}
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				for _, t := range grid[[2]int{g[0] + dy, g[1] + dx}] {
					if metres(a, stops[t]) > HubRadius {
						continue
					}
					near = near || isRail[t]
					for r := range timed[t] {
						tp[r] = true
					}
				}
			}
		}
		if near || len(timed[s]) > 0 && len(tp) >= 2 {
			out[s] = true
		}
	}
	return out, nil
}

// metres between two stops, flat-earth, as the calculator measures walks.
func metres(a, b *Stop) float64 {
	dy := (a.Lat - b.Lat) * 111195
	dx := (a.Lon - b.Lon) * 111195 * math.Cos(a.Lat*math.Pi/180)
	return math.Sqrt(dx*dx + dy*dy)
}

// ReadTimetables reads stops.txt and transfers.txt from each feed (a zip or a folder).
// A stop in several feeds keeps its first definition; transfers are taken from every feed, once each.
func ReadTimetables(paths []string) (*Timetable, error) {
	tt := &Timetable{Stops: map[string]*Stop{}, RouteType: map[string]string{}, Hubs: map[string]bool{}}
	seen := map[Transfer]bool{}
	for _, p := range paths {
		n := 0
		err := readCSV(p, "stops.txt", []string{"stop_id", "stop_name", "stop_lat", "stop_lon", "parent_station"}, func(r []string) {
			n++
			if tt.Stops[r[0]] != nil {
				return
			}
			s := &Stop{ID: r[0], Name: r[1], Parent: r[4]}
			lat, e1 := strconv.ParseFloat(r[2], 64)
			lon, e2 := strconv.ParseFloat(r[3], 64)
			s.Lat, s.Lon, s.HasPos = lat, lon, e1 == nil && e2 == nil
			tt.Stops[s.ID] = s
			tt.Order = append(tt.Order, s.ID)
		})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, fmt.Errorf("%s: no stops; a timetable is a zip or folder with stops.txt at its top level", p)
		}
		err = readCSV(p, "routes.txt", []string{"route_id", "route_type"}, func(r []string) {
			if _, ok := tt.RouteType[r[0]]; !ok {
				tt.RouteType[r[0]] = r[1]
			}
		})
		if err != nil {
			return nil, err
		}
		err = readCSV(p, "transfers.txt", []string{"from_stop_id", "to_stop_id", "transfer_type", "min_transfer_time", "from_trip_id", "to_trip_id", "from_route_id", "to_route_id", "min_walk_time"}, func(r []string) {
			if r[4] != "" || r[5] != "" || r[6] != "" || r[7] != "" {
				return // trip or route specific: not a stop-to-stop rule
			}
			t := Transfer{From: r[0], To: r[1], MinTime: -1, MinWalk: -1}
			t.Type, _ = strconv.Atoi(r[2])
			if v, err := strconv.Atoi(r[3]); err == nil {
				t.MinTime = v
			}
			if v, err := strconv.Atoi(r[8]); err == nil {
				t.MinWalk = v
			}
			if !seen[t] {
				seen[t] = true
				tt.Transfers = append(tt.Transfers, t)
			}
		})
		if err != nil {
			return nil, err
		}
		h, err := hubs(p, tt.Stops, tt.RouteType)
		if err != nil {
			return nil, err
		}
		if h != nil {
			tt.HubFeeds = append(tt.HubFeeds, p)
			for s := range h {
				tt.Hubs[s] = true
			}
		}
	}
	return tt, nil
}

// readCSV calls fn with the named columns of every row of one GTFS file. A missing file is no error.
func readCSV(path, name string, cols []string, fn func([]string)) error {
	var f io.ReadCloser
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		file, err := os.Open(filepath.Join(path, name))
		if os.IsNotExist(err) {
			return nil
		} else if err != nil {
			return err
		}
		f = file
	} else {
		z, err := zip.OpenReader(path)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, zf := range z.File {
			if zf.Name == name {
				if f, err = zf.Open(); err != nil {
					return err
				}
			}
		}
		if f == nil {
			return nil
		}
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	head, err := r.Read()
	if err != nil {
		return fmt.Errorf("%s %s: %w", path, name, err)
	}
	if len(head) > 0 {
		head[0] = strings.TrimPrefix(head[0], "\ufeff") // byte order mark
	}
	idx := make([]int, len(cols))
	for i, c := range cols {
		idx[i] = -1
		for j, h := range head {
			if h == c {
				idx[i] = j
			}
		}
	}
	out := make([]string, len(cols))
	for {
		row, err := r.Read()
		if err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("%s %s: %w", path, name, err)
		}
		for i, j := range idx {
			out[i] = ""
			if j >= 0 && j < len(row) {
				out[i] = row[j]
			}
		}
		fn(out)
	}
}

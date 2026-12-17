package wait

import (
	"archive/zip"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
}

// ReadTimetables reads stops.txt and transfers.txt from each feed (a zip or a folder).
// A stop in several feeds keeps its first definition; transfers are taken from every feed, once each.
func ReadTimetables(paths []string) (*Timetable, error) {
	tt := &Timetable{Stops: map[string]*Stop{}, RouteType: map[string]string{}}
	seen := map[Transfer]bool{}
	for _, p := range paths {
		err := readCSV(p, "stops.txt", []string{"stop_id", "stop_name", "stop_lat", "stop_lon", "parent_station"}, func(r []string) {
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

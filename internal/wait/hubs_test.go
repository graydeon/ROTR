package wait

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// The hub rule on a hand-made timetable. 0.001 deg latitude is about 111 m.
//
//	R  rail stop (route L, type 0)              hub: rail
//	A  bus 1, 100 m from R                      hub: within 150 m of a rail stop
//	B  bus 1, timing point, 1 km away           hub: timing points of 1 and 2 within 150 m
//	C  bus 2, timing point, 55 m from B         hub: likewise
//	D  bus 3, timing point, alone               not a hub (one route)
//	E  bus 2, 55 m from B, not a timing point   not a hub (the stop itself is no timing point)
//
// The same timetable with a parent station holding stops of two routes marks stations: no hubs.
func TestHubs(t *testing.T) {
	write := func(dir string, files map[string]string) {
		for n, s := range files {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	files := map[string]string{
		"routes.txt":     "route_id,route_type\nL,0\n1,3\n2,3\n3,3\n",
		"trips.txt":      "route_id,trip_id\nL,tl\n1,t1\n2,t2\n3,t3\n",
		"stop_times.txt": "trip_id,stop_id,timepoint\ntl,R,1\nt1,A,0\nt1,B,1\nt2,C,1\nt2,E,0\nt3,D,1\n",
		"stops.txt": "stop_id,stop_name,stop_lat,stop_lon,parent_station\n" +
			"R,R,45.000,-93,\nA,A,45.0009,-93,\nB,B,45.010,-93,\nC,C,45.0105,-93,\nD,D,45.050,-93,\nE,E,45.0095,-93,\n",
	}
	dir := t.TempDir()
	write(dir, files)
	tt, err := ReadTimetables([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for s := range tt.Hubs {
		got = append(got, s)
	}
	sort.Strings(got)
	if want := []string{"A", "B", "C", "R"}; !reflect.DeepEqual(got, want) || len(tt.HubFeeds) != 1 {
		t.Errorf("hubs %v (feeds %v), want %v", got, tt.HubFeeds, want)
	}
	c := NewCalc(tt, Default)
	g := c.HubGroups()
	hub := func(id string) int32 { v, _ := c.StopNs.Lookup(id); return g[v] }
	if hub("R") < 0 || hub("R") != hub("A") || hub("B") < 0 || hub("B") != hub("C") || hub("R") == hub("B") || hub("D") != -1 || hub("E") != -1 {
		t.Errorf("hub groups R %d A %d B %d C %d D %d E %d; want R=A, B=C, two hubs, D and E none", hub("R"), hub("A"), hub("B"), hub("C"), hub("D"), hub("E"))
	}

	files["stops.txt"] = "stop_id,stop_name,stop_lat,stop_lon,parent_station\nP,P,45,-93,\n" +
		"R,R,45.000,-93,P\nA,A,45.0009,-93,P\nB,B,45.010,-93,\nC,C,45.0105,-93,\nD,D,45.050,-93,\nE,E,45.0095,-93,\n"
	dir = t.TempDir()
	write(dir, files)
	if tt, err = ReadTimetables([]string{dir}); err != nil || len(tt.Hubs) != 0 || len(tt.HubFeeds) != 0 {
		t.Errorf("a timetable with a two-route station got hubs %v, feeds %v (err %v)", tt.Hubs, tt.HubFeeds, err)
	}
}

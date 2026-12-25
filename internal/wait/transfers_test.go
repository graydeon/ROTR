package wait

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// feed writes a hand-made timetable folder: stops.txt and transfers.txt.
func feed(t *testing.T, stops, transfers string) *Timetable {
	t.Helper()
	dir := t.TempDir()
	for n, s := range map[string]string{
		"stops.txt":     "stop_id,stop_name,stop_lat,stop_lon,parent_station\n" + stops,
		"transfers.txt": "from_stop_id,to_stop_id,transfer_type,min_transfer_time\n" + transfers,
	} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tt, err := ReadTimetables([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	return tt
}

// walkTo is the time to ready of the station link from stop a to stop b, or -1 when there is none.
func walkTo(c *Calc, a, b string) int32 {
	x, _ := c.StopNs.Lookup(a)
	y, _ := c.StopNs.Lookup(b)
	for _, l := range c.links[x] {
		if l.to == y {
			return l.walk
		}
	}
	return -1
}

// Stations S and T, 445 m apart, with two platforms each, as New York writes them: a row that
// names a station holds for every platform of it, and a row that names a platform goes before it.
func TestStationTransfers(t *testing.T) {
	stops := "S,S,45,-93,\nS1,S,45,-93,S\nS2,S,45,-93,S\nT,T,45.004,-93,\nT1,T,45.004,-93,T\nT2,T,45.004,-93,T\n"
	c := NewCalc(feed(t, stops, "S2,T1,2,240\nS,S,2,150\nS,T,2,180\nT,S,3,\nT2,S1,2,300\nS2,T2,3,\n"), Default)
	for _, x := range []struct {
		a, b string
		want int32
	}{
		{"S1", "S2", 150}, // the station's own row, not the 90 s of two stops at one place
		{"S1", "T1", 180}, {"S1", "T2", 180},
		{"S2", "T1", 240}, // the platform row, though the station rows come after it
		{"S2", "T2", -1},  // type 3 between platforms
		{"T1", "S1", -1},  // type 3 between stations
		{"T2", "S1", 300}, // allowed again by a platform row
		{"T1", "T2", 90},  // no row
	} {
		if got := walkTo(c, x.a, x.b); got != x.want {
			t.Errorf("%s to %s: %d s, want %d", x.a, x.b, got, x.want)
		}
	}
}

// Stops a and b, 111 m apart: type 3 from a to b keeps that pair out of the street and hub tiers too.
func TestNeverPairs(t *testing.T) {
	c := NewCalc(feed(t, "a,a,45,-93,\nb,b,45.001,-93,\n", "a,b,3,\n"), Default)
	near := func(a, b string) bool {
		x, _ := c.StopNs.Lookup(a)
		y, _ := c.StopNs.Lookup(b)
		for _, l := range c.near[x] {
			if l.to == y {
				return true
			}
		}
		return false
	}
	if near("a", "b") || !near("b", "a") || !near("a", "a") {
		t.Errorf("a to b %v, b to a %v, a to a %v; want only a to b left out", near("a", "b"), near("b", "a"), near("a", "a"))
	}
}

// Stops within the radius are found whatever the radius and latitude: every pair of a 15 by 15 lattice,
// 100 m apart, against a check of all pairs.
func TestRadius(t *testing.T) {
	for _, x := range []struct{ lat, radius float64 }{{45, 250}, {45, 1000}, {60, 250}, {-33, 700}} {
		var b strings.Builder
		for i := range 15 * 15 {
			fmt.Fprintf(&b, "s%d,s,%f,%f,\n", i, x.lat+float64(i/15)*0.0009, 10+float64(i%15)*0.0009/math.Cos(x.lat*math.Pi/180))
		}
		s := Default
		s.Radius = x.radius
		c := NewCalc(feed(t, b.String(), ""), s)
		want, got := 0, 0
		for i := range int32(15 * 15) {
			got += len(c.near[i])
			for j := range int32(15 * 15) {
				if c.dist(i, j) <= x.radius {
					want++
				}
			}
		}
		if got != want {
			t.Errorf("latitude %.0f, radius %.0f m: %d pairs, want %d", x.lat, x.radius, got, want)
		}
	}
}
